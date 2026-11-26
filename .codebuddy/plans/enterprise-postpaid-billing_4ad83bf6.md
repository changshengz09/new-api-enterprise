---
name: enterprise-postpaid-billing
overview: 在 new-api-enterprise 仓库落地企业后付费（授信月结）体系：七张新表 + 32 分桶授信账户 + CreditFunding 第三资金来源 + 企业折扣 + 出账/回款/三层核对 + 管理端与企业自助端前端 + 七语言 + 容量压测，并把适配本仓库的设计文档写入 docs/。
design:
  architecture:
    framework: react
    component: shadcn
  styleKeywords:
    - 企业财务
    - 高数据密度
    - 克制渐变
    - 可信与专业
    - 微动效
  fontSystem:
    fontFamily: PingFang SC
    heading:
      size: 30px
      weight: 600
    subheading:
      size: 16px
      weight: 500
    body:
      size: 14px
      weight: 400
  colorSystem:
    primary:
      - "#1D4ED8"
      - "#2563EB"
      - "#0F766E"
    background:
      - "#F6F7FB"
      - "#FFFFFF"
      - "#0F172A"
    text:
      - "#0F172A"
      - "#475569"
      - "#FFFFFF"
    functional:
      - "#059669"
      - "#D97706"
      - "#DC2626"
      - "#2563EB"
todos:
  - id: doc-spec
    content: 编写 docs/enterprise-postpaid-billing.md 适配设计文档，含差异表与容量模型
    status: completed
  - id: model-credit
    content: 新增七张企业表与迁移，实现 32 分桶原子预扣/结算/退款/调整
    status: completed
    dependencies:
      - doc-spec
  - id: credit-funding
    content: 实现 CreditFunding 与会话改造，覆盖 Settle(0)、补扣回滚、错误码、令牌守卫
    status: completed
    dependencies:
      - model-credit
  - id: discount-daily
    content: 接入企业折扣与日汇总 writer，落地 base_quota 与分级告警
    status: completed
    dependencies:
      - credit-funding
  - id: bypass-settle
    content: 收敛任务/兜底/违规费/realtime 四条旁路到授信调整并保证幂等
    status: completed
    dependencies:
      - credit-funding
  - id: statement-reconcile
    content: 实现出账、回款、溢缴、作废、出账冻结与三层核对、定时巡检与导出
    status: completed
    dependencies:
      - discount-daily
      - bypass-settle
  - id: admin-api
    content: 新增管理端与自助端 API、路由白名单、root 校验与审计
    status: completed
    dependencies:
      - statement-reconcile
  - id: admin-ui
    content: 用 [skill:frontend-design] 实现管理端企业列表/详情与企业账单页、侧边栏、七语言
    status: completed
    dependencies:
      - admin-api
  - id: self-ui
    content: 实现企业自助授信概览与账单页、侧边栏与七语言
    status: completed
    dependencies:
      - admin-api
  - id: verify-matrix
    content: 跑 SQLite/MySQL 迁移幂等、全部账务用例与分桶压测验收
    status: completed
    dependencies:
      - admin-ui
      - self-ui
---

## 用户需求

参照《企业后付费（授信月结）计费体系》设计说明，在本项目落地“先调用、按量计量、账期出账、线下回款”的企业授信月结体系，并先产出本仓库适配版规划文档，不直接写代码。

## 产品概述

企业为单主账号主体（不建成员体系），同一时间只能在预付与后付之间二选一。绑定企业且处于后付模式时，请求照常按模型与分组计价，但费用从企业授信账户扣减，而不是钱包或订阅；未绑定企业的用户行为完全不变。

## 核心功能

- 企业主体管理：创建、编辑、启停、挂起、关闭，开票信息与账期配置，单主账号绑定与删除保护。
- 授信账户：授信额度、分桶占用、在途预扣、日汇总、调整台账；可用额度等于授信额度加预收余额减占用减已出账未回款，可为负表示超额。
- 后付计费：请求预扣、差额结算、失败退款；异步任务差额、兜底结算、违规费、实时音频四类旁路同样计入授信，且重复投递只生效一次。
- 企业折扣：统一千分比折扣，折前与折后金额同时留痕，账单可按模型举证。
- 账期账单：按企业时区与结算日生成草稿、发出、部分回款、已付、逾期、作废；支持多次线下回款与溢缴预收抵扣下期。
- 出账风控：出账冻结、在途收敛、桶级恒等式校验；日级日志核对只出差异报告、不自动补账、不阻断出账，收款级由人工核销。
- 告警与治理：80%/100%/150% 分级告警且只发一次、单请求上限、事故硬停、逾期通知、关键操作全量审计。
- 管理端页面：企业列表与详情、授信与用量、账单与回款登记。
- 企业自助页面：授信概览、当期用量、账单与回款时间线。
- 零回归：未绑定企业用户的钱包与订阅链路行为、扣费金额与日志保持一致。

## 视觉与交互效果

管理端以财务控制台呈现：四张 KPI 指标卡、使用率进度条按 80% 与 100% 变色、企业详情含环形额度与分桶占用、账单详情含按模型明细与回款时间线。自助端以大号可用额度与环形进度为核心，配合按天用量折线与按模型占比。桌面优先、移动端降级为卡片列表，交互以抽屉与侧滑为主。

## 技术栈

- 后端：Go 1.26（root module）、Gin、GORM v2；主库 SQLite / MySQL 8 / PostgreSQL，日志库可选 ClickHouse。
- 前端：React 19 + TypeScript + TanStack Router/Query/Table + Zustand + shadcn（Base UI）+ Tailwind 4，包管理器 Bun，i18n 七语言。
- 新增依赖：`github.com/xuri/excelize/v2`（账单 xlsx 导出，纯 Go，无 CGO）；若不接受新增依赖可退化为 CSV。
- 不新增任何外部基础设施；Redis 仅作为可选加速，不作为正确性依赖。

## 与参考文档的关键差异（本仓库适配）

| 参考文档前提 | 本仓库事实 | 适配决策 |
| --- | --- | --- |
| 请求级明细走 `logs_consume` | 无该表，只有 `logs`（可关闭、可外置 ClickHouse） | 明细与日级核对读 `logs`（type=2），`LogConsumeEnabled=false` 时跳过并告警 |
| `Currency` 对齐 `base_currency` | 无 `base_currency`，只有 `QuotaDisplayType` 与 `USDExchangeRate` | 企业币种固定 USD，账单金额存 USD 分，展示按 `QuotaDisplayType` 换算 |
| 额度建议 int64 | 现有 `quota`、`FundingSource`、`logs.quota` 均为 int | 新表金额用 int64，`FundingSource` 接口保持 int，model 层做范围校验与饱和 |
| 组织账户范式参考 `university.go` | 不存在 | 原子扣减参考 `model/quota_reserve.go` 的“原子操作 + 批量合并”范式 |
| 管理端权限细化 | 面板路由走 `AdminAuth` + 访问令牌 scope 白名单 | 企业路由按订阅路由范式注册，root-only 在 controller 内判断 `RoleRootUser` |


## 实现策略

1. **第三种资金来源，而不是第二条计价链路**：新增 `BillingSourceCredit` 与 `CreditFunding`，复用 `ModelPriceHelper` 产出的 quota，只在 `NewBillingSession` 最前面分流。
2. **主库只保存有界状态**：桶 32 行/企业、holds 等于并发数、daily 等于天数×模型数、adjustments 低频、账单按账期；O(请求数) 的数据只留在日志库。
3. **预扣与结算都是单桶短事务**：预扣为“单桶条件更新 + hold upsert”，结算为“单桶差量 + hold 删除”，全程不碰 `enterprises` 行，避免热点与死锁。
4. **出账只做确定性搬迁**：issue 事务内不做聚合，只做“0 号桶减总额、已出账未回款加总额、状态推进”，保证占用总量守恒。
5. **幂等靠数据库约束**：hold 用 `request_id` 主键与 `RowsAffected`；旁路用 `business_key` 唯一索引；账单用企业加账期的唯一索引。
6. **授权判定不依赖缓存**：挂起、关闭、出账冻结靠桶行 `status` 条件更新即时生效；缓存只服务折扣、告警档位与硬停软判定。

```mermaid
flowchart LR
  A[API 请求] --> B[ModelPriceHelper 与 HandleGroupRatio]
  B --> C{企业后付}
  C -- 否 --> D[Wallet 或 Subscription]
  C -- 是 --> E[CreditFunding]
  E --> F[(enterprise_credit_buckets)]
  E --> G[(enterprise_credit_holds)]
  E -. 5 秒聚合 .-> H[(enterprise_credit_daily)]
  H --> I[(billing_statements 与 items)]
  I --> J[(offline_payments)]
  E -. 旁路与人工 .-> K[(enterprise_credit_adjustments)]
```

## 数据模型

七张新表，`enterprises` 只拥有自身列，不修改任何既有表结构。

| 表 | 主键与唯一键 | 关键列 | 说明 |
| --- | --- | --- | --- |
| `enterprises` | `code` 唯一、`user_id` 唯一 | status、billing_mode、credit_limit、credit_used_snapshot、billed_unpaid、prepaid_credit、discount_permille、settlement_day、payment_terms_days、currency、time_zone、max_request_quota、hard_stop_quota、alert_level | 运行态权威值不在此，快照仅供列表展示 |
| `enterprise_credit_buckets` | (enterprise_id, bucket_no) | status、credit_used | 单桶可负，只有 SUM 有意义；status 冗余自企业 |
| `enterprise_credit_holds` | request_id | enterprise_id、bucket_no、amount、created_at | 行数等于并发；amount 覆盖写 |
| `enterprise_credit_daily` | (enterprise_id, day, model_name) | quota、base_quota、adjust_quota、request_count | 出账权威口径，按企业时区的 YYYYMMDD |
| `enterprise_credit_adjustments` | business_key 唯一 | enterprise_id、bucket_no、day、model_name、amount、reason | 旁路与人工调整，先抢唯一键再同事务改桶与 daily |
| `billing_statements` | statement_no 唯一、(enterprise_id, period_start, period_end) 唯一 | total_quota、total_amount_cents、paid_amount_cents、currency、exchange_rate、quota_per_unit、status、issued_at、due_at | 金额为 USD 分，汇率与单价快照固化 |
| `billing_statement_items` | id | statement_id、model_name、request_count、prompt_tokens、completion_tokens、quota、base_quota、amount_cents、base_amount_cents | 折前折后同时留存，用于争议举证 |
| `offline_payments` | id | enterprise_id、statement_id、amount_cents、quota_amount、paid_at、method、reference_no、operator | 一次账单允许多次部分回款 |


额度恒等式（全系统唯一口径，核对在事务外执行）：
`SUM(buckets.credit_used) + billed_unpaid - prepaid_credit = SUM(daily.quota + daily.adjust_quota) + SUM(holds.amount) + 未 flush 日汇总增量`

## 计费链路改造

| 位置 | 改造 |
| --- | --- |
| `service/funding_source.go` | 新增 `CreditFunding`，实现 Source、PreConsume、Settle、Refund |
| `service/billing_session.go` | `Settle` 去掉零差额早退，始终调用 `funding.Settle(delta)`；令牌调整加 `delta != 0` 守卫；`reserveFunding` 与 `rollbackFundingReserve` 增加 credit 分支；`NewBillingSession` 先判定企业后付 |
| `service/billing.go` | 新增 `BillingSourceCredit`；结算通知对 credit 不发钱包低余额提醒 |
| `service/quota.go` | `postConsumeQuotaWithResult` 增加 credit 分流；`PreWssConsumeQuota` 对后付跳过钱包余额检查 |
| `service/task_billing.go` | `taskAdjustFunding` 增加 credit 分支，区分 settle 与 refund 业务键 |
| `service/violation_fee.go` | 违规费使用独立业务键，避免与同一请求的结算键冲突 |
| `relay/helper/price.go` | `HandleGroupRatio` 内应用企业折扣并写入 relayInfo；`GroupSpecialRatio` 保留原值 |
| `relay/common/relay_info.go` | 新增 EnterpriseId、EnterpriseDiscountPermille、实时响应序号 |
| `service/log_info_generate.go` | `appendBillingInfo` 增加 credit 分支：企业 ID、折扣千分比、折前倍率、折前额度 |


`CreditFunding` 核心结构与方法语义：

```
type CreditFunding struct {
	enterpriseId    int
	userId          int
	requestId       string
	bucketNo        int
	modelName       string
	maxRequestQuota int64
	consumed        int
}

func (c *CreditFunding) Source() string
func (c *CreditFunding) PreConsume(amount int) error // 单桶加量并按累计值 upsert hold
func (c *CreditFunding) Settle(delta int) error      // delta 非零时改桶，随后删除 hold
func (c *CreditFunding) Refund() error               // 取 hold 判存，删除后回补桶
```

| 动作 | 桶 | holds | daily |
| --- | --- | --- | --- |
| 首次预扣 | 单桶加量 | upsert 累计值 | 不写 |
| 二次预扣 | 单桶加增量 | 覆盖为新的累计值 | 不写 |
| Settle(0) | 不动 | 删除 | 异步累加实际额度 |
| Settle(非零) | 单桶加差额 | 删除 | 异步累加实际额度 |
| Refund | 回补已删 hold 的额度 | 删除，RowsAffected 为 0 即已收敛 | 不写 |
| 旁路与人工 | 单桶加量 | 不写 | 同步累加 adjust_quota |
| crash_repair | 不动 | 不写 | 同步累加 adjust_quota |
| 出账 issue | 0 号桶减总额 | 不写 | 不变 |


旁路业务键：`relay:<requestId>`、`task:<taskID>:settle`、`task:<taskID>:refund`、`violation:<requestId>`、`realtime:<requestId>:<seq>`；唯一键冲突即视为已处理并返回成功。

## 出账、回款与核对

- 生成草稿：按企业与账期聚合 daily，写入账单与按模型明细，状态 draft，可删除重算，不动授信。
- 发出：先把桶 status 置 4（出账冻结）拒绝新请求，等待在途收敛与日汇总 flush（默认 120 秒），在事务外做桶级恒等式校验，通过后单事务完成搬迁与状态推进，再把 status 恢复为 1。
- 回款：按金额反算额度，递减已出账未回款，推进 partially_paid 或 paid，并写一条 `payment_records`（record_type 为 offline_settlement）；溢缴部分记入预收余额，抵扣下期。
- 逾期：读取时若超过到期日且未结清则标记 overdue 并通知，不自动停服。
- 作废：仅 issued 且未回款可作废，root 加原因加审计；回滚已出账未回款，不回补桶、不改 daily，界面明确提示下期会重新计入。
- 日级核对：按天按模型比较 daily 与 logs，输出差异报告与控制台告警，不自动补账、不阻断出账；日志关闭时明确标注“未核对”。
- 定时任务：复用现有 SystemTask 框架，新增逾期标记与残留 hold 巡检（默认 24 小时窗口，区分“有日志”与“无日志”两种判定）。
- 导出：xlsx 含账单头、按模型明细、回款记录三张表。

## 性能与可靠性

- 每请求约 4 次单行写、2 次短事务；不锁企业行，桶级串行度约为 QPS 乘事务耗时除以 32，1000 QPS 下仍有余量。
- 日汇总在请求路径外，每 5 秒按企业乘模型数 upsert；崩溃丢失上界为 5 秒乘 QPS，由桶级恒等式发现并用 crash_repair 补齐。
- 出账查询复杂度为“天数乘模型数”，与请求量无关；日志核对按天分批走日志库，禁止在主库做全期聚合。
- 运行态缓存 30 秒 TTL 加写后失效；挂起不依赖缓存，缓存未命中且查询失败时 fail-closed 走原钱包逻辑并记 SysError。
- 锁序统一为“先桶后企业”，所有同时触及两表的事务必须遵守；并发正确性由唯一索引与条件更新兜底。

## 目录结构

```
model/
  enterprise.go                    [NEW] 企业主表模型、状态与模式常量、带缓存的运行态查询、创建时预置 32 桶
  enterprise_credit.go             [NEW] 桶、hold、daily、adjustment 模型；预扣/结算/退款/调整/回滚的原子操作；SUM 查询
  billing_statement.go             [NEW] 账单、明细、回款模型；草稿聚合、issue 事务、作废、回款与状态推进
  enterprise_reconcile.go          [NEW] 日级差异查询（daily 对 logs，含 ClickHouse 分支）、桶级恒等式查询、残留 hold 查询
service/
  enterprise.go                    [NEW] 企业创建/编辑/启停/挂起/关闭、模式切换前置校验、令牌无限额度强制、删除保护
  enterprise_billing.go            [NEW] CreditFunding、企业运行态缓存、旁路 adjust 统一入口、错误码映射、单请求上限
  enterprise_daily.go              [NEW] 日汇总内存队列与 5 秒 flush、启动与优雅退出、未 flush 量暴露
  enterprise_statement.go          [NEW] 出账冻结、在途收敛等待、issue 编排、回款、溢缴、作废、导出
  enterprise_reconcile.go          [NEW] 三层核对编排与报告结构，阻断判定只在桶级
  funding_source.go                [MODIFY] 新增 CreditFunding 实现
  billing_session.go               [MODIFY] Settle(0) 下沉、credit 分支、补扣回滚、错误映射、syncRelayInfo
  billing.go                       [MODIFY] 新增 BillingSourceCredit、结算通知分流
  quota.go                         [MODIFY] 兜底结算与 realtime 的 credit 分流
  task_billing.go                   [MODIFY] 任务差额与退款的 credit 分流
  violation_fee.go                 [MODIFY] 违规费独立业务键
  log_info_generate.go             [MODIFY] credit 日志字段与折前额度
controller/
  enterprise.go                    [NEW] 管理端企业 CRUD、调额、切模式、状态、用量预览
  enterprise_bill.go               [NEW] 账单列表/草稿/详情/issue/void/回款/导出
  enterprise_self.go               [NEW] 自助授信状态、当期用量、账单与详情，服务端强制归属校验
  enterprise_task_handlers.go      [NEW] 逾期标记与残留 hold 巡检的 SystemTask 处理器
  system_task_handlers.go          [MODIFY] 注册新增处理器
relay/
  helper/price.go                  [MODIFY] 企业折扣注入，抽共享倍率解析供 realtime 与任务重算复用
  common/relay_info.go             [MODIFY] 企业字段与实时响应序号
  channel/openai/relay_realtime.go [MODIFY] 每响应递增序号，支撑 realtime 业务键
relaykit/types/error.go            [MODIFY] 新增 EnterpriseSuspended 与 EnterpriseRequestQuotaExceeded 错误码
i18n/keys.go, i18n/locales/*.json   [MODIFY] 新增企业相关错误文案（en/zh-CN/zh-TW）
router/api-router.go               [MODIFY] 注册 /api/enterprises、/api/enterprise-bills、/api/enterprise
middleware/access_token_routes.go  [MODIFY] 登记每条新面板路由的 scope（billing:read/billing:write）
model/main.go                      [MODIFY] AutoMigrate 新表、企业桶补建幂等迁移
main.go                            [MODIFY] 启动日汇总 writer
docs/enterprise-postpaid-billing.md[NEW] 本仓库适配版设计文档（差异表、表结构、状态机、核对口径、容量与运维）
web/src/routes/_authenticated/enterprises/index.tsx          [NEW] 管理端企业列表
web/src/routes/_authenticated/enterprises/$enterpriseId.tsx  [NEW] 企业详情
web/src/routes/_authenticated/enterprise-bills/index.tsx     [NEW] 企业账单
web/src/routes/_authenticated/enterprise/index.tsx           [NEW] 自助概览
web/src/routes/_authenticated/enterprise/bills/index.tsx     [NEW] 自助账单
web/src/features/enterprises/      [NEW] api.ts、types.ts、constants.ts、lib/、components/、index.tsx
web/src/features/enterprise-bills/ [NEW] 账单表格、详情抽屉、回款时间线、导出
web/src/features/enterprise/       [NEW] 自助概览、用量图表、账单列表
web/src/hooks/use-sidebar-data.ts  [MODIFY] admin 组与 personal 组新增入口
web/src/i18n/locales/*.json        [MODIFY] 七语言新增英文原文 key
```

## 实施注意

- `relaykit/` 是独立模块，改动错误码后必须在 `relaykit/` 下执行 `GOWORK=off go build ./...`。
- 新增面板路由必须在 `middleware/access_token_routes.go` 恰好声明一次，否则 `TestAccessTokenRouteRulesCoverEveryDashboardRoute` 失败。
- 迁移三库兼容：SQLite 只建表与加列，不使用 `ALTER COLUMN`；行锁统一走 `lockForUpdate(tx)`。
- `common/json.go` 包装函数是唯一 JSON 出口；数据库方言差异用现有常量与分支，不手写方言 SQL。
- 企业后付生效时，服务端拒绝该用户的充值、购买套餐与订阅绑定，避免资金进错账户。
- 主账号封禁级联挂起企业；删除用户前要求企业已关闭、已出账未回款为零、无未结账单。
- 账单作废、模式切换、调额、出账、回款全部写审计；通知对象包含 root/admin 与企业主账号。

## 风险与取舍

- PostgreSQL 本机未安装：交付时如实标注未验证，或用 Docker 起临时实例补测；不得宣称三库完成。
- realtime 每个响应都会结算，业务键必须带序号，否则第二次响应会被幂等去重吞掉。
- `logs.quota` 为 int 而企业表为 int64，聚合处显式转换并做范围断言。
- 出账冻结窗口默认 120 秒会影响该企业新请求；可配置为“只告警不冻结”，但放弃桶级强校验。
- xlsx 引入一个新依赖；若希望零新增依赖，导出退化为 CSV，需在文档中说明。
- 日汇总 5 秒窗口崩溃丢增量方向是少计，有明确上界，由出账前桶级核对发现并以 crash_repair 补齐。

## 设计风格

企业财务控制台：高数据密度、层级清晰、克制而有质感。完整复用现有控制台外壳与 shadcn 设计 token，不引入第二套设计系统；仅在企业页新增一组财务语义色与数字排版规则，保证与现有页面同源。

## 页面规划

1. `/enterprises` 管理端企业列表：顶部四张 KPI 卡（企业数、授信总额、当期已用、已出账未回款）；筛选区支持关键词、计费模式、状态、使用率区间；主表格列含企业、主账号、模式、授信额度、占用、使用率进度条、状态、账期；行操作为详情、调额、切模式、挂起/恢复。
2. `/enterprises/$enterpriseId` 企业详情：左侧授信概览（可用额度大数字、环形进度、阈值提示、32 桶占用条），右侧基础信息、计费配置、开票信息三段卡片，下方按天用量折线与按模型占比；顶部提供调额、切模式、生成账单入口。
3. `/enterprise-bills` 企业账单：账单表格（账单号、企业、账期、状态、应付、已付、到期日），侧滑详情含按模型明细表（请求数、token、折前折后额度、金额）与回款时间线；生成草稿、发出、作废、登记回款均为对话框。
4. `/enterprise` 企业自助概览：桌面双列、移动单列；大号可用额度、环形进度、账期与到期日、超额提示条，按天用量折线与按模型占比，最近账单卡片。
5. `/enterprise/bills` 自助账单：账单卡片列表与详情抽屉，回款时间线只读。

## 视觉与交互

- 卡片采用 1px 边框加极轻阴影，不用重投影；金额使用等宽数字（tabular-nums），关键数字 28–34px、字重 600，标签 12–13px 次级色。
- 主色深蓝渐变用于主按钮、进度环与选中态；青绿表示可用与已回款等正向状态；琥珀与红仅用于阈值、超额与逾期，避免大面积使用。
- 微动效：卡片 hover 抬升 2px、进度环入场上浮、表格行 hover 背景、抽屉 240ms 缓动；尊重 `prefers-reduced-motion`。
- 三态齐全：加载骨架、空态插画式提示、错误态可重试；金额符号与单位统一由展示币种配置决定，禁止硬编码。
- 危险操作（作废、切模式、挂起）二次确认并展示影响面文案，root 专属入口在无权限时隐藏而非禁用。

## 响应式

桌面 1280 以上四列 KPI、双列图表；1024 以下 KPI 两列、图表堆叠；768 以下表格转卡片列表，筛选项收进抽屉，主操作固定在底部安全区。

## Agent Extensions

### Skill

- **frontend-design**
- Purpose: 在复用现有控制台外壳与 shadcn token 的前提下，打磨企业列表、企业详情、账单详情与自助概览的视觉层级、数字排版与微动效。
- Expected outcome: 产出与现有控制台同源但更精致的企业财务页面，包含 KPI 卡、阈值进度条、环形额度、明细表与回款时间线，并覆盖加载、空态、错误态与响应式降级。