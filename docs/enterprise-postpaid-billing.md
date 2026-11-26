# 企业后付费（授信月结）计费体系 —— 本仓库适配版

> 适用范围：企业客户「先调用、按量计量、账期出账、线下回款」。
> 本文是参考设计 `enterprise-postpaid-billing.md`（v2，2026-11-20）在 **new-api-enterprise** 仓库的落地版本，差异与取舍见第 2 节。
> 状态：实施中。

## 1. 结论与边界

后付费是**第三种资金来源**，不是第二条计价链路：请求照常经 `relay/helper/price.go` 的 `ModelPriceHelper` / `HandleGroupRatio` 算出 quota，再由 `service/funding_source.go` 的 `FundingSource` 实现从企业授信账户扣减。因此模型倍率、缓存倍率、分层表达式、异步任务与退款重试全部复用。

**做**：企业主体、授信额度、后付扣费、企业折扣、账期账单、线下回款、模式切换、超额告警、审计。

**不做**：成员/子账号体系；企业专属模型价目表；线上支付通道；自动停服（逾期只标记 + 通知，挂起由管理员手工执行）；主库每请求流水表。

**默认关闭**：无企业记录的用户完全走原有 wallet/subscription 逻辑，行为零变化。

## 2. 与参考文档的差异（本仓库适配）

| 参考文档前提 | 本仓库事实 | 适配决策 |
|---|---|---|
| 请求级明细与核对读 `logs_consume` | 无 `logs_consume`；只有 `logs`（`common.LogConsumeEnabled` 可关闭，可外置 ClickHouse） | 明细与日级核对读 `logs`（`type = 2`）；日志关闭或查询失败时跳过核对并告警 |
| `Currency` 对齐 `general_setting.base_currency` | 已新增部署级 `base_currency`（USD/CNY）；额度按基准币记账；模型价目表仍为 USD | 企业币种跟随基准币；账单金额存 **基准币分**；`ExchangeRate` 只记录出账时 USD→基准币的参考汇率，不参与金额换算；历史账单靠 `quota_per_unit` 与账单币种快照复算 |
| 额度建议 int64 | `users.quota`、`FundingSource`、`logs.quota` 均为 Go `int`（64 位平台），新表可用 int64 | 新表金额用 `int64`；`FundingSource` 接口保持 `int`；边界做范围校验与饱和 |
| 组织账户范式参考 `model/university.go` | 不存在 | 原子扣减参考 `model/quota_reserve.go` 的「原子操作 + 批量合并」范式 |
| 回款同时写 `payment_records` | 无 `payment_records`；`top_ups` 是钱包充值流水 | 线下回款只落 `offline_payments` + 审计，不污染钱包流水 |
| 管理端权限细化 | 面板路由走 `AdminAuth` + 访问令牌 scope 白名单 | 企业路由按订阅路由范式注册；root 专属操作在 controller 内判断 `RoleRootUser` |
| xlsx 导出 | 仓库无 xlsx 依赖，现有导出为 JSONL | 引入 `github.com/xuri/excelize/v2`（纯 Go、无 CGO） |

## 3. 数据模型

七张新表 + `enterprises` 主表，不修改任何既有表结构。

### 3.1 enterprises

```go
type Enterprise struct {
	Id                 int
	UserId             int    // 唯一，一个企业一个主账号
	Name               string
	Code               string // 唯一，账单号前缀
	Status             int    // 1 启用 / 2 挂起 / 3 关闭 / 4 出账冻结
	BillingMode        string // prepaid / postpaid
	CreditLimit        int64  // 软阈值，仅告警
	CreditUsedSnapshot int64  // 聚合 writer 定时刷新，仅供列表展示
	BilledUnpaid       int64  // 已出账未回款
	PrepaidCredit      int64  // 溢缴预收，抵扣下期
	DiscountPermille   int    // 900 = 九折
	SettlementDay      int    // 账期起始日 1-28
	PaymentTermsMonths int    // 出账后 N 个自然月内付款，预设 1/2/3/6
	Currency           string // 基准货币（USD / CNY）
	TimeZone           string // IANA，空 = 部署时区
	InvoiceTitle       string
	TaxNo              string
	MaxRequestQuota    int64 // 单请求上限，0 = 不限
	HardStopQuota      int64 // 事故硬停线，0 = 关闭
	AlertLevel         int   // 已发送告警档位，去重用
}
```

额度恒等式（全系统唯一口径，核对必须在事务外执行）：

```
授信占用 = SUM(buckets.credit_used) + billed_unpaid
可用额度 = credit_limit + prepaid_credit - SUM(buckets.credit_used) - billed_unpaid   // 可为负
```

出账只做搬迁：`SUM(buckets) -= total_quota`（原始用量）、`billed_unpaid += billable_quota`（账单金额折算的应收额度）。`billed_unpaid` 是**应收额度合计**，与账单金额严格对应；不足一分的差额在出账时抹零，因此它可能略小于 `total_quota`，不参与桶级恒等式。

### 3.2 enterprise_credit_buckets

`(enterprise_id, bucket_no)` 复合主键，`bucket_no = crc32(request_id) % 32`。

- 单桶可为负，只有 `SUM` 有业务含义；出账从 0 号桶整额扣减，不按比例分摊。
- `status` 冗余自 `enterprises.status`：准入是「单桶条件更新」，挂起/冻结立即生效且不依赖缓存。
- 改分桶数需要停写迁移（新建 N' 行、SUM 搬值、删旧行）。

### 3.3 enterprise_credit_holds

`request_id` 主键，`amount` 覆盖写（写入会话的累计预扣值，不是增量）。行数 = 并发数，不分区。

### 3.4 enterprise_credit_daily

`(enterprise_id, day, model_name)` 复合主键，`day` 为按企业时区的 `YYYYMMDD`。

- 出账权威口径；写入点是结算侧的异步聚合 writer（每 5 秒 upsert 累加）。
- `quota`（折后）与 `base_quota`（折前）分列，`adjust_quota` 独立归因，避免污染日级核对。
- 不放 token：`RelayInfo` 只有估算 token，出账时从日志按模型聚合。

### 3.5 enterprise_credit_adjustments

`business_key` 唯一索引，用于旁路结算与人工调整的幂等：

- `relay:<requestId>`、`task:<taskID>:settle`、`task:<taskID>:refund`、`violation:<requestId>`、`realtime:<requestId>:<seq>`、`manual:<uuid>`。
- 写入顺序：先 `INSERT` 抢唯一键（冲突即已处理），再在同一事务内改桶与 `daily.adjust_quota`。
- `crash_repair` 只改 `daily.adjust_quota`，不再动桶（桶已扣过）。

### 3.6 billing_statements / billing_statement_items

`(enterprise_id, period_start, period_end)` 唯一；`statement_no` 唯一。金额列均为 **基准币分**（int64），并快照 `exchange_rate`（USD→基准币参考汇率）、`quota_per_unit`。

账单金额是应收的唯一权威：出账与回款按

```
billable_quota = round(total_amount_cents / 100 * quota_per_unit)
rounding_quota = total_quota - billable_quota   // >0 抹零让利，<0 进位多收
```

核销，`total_quota`（原始用量额度）只用于 0 号桶搬迁与桶级恒等式。不足一分的差额按抹零处理，不回补额度、不结转到下期；`billable_quota` / `rounding_quota` 是接口出口回填的派生字段，不落库。用量不足半分导致 `total_amount_cents = 0` 的账单出账即 `paid`，不产生永远收不到的应收单。

展示口径：账单金额已是基准币分，账单页面（`/enterprise-bills`、`/enterprise` 自助页）与 xlsx 导出直接按账单币种展示；`exchange_rate` 只是出账时的美元价目表参考快照，不参与金额换算。线下回款按展示币种录入，提交前由前端换算回基准币分（CNY 基准下 1:1；USD 基准下按显示汇率换算）。

明细按模型聚合，同时保存折前与折后（`base_quota` / `base_amount_cents`），用于争议举证；token 数来自日志。

状态机：

```
draft ──issue──> issued ──┬── 部分回款 ──> partially_paid ──> paid
                          ├── 到期未清 ──> overdue ──> paid
                          └── void（仅未回款可作废，root + 原因）
```

### 3.7 offline_payments

一笔账单允许多次部分回款；`reference_no`（银行流水号）建索引便于核对；不写钱包流水。

### 3.8 迁移

- 新表加入 `migrateDB` 的 `AutoMigrate` 列表；`enterprises` 创建时预置 32 个桶行（同事务）。
- 启动时幂等补建缺失桶：桶行缺失视为数据错误（记 `SysError`），不能静默当作挂起。
- SQLite 只建表/加列；不使用 `ALTER COLUMN`；行锁统一走 `model.lockForUpdate`。
- 连续启动两次验证幂等。

## 4. 计费链路改造

### 4.1 CreditFunding

```go
type CreditFunding struct {
	enterpriseId    int
	userId          int
	requestId       string
	bucketNo        int
	modelName       string
	maxRequestQuota int64
	consumed        int
}
```

| 动作 | 桶 | holds | daily |
|---|---|---|---|
| 首次预扣 | 单桶 `+= amount` | upsert 累计值 | 不写 |
| 二次预扣 | 单桶 `+= 增量` | 覆盖为新的累计值 | 不写 |
| `Settle(0)` | 不动 | `DELETE` | 异步 `quota += actual` |
| `Settle(Δ≠0)` | 单桶 `+= Δ` | `DELETE` | 异步 `quota += actual` |
| `Refund()` | 回补已删 hold 的 amount | `DELETE`（`RowsAffected=0` 即已收敛） | 不写 |
| 旁路 / 人工 | 单桶 `+= amount` | 不写 | 同步 `adjust_quota += amount` |
| 出账 issue | 0 号桶 `-= total` | — | 不变 |

预扣 SQL 为「单桶条件更新 + hold upsert」同一事务：

```sql
UPDATE enterprise_credit_buckets
   SET credit_used = credit_used + ?
 WHERE enterprise_id = ? AND bucket_no = ? AND status = 1;
-- RowsAffected = 0 → 挂起/关闭/冻结
```

`Settle` 与 `Refund` 的桶更新与 hold 删除同事务；`Refund` 先 `SELECT ... FOR UPDATE` 取 `bucket_no`/`amount`。

### 4.2 会话

- `NewBillingSession` 最前面判定：企业存在且 `billing_mode = postpaid` → 直接构造 `CreditFunding`，跳过 `tryWallet` / `trySubscription`。
- `BillingSession.Settle` 去掉 `delta == 0` 早退，始终调用 `funding.Settle(delta)`；令牌调整加 `delta != 0` 守卫。
- `reserveFunding` 加 `*CreditFunding` 分支（桶 `+= delta` + hold 覆盖）；`rollbackFundingReserve` 是部分回滚（桶 `-= delta` + hold `amount -= delta`，减到 0 删 hold）。
- `shouldTrust` 对 credit 返回 false（default 分支），后付必须全额占用。

### 4.3 旁路收敛

| 旁路 | 位置 | 业务键 |
|---|---|---|
| 异步任务差额 / 退款 | `service/task_billing.go` `taskAdjustFunding` | `task:<taskID>:settle` / `task:<taskID>:refund` |
| 无会话兜底结算 | `service/quota.go` `postConsumeQuotaWithResult` | `relay:<requestId>` |
| 违规费 | `service/violation_fee.go` | `violation:<requestId>` |
| realtime 按量 | `service/quota.go` `PreWssConsumeQuota` | `realtime:<requestId>:<seq>` |

判定依据统一为「结算时刻企业运行态」；缓存未命中且查询失败时 fail-closed 走原钱包逻辑并记 `SysError`。旁路不经过 `PreConsume`，一律「单桶 += amount + 插入 adjustments（唯一键）+ daily.adjust_quota」同事务，`adjust_quota` 不走异步缓冲。

### 4.4 日志留痕

`appendBillingInfo` 增加 credit 分支：`billing_source = "credit"`、`enterprise_id`、`enterprise_discount_permille`、`base_group_ratio`、`base_quota`。`base_quota` 在结算时按 `quota * 1000 / discount_permille` 直写。

## 5. 企业折扣

折扣并入 `HandleGroupRatio`：

```go
groupRatioInfo.GroupRatio *= float64(discountPermille) / 1000
// GroupSpecialRatio 保留原值，不参与折扣
```

文本、按次、图片、异步任务、分层表达式五条路径一处生效。两处自行计算 group ratio 的旁路必须同步：`service/quota.go` 的 `PreWssConsumeQuota` 与 `service/task_billing.go` 的 `RecalculateTaskQuotaByTokens`，统一收敛到共享 helper。

`relayInfo` 新增 `EnterpriseId`、`EnterpriseDiscountPermille`、`RealtimeResponseSeq`。企业运行态走进程缓存（30 秒 TTL，写后失效），授权类判定仍以桶行 `status` 条件更新为准。

## 6. 日汇总与对账

### 6.1 日汇总 writer

内存 `map[{enterpriseId, day, modelName}]*dailyDelta` + 每 5 秒 flush，三库同源 upsert：

```
INSERT ... ON CONFLICT (enterprise_id, day, model_name)
DO UPDATE SET quota = quota + excluded.quota,
              base_quota = base_quota + excluded.base_quota,
              request_count = request_count + excluded.request_count
```

MySQL 由 GORM `clause.OnConflict` + `clause.Assignments` 生成 `ON DUPLICATE KEY UPDATE`。writer 启动于 `main.go`，进程退出时 flush；未 flush 增量通过 `PendingQuota()` 暴露给核对。

### 6.2 三层核对

| 层 | 左 | 右 | 差异处理 |
|---|---|---|---|
| 日级 | `daily.quota`（按天按模型） | `SUM(logs.quota)`（同天同模型） | 只告警 + 差异下钻；不自动补账、不阻断出账 |
| 桶级 | `SUM(buckets.credit_used)` | `SUM(daily.quota + daily.adjust_quota) + SUM(holds.amount) + 未 flush 增量 − SUM(未作废账单.total_quota)` | 写入静止边界判定；不成立阻断 issue 并记异常 |
| 收款级 | `total_amount_cents` | `SUM(offline_payments.amount_cents)` | 人工核销 |

桶级恒等式按**全生命周期**计算：出账只做搬迁（桶减、应收增），因此要扣除已发出账单；作废会把 `total_quota` 回补进桶，所以已作废账单不参与扣减（再「加回」会重复计入作废用量）。预收余额是客户资产，不参与用量恒等式；`billed_unpaid` 是应收额度合计，同样不参与该恒等式。

日级核对在日志库执行（ClickHouse 与非 CH 分支分别实现），`LogConsumeEnabled = false` 时报告标注「未核对」。

## 7. 出账与回款

1. **生成草稿**：按企业与账期聚合 `daily`，写入账单与按模型明细，状态 `draft`，可删除重算，不动授信。管理端弹窗只需选择「账期」月份（`period_month`，`YYYY-MM`），后端按企业时区解析为 `[当月 1 日 00:00:00, 次月 1 日 00:00:00)` 半开区间；它与「当月 1 日 00:00:00 至月末 23:59:59」覆盖同一段时间，并与日汇总/日志的 `< end` 聚合口径及 `(enterprise_id, period_start, period_end)` 唯一索引保持一致。账期留空时沿用 `EnterprisePeriodStart`（企业当前账期）；旧接口的 `period_start` / `period_end` 仍兼容，但 `period_month` 优先。按模型明细金额用最大余数法分摊（余数降序、同余数按额度降序、再按模型名升序），保证 `SUM(items.amount_cents) == total_amount_cents`。
2. **发出（issue）**：先置 `buckets.status = 4`（出账冻结），等待在途收敛与 daily flush（默认 120 秒），事务外跑桶级核对；通过后单事务完成「0 号桶 `-= total_quota`、`billed_unpaid += billable_quota`、状态推进」，再恢复 `status = 1`。预收抵扣上限为 `billable_quota`；`total_amount_cents = 0` 的账单直接置 `paid`。
3. **回款**：先求本账单剩余应收额度 `remaining = billable_quota - SUM(offline_payments.quota_amount)`（预收抵扣行已含在该合计里，不再叠加 `prepaid_applied_quota`）。普通回款 `quota = min(round(amount_cents / 100 * quota_per_unit), remaining)`；若本次回款后账单结清（`paid_amount_cents == total_amount_cents`），直接核销全部 `remaining`，由最后一笔吸收「分 → quota」的换算尾差。`billed_unpaid -= quota`；状态推进 `partially_paid` / `paid`；溢缴按分换算后记 `prepaid_credit` 抵扣下期。
4. **到期日**：`due_at = EnterpriseDueAt(issued_at, payment_terms_months, time_zone)`，即出账日 + N 个自然月、同日；出账日为月末或目标月没有该日号时取目标月最后一天，时刻为当地 23:59:59。`payment_terms_months` 只接受 1/2/3/6（月结/双月结/季结/半年结），已发出账单不重算。
5. **逾期**：读取时 `now > due_at` 且未结清 → `overdue` + 通知，不自动停服。
6. **作废**：仅未收到线下现金回款的账单可作废（`paid_amount_cents == prepaid_applied_cents`），root + 必填原因 + 审计；零元账单虽出账即 `paid`，但未收任何款项，仍允许作废。作废在同一事务内回补 0 号桶 `+= total_quota`、按 `billable_quota` 冲减 `billed_unpaid`、返还预收余额并删除预收抵扣流水，从而完整逆转发出动作；`daily` 不改动。同一账期受 `(enterprise_id, period_start, period_end)` 唯一索引保护，作废后不会自动重复出账。

金额换算全程 `decimal`，中途不转 float：

```
billable_quota = round(total_amount_cents / 100 * quota_per_unit)
rounding_quota = total_quota - billable_quota   // >0 抹零让利，<0 进位多收
```

## 8. 风控与告警

| 控制 | 实现 |
|---|---|
| 授信软阈值 | `credit_limit` 仅告警；占用达 80% / 100% / 150% 各一次，`alert_level` 去重 |
| 事故硬停 | `hard_stop_quota`，默认 0；基于 `credit_used_snapshot` + 进程缓存软判定 |
| 单请求上限 | `max_request_quota`；仅拦截首次预扣 |
| 挂起 / 出账冻结 | 桶行 `status != 1` 时条件更新失败，立即生效 |
| 令牌守卫 | 后付用户名下令牌必须 `unlimited_quota = true`：切换时批量置位、新建忽略 `false`、编辑拒绝关闭 |
| 资金入口 | 后付企业主账号的充值、购买套餐、订阅绑定在服务端拒绝 |
| 用户联动 | 主账号封禁 → 企业挂起；删除前要求企业关闭、`billed_unpaid = 0`、无未结账单 |
| 审计 | 调额、切模式、出账、回款、作废全部 `RecordAuditLog` |
| 通知 | root/admin 与企业主账号 |

## 9. 接口与页面

### 9.1 管理端

```
GET    /api/enterprises
GET    /api/enterprises/owner-candidates    (创建时选主账号，带已绑定企业信息)
GET    /api/enterprises/options             (企业选择器，按名称/编码/ID 搜索)
POST   /api/enterprises
GET    /api/enterprises/:id
PUT    /api/enterprises/:id
POST   /api/enterprises/:id/credit      (root)
POST   /api/enterprises/:id/mode        (root)
POST   /api/enterprises/:id/status
GET    /api/enterprises/:id/usage
GET    /api/enterprise-bills
POST   /api/enterprise-bills
GET    /api/enterprise-bills/:id
POST   /api/enterprise-bills/:id/issue
POST   /api/enterprise-bills/:id/void    (root)
POST   /api/enterprise-bills/:id/payments
GET    /api/enterprise-bills/:id/export
GET    /api/enterprise-bills/reconcile   (差异报告)
```

### 9.2 企业自助

```
GET /api/enterprise/self
GET /api/enterprise/usage
GET /api/enterprise/bills
GET /api/enterprise/bills/:id
GET /api/enterprise/bills/:id/export
```

服务端强制 `enterprise.user_id == 当前用户`，不接受客户端传企业 id。

### 9.3 前端

- `/enterprises`、`/enterprises/$enterpriseId`、`/enterprise-bills`（管理端）
- `/enterprise`、`/enterprise/bills`（自助端）
- 复用现有控制台外壳与 shadcn token；KPI 卡、使用率进度条（80% / 100% 变色）、环形额度、按模型明细、回款时间线。
- 创建企业时主账号必须从用户选择器选取（支持用户名 / 显示名 / 邮箱 / ID 搜索，已绑定企业的用户标注并禁用）；`user_id` 创建后不可变更，编辑页只读展示；列表与详情展示主账号名称与 ID。
- 七语言 locale 以英文原文为 key。

## 10. 容量模型

| 操作 | 行数 | 说明 |
|---|---|---|
| 预扣 | 1 桶 UPDATE + 1 hold UPSERT | 单事务、两行、无跨行锁 |
| 结算（差额 ≠ 0） | 1 桶 UPDATE + 1 hold DELETE | 同上 |
| 结算（差额 = 0） | 1 hold DELETE | `Settle(0)` 收敛 |
| 日汇总 flush | 每 5 秒 `企业 × 模型` 次 UPSERT | 不在请求路径 |

- 主库表体积：桶 32 行/企业；holds = 并发量级；daily ≈ 天数 × 模型数；adjustments 只有旁路与人工。
- 出账查询为「天数 × 模型数」（30 天 × 20 模型 = 600 行），与请求量无关。
- 分桶让单桶利用率降到 1/32；1000 QPS、单事务 0.5 ms 时单桶 ρ ≈ 0.03。

压测门槛：

1. 5000 并发下 `SUM(buckets)` 与理论值严格相等，无重复扣减。
2. 1000 QPS 持续 10 分钟，桶级 `UPDATE` P99 < 5 ms、P999 < 20 ms。
3. 主库连接池占用率 < 30%，不随请求量线性上升。
4. 停流后 60 秒 `COUNT(holds) = 0`。
5. 非企业用户 P99 与基线偏差 < 10%。

## 11. 验证计划

必测：

1. 分桶并发无丢失/重复（200 / 1000 / 5000）。
2. 同一 `request_id` 重复退款只回补一次。
3. 超过 `credit_limit` 仍成功，告警只发一次。
4. 挂起企业立即拒绝新请求，在途请求正常结算。
5. 出账守恒、0 号桶可为负。
6. 三次部分回款状态流转正确。
7. 预付/订阅用户全链路回归零变化。
8. 后付令牌余量 0 仍可调用。
9. 折扣 900 时 logs / daily / 账单一致，`base_quota` 可反算。
10. 迁移连续两次幂等，创建企业后桶行为 32 且状态一致。
11. 四条旁路幂等且主账号钱包不变。
12. 零差额收敛：1000 次后 `COUNT(holds) = 0`。
13. 崩溃残留两种判定（有日志 / 无日志）。
14. 日级核对定位差异且不自动补账。
15. 出账冻结与并发结算无死锁、无重复计费。
16. daily 丢增量由 `crash_repair` 补齐。
17. issue 前桶级核对能阻断并恢复。

数据库矩阵：SQLite（单测默认）、MySQL 8.0（`TEST_MYSQL_DSN`）；PostgreSQL 本机未安装，交付说明中如实标注未验证。

## 12. 实施与验证记录（2026-11-24）

已落地 P1–P7：七张表与幂等迁移、32 分桶授信、`CreditFunding`、企业折扣与日汇总、四条旁路收敛、出账/回款/作废/三层核对、管理端与自助端 API、两套前端页面与七语言、MySQL 并发用例。

与参考文档的两处实现取舍：

1. **桶级核对改为全生命周期恒等式**，不再依赖「账期起始快照」：
   `SUM(buckets) = SUM(daily.quota + daily.adjust_quota) + SUM(holds) + 未 flush − SUM(未作废账单.total_quota)`。
   原因是快照时点无法区分「快照前已结算」与「快照后新增」，会重复计数；全生命周期口径可直接在冻结窗口外计算。
2. **作废完整逆转发出动作**（回补桶、冲减应收、返还预收），因为「不回补桶」会让下一次出账重复扣减同一笔用量，且恒等式永久失衡。同一账期受唯一索引保护，作废后不会自动重复出账。

2026-11-26 追加：**账单金额不足一分按抹零处理**（见 §3.6 与 §7）。修正一处既有恒等式缺陷：作废已把 `total_quota` 回补进桶，原公式再加 `SUM(已作废账单.total_quota)` 会把作废用量重复计入，导致任何一次作废后桶级核对 diff 非零、后续 issue 被永久阻断；现已移除该项。

| 项目 | 命令/环境 | 结果 |
|---|---|---|
| 抹零闭环用例 | `go test ./model/ -run TestEnterpriseStatementRounding` | 通过（SQLite） |
| 抹零闭环用例（MySQL） | `TEST_MYSQL_DSN=... go test ./model/ -run TestEnterpriseStatementRoundingMySQL` | 通过（6 个子用例，MySQL 8.0.44） |
| 企业账务回归 | `go test ./service/ -run "Enterprise\|Billing\|Reconcile\|Credit"` | 通过 |
| model 包全量 | `go test ./model/` | 通过 |
| 前端类型 / lint / 格式 | `bun check -b`、`oxlint`、`oxfmt --check` | 通过 |
| 前端账单用例 | `bun run test -- src/features/enterprise-bills` | 通过（`src/features/enterprise` 的 `Next` 按钮用例为既有失败，与本改动无关） |

覆盖场景：¥0.3335 单期抹零后付清 `billed_unpaid == 0`；10+10+13 分分批回款；预收部分抵扣 + 尾款结清；作废逆转；`quota_per_unit = 150` 时的进位（`rounding_quota < 0`）；零元账单出账即 `paid` 且仍可作废；每种场景后桶级恒等式 diff 为 0。

验证结果：

| 项目 | 命令/环境 | 结果 |
|---|---|---|
| 全仓库编译 | `go build ./...` | 通过 |
| relaykit 独立构建 | `GOWORK=off go build ./...`（relaykit） | 通过 |
| SQLite 单测 | `go test ./model/ ./service/ ./router/ ./relay/ ./relay/helper/` | 通过 |
| 企业账务用例 | `go test ./service/ -run "TestCreditFunding|TestEnterpriseCredit|TestEnterpriseStatement"` | 通过 |
| 旁路与核对 | `go test ./service/ -run "TestRelayBypass|TestTaskAdjustFunding|TestRealtimeBusiness|TestDailyReconcile|TestPatrolEnterprise|TestPreWssConsumeQuotaUsesCredit"` | 通过 |
| SQLite 迁移幂等 | `go test ./model/ -run TestEnterpriseMigrationIsIdempotent` | 通过（连续迁移两次、桶补建两次） |
| MySQL 迁移 + 账务 | `TEST_MYSQL_DSN=... go test ./service/ -run TestEnterpriseCreditMySQLMatrix` | 通过（MySQL 8.0.44） |
| MySQL 分桶并发 | 同上 `TestEnterpriseCreditConcurrentMySQL` | 通过：1000 goroutine 预扣/结算，`SUM` 精确等于 1000×10，holds 归零 |
| 访问令牌白名单 | `go test ./router/ -run TestAccessTokenRouteRulesCoverEveryDashboardRoute` | 通过 |
| 前端类型检查 | `bun check -b` | 通过 |
| 前端 lint / 格式 | `oxlint`、`oxfmt --check` | 通过 |
| 前端构建 | `bun run build` | 通过 |

未验证项：**PostgreSQL**（本机未安装）。交付说明中不得宣称三库完成；上线前需在 PG 实例补跑 `TestEnterpriseCreditMySQLMatrix` 的等价用例。

已知既有失败（与本改动无关，已在 `HEAD` 基线复核）：`controller` 的 security enrollment / Telegram OAuth / 审计矩阵用例，`middleware` 的日志轮转用例。

## 13. 风险与未决项

1. **日志关闭**：`LogConsumeEnabled = false` 时无法做日级核对与 token 维度，账单仍以 daily 为准。
2. **日志保留期**：日志过期后无法复核 token 与差异，账单明细必须落快照。
3. **残留 hold**：巡检窗口默认 24 小时，需按 `created_at` 建索引；慢流式请求可能被误判，窗口不宜过短。
4. **日汇总丢增量**：方向是少计，上界为 5 秒 × QPS，由桶级恒等式发现并以 `crash_repair` 补齐。
5. **holds 页空洞**：高频 INSERT/DELETE，需监控并在低峰 `OPTIMIZE TABLE` / `VACUUM`。
6. **锁序**：所有同时碰桶与 `enterprises` 的事务必须「先桶后企业」。
7. **超额商务风险**：硬停是软判定，超发上界 ≈ QPS × 陈旧窗口 × 平均单请求额度。
8. **作废后重算**：作废会回补桶、不改 daily，但同一账期受唯一索引保护、不能重新生成草稿，因此该期用量不会自动再出账，会以「已消耗额度」留在桶里并计入可用额度；需要重新计费时必须人工调整或另开账期，UI 必须提示。
9. **汇率快照**：账单金额已是基准币分，`ExchangeRate` 只记录出账时 USD→基准币的参考汇率；模型价目表折算以请求开始时冻结的 `UsdToBaseRate` 为准，合同固定汇率需手工覆盖并留审计。
10. **旁路遗漏**：新增扣款出口必须分流 credit，review 清单固化。
11. **realtime 业务键**：每个响应都会结算，必须带响应序号，否则被幂等去重吞掉。
12. **PostgreSQL 未验证**：交付说明如实标注，不宣称三库完成。
13. **抹零让利**：每张账单最多放弃不足一分（`rounding_quota` 折算），属既定业务口径；出现在账单详情与 xlsx 概览的「尾差」行，查账时以账单金额而非 `total_quota` 为准。
