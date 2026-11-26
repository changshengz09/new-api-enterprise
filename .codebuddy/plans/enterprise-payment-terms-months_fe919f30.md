---
name: enterprise-payment-terms-months
overview: 把企业「账期天数」改为按自然月录入（预设 1/2/3/6 个月），到期日由「出账日 + N 天」改为「出账日 + N 个自然月、同日、月末对齐」；系统尚在开发中、无存量数据，因此直接替换字段，不做存量回填迁移。
todos:
  - id: model-payment-terms-months
    content: 新增 payment_terms_months 字段、预设白名单校验与月末对齐的 EnterpriseDueAt 算法
    status: completed
  - id: service-controller-months
    content: 服务层与控制器切换字段、归一化校验，出账到期日改用 EnterpriseDueAt
    status: completed
    dependencies:
      - model-payment-terms-months
  - id: frontend-terms-select
    content: 企业表单账期改 1/2/3/6 个月下拉并补口径说明，详情页改为展示月数
    status: completed
    dependencies:
      - service-controller-months
  - id: i18n-locales
    content: 同步七语言 locale：新增月数与说明 key，删除旧天数 key
    status: completed
    dependencies:
      - frontend-terms-select
  - id: tests-due-date
    content: 补到期日表驱动测试与 normalize 白名单测试，跑 SQLite 与 MySQL 校验
    status: completed
    dependencies:
      - model-payment-terms-months
      - service-controller-months
  - id: docs-sweep-lint
    content: 用 [subagent:code-explorer] 清理旧字段残留并更新后付费计费文档
    status: completed
    dependencies:
      - i18n-locales
      - tests-due-date
  - id: lint-verify
    content: 用 [skill:fix] 跑 gofmt、go vet、oxlint、oxfmt 与 i18n:sync 校验
    status: completed
    dependencies:
      - docs-sweep-lint
---

## 用户需求

企业管理页（/enterprises）创建或编辑企业时，「账期天数」是自由数字输入，不符合实际业务中「按自然月约定账期」的习惯。需要把账期改为按自然月选择，并让账单到期日按自然月计算。系统仍在开发中，没有存量数据，因此不需要考虑旧数据兼容与迁移。

## 产品概述

企业表单的「计费配置」区块中，「账期天数」输入框替换为「账期（自然月）」下拉选择，固定四档：1 个月（月结）、2 个月、3 个月、6 个月，默认 1 个月。账单发出时，到期日按「出账日 + N 个自然月」计算，到期日当天仍可付款，次日才算逾期。

## 核心功能

- **账期录入**：创建与编辑企业共用同一表单，账期字段改为下拉选择 1/2/3/6 个月，默认 1 个月；不再允许任意天数输入，也不提供自定义入口。
- **口径提示**：字段下方展示说明「到期日 = 出账日 + N 个自然月，同日；出账日为月末时取目标月最后一天」，让管理员提交前即可预期到期日。
- **到期日计算**：出账日加 N 个自然月取同日；若该日不存在（如 1 月 31 日加 1 个月）或出账日本身是月末，则取目标月最后一天；到期时刻取企业时区当日 23:59:59；跨年、闰年 2 月均按此规则处理。
- **详情展示**：企业详情「计费配置」中的账期显示为「N 个月」，不再显示天数。
- **服务端强校验**：仅接受 1/2/3/6，未传或传 0 时默认 1，其它值返回明确错误，不静默写入。
- **保持不变**：账期起始日（1-28，决定出账周期）、折扣、时区、额度等字段与交互不变；已发出账单的到期日不重算。

## 边界与范围

- 移除自由天数能力，特殊合同无法再录入非整月账期。
- 不做旧字段数据回填；开发库重新建表即可，遗留的旧列不影响运行。

## 技术栈

- 后端：Go 1.26、Gin、GORM v2（SQLite / MySQL 5.7.8+ / PostgreSQL 9.6+ 三库兼容）
- 前端：React 19 + TypeScript + Tailwind CSS 4 + Base UI，下拉复用 `web/src/components/ui/select.tsx`
- i18n：i18next，7 个扁平 JSON（en / zh / zh-TW / fr / ru / ja / vi）

## 实现方案

### 总体策略

把「天数」替换为「自然月」不是文案改动，`service/enterprise_statement.go:161-163` 的 `dueAt := now + PaymentTermsDays*86400` 直接决定逾期判定，必须同步改算法。方案为：字段更名 + 单一到期日算法 + 服务端白名单 + 前端下拉，全程不做兼容迁移。

### 关键决策

1. **字段直接替换**：`Enterprise.PaymentTermsDays` → `PaymentTermsMonths`（`gorm:"type:int;default:1"`）。AutoMigrate 只会新增列，旧列 `payment_terms_days` 残留在开发库中但不再读写；项目无存量数据，不做回填、不做旧列探测、不写 `DROP COLUMN`（SQLite/跨库风险高）。
2. **到期日集中到模型层**：新增 `model.EnterpriseDueAt(issuedAt, months, timeZone)`，与 `EnterprisePeriodStart` 同放 `model/enterprise_runtime.go`，时区解析沿用「`time.LoadLocation` 失败回退 `time.Local`」。service 只调用，不再出现天数算术。
3. **不用 `AddDate(0, months, 0)`**：Go 会把 1/31 + 1 月规范化为 3/3。必须先归一到目标月首取年月，再夹取日：

```
loc = 企业时区（空或非法 -> time.Local）
issued = time.Unix(issuedAt,0).In(loc)
months <= 0 -> 1
target = time.Date(issued.Year(), issued.Month()+months, 1, 0,0,0,0, loc)
lastDay = time.Date(target.Year(), target.Month()+1, 0, ...).Day()
day = min(issued.Day(), lastDay)
若 issued.Day() 已是 issued 当月最后一天 -> day = lastDay
due = time.Date(target.Year(), target.Month(), day, 23,59,59, 0, loc).Unix()
```

4. **23:59:59 而非保留出账时钟**：`model/billing_statement.go:469-476` 用 `due_at < now` 判逾期，若沿用出账时刻，到期日凌晨即被判逾期。
5. **白名单校验**：`slices.Contains(EnterprisePaymentTermsMonthOptions, months)`；`0` 视为未传并归一为 1，其余非法值返回 `payment terms months must be one of 1, 2, 3, 6`（前端 locale 需有同名 key）。

### 数据流

表单下拉（1/2/3/6）→ `payment_terms_months` → `EnterpriseInput.normalize()` 白名单 → `enterprises.payment_terms_months` → `IssueEnterpriseStatement` → `EnterpriseDueAt(now, months, tz)` → `billing_statements.due_at` → 定时任务按到期日标记逾期。

复杂度：到期日 O(1) 无分配，不在请求热路径上（仅出账时计算）。

## 实施注意事项

- **API 兼容**：`payment_terms_days` 不再解析；前后端同版本发布，未传 `payment_terms_months` 时后端默认 1。
- **i18n 安全**：`web/src/i18n/locales/*.json` 含大量未提交人工译文，只增删本需求相关 key，保持 `scripts/sync-i18n.mjs` 的 stableStringify 格式（2 空格缩进 + 结尾换行），禁止 `git checkout -- <dir>` 批量回滚。
- **UI 细节**：Base UI `Select` 需要传 `items=[{value,label}]` 才能让 `SelectValue` 显示文案，value 用字符串；下拉触发器加 `w-full` 与现有 `Field` 布局对齐。
- **前端兜底**：编辑态读取 `payment_terms_months`，为 0 或非法时回落到 1，避免受控组件空值。
- **验证口径**：`gofmt` + `go build ./...` + `go test ./model/ ./service/`；前端 `oxlint -c .oxlintrc.json`、`oxfmt -c .oxfmtrc.json --check`、`bun run i18n:sync`。数据库用真实 SQLite 跑测试，MySQL 启动一次服务确认 `AutoMigrate` 新增列成功；本机未安装 PostgreSQL，交付说明中须标注未覆盖，不得声称三库全绿。

## 架构设计

沿用现有分层，不新增模块：

- `model/`：字段定义、预设常量、校验、到期日算法
- `service/`：输入归一化与白名单、创建/更新字段写入、出账时调用算法
- `controller/`：请求体字段更名与透传
- `web/src/features/enterprises/`：类型、表单下拉、详情展示
- `web/src/i18n/locales/` 与 `docs/`：文案与文档同步

## 目录结构

```
new-api-enterprise/
├── model/
│   ├── enterprise.go                 # [MODIFY] 删除 PaymentTermsDays；新增 PaymentTermsMonths(int, default:1)、
│   │                                 #   EnterprisePaymentTermsMonthOptions={1,2,3,6}、
│   │                                 #   ValidateEnterprisePaymentTermsMonths（slices.Contains 白名单）
│   ├── enterprise_runtime.go         # [MODIFY] 新增 EnterpriseDueAt(issuedAt, months, timeZone)：
│   │                                 #   时区回退、目标年月归一、min(day,lastDay)、月末对齐、23:59:59
│   └── enterprise_due_at_test.go     # [NEW] 表驱动用例：1/15+1m→2/15、1/31+1m→2/28、闰年 2024-01-31+1m→2/29、
│                                     #   11/30+3m→次年 2/28、12/31+2m→次年 2/28、跨年、months=0/-1 归一、
│                                     #   Asia/Shanghai 与空时区、due 时刻为 23:59:59
├── service/
│   ├── enterprise.go                 # [MODIFY] EnterpriseInput.PaymentTermsMonths；normalize 默认 1 + 白名单校验；
│   │                                 #   CreateEnterprise 与 UpdateEnterprise 的 fields 写 payment_terms_months
│   ├── enterprise_statement.go       # [MODIFY] dueAt := model.EnterpriseDueAt(now, enterprise.PaymentTermsMonths,
│   │                                 #   enterprise.TimeZone)，删除 int64(PaymentTermsDays)*86400
│   └── enterprise_input_test.go      # [NEW] normalize 白名单：1/2/3/6 通过；4/12/-1 报错；0/未传归一为 1
├── controller/
│   └── enterprise.go                 # [MODIFY] enterpriseRequest.PaymentTermsMonths json:"payment_terms_months"，
│                                     #   toInput() 同步改名
├── web/src/features/enterprises/
│   ├── types.ts                      # [MODIFY] Enterprise 与 EnterprisePayload 的 payment_terms_days 改为 payment_terms_months
│   ├── components/enterprise-form-sheet.tsx  # [MODIFY] FormState.paymentTermsMonths（emptyForm '1'、toForm 读新字段）；
│   │                                          #   用 Select + SelectTrigger(w-full)/SelectValue/SelectContent/SelectItem
│   │                                          #   替换 Input，items 为 1/2/3/6；hint 说明自然月与月末对齐；
│   │                                          #   提交 payment_terms_months: Number(...) || 1
│   └── components/enterprise-detail.tsx      # [MODIFY] 账期展示改为 t('{{months}} month(s)', { months })，
│                                             #   0 值回落 1
├── web/src/i18n/locales/en.json      # [MODIFY] 新增 "Payment terms (months)"、"{{months}} month(s)"、
│                                     #   到期日说明 hint、"payment terms months must be one of 1, 2, 3, 6"；
│                                     #   删除 "Payment terms (days)"、"{{days}} days"、
│                                     #   "payment terms days must be between 0 and 365"；"Payment terms" 值保持
├── web/src/i18n/locales/{zh,zh-TW,fr,ru,ja,vi}.json  # [MODIFY] 与 en 同步增删同一批 key；
│                                                    #   zh/zh-TW 的 "Payment terms" 译文由「账期天数」改为「账期」
└── docs/enterprise-postpaid-billing.md  # [MODIFY] 字段表改为 PaymentTermsMonths int // 出账后 N 个自然月（1/2/3/6）；
                                       #   §7 补到期日算式、23:59:59 口径、月末对齐示例
```

## 关键代码结构

```
// model/enterprise.go
var EnterprisePaymentTermsMonthOptions = []int{1, 2, 3, 6}

// ValidateEnterprisePaymentTermsMonths 只接受预设档位，调用方负责把未传的 0 归一为 1。
func ValidateEnterprisePaymentTermsMonths(months int) error

// model/enterprise_runtime.go
// EnterpriseDueAt 返回出账后 N 个自然月的到期时刻（企业时区，目标日 23:59:59，月末对齐）。
func EnterpriseDueAt(issuedAt int64, months int, timeZone string) int64
```

## Agent Extensions

### SubAgent

- **code-explorer**
- Purpose: 在 Go 后端、web 前端、docs 与测试中做一次 `payment_terms_days` / `PaymentTermsDays` 残留核对，确认除计划列出的文件外没有遗漏的调用点、导出模板或测试引用。
- Expected outcome: 输出零残留确认或列出仍需修改的具体文件与行号，据此补齐，避免「前端已改、后端仍读旧字段」的半迁移状态。

### Skill

- **fix**
- Purpose: 对改动后的 Go 文件执行 `gofmt`/`go vet`，对前端文件执行 `oxlint -c .oxlintrc.json` 与 `oxfmt -c .oxfmtrc.json --check`，并校验 `bun run i18n:sync` 无缺失或多余 key。
- Expected outcome: 所有改动文件通过格式与 lint 校验，i18n 检查无告警。