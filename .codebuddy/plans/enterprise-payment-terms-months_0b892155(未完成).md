---
name: enterprise-payment-terms-months
overview: 把企业「账期天数」改为按自然月录入（预设 1/2/3/6 个月），到期日由「出账日 + N 天」改为「出账日 + N 个自然月、同日、月末对齐」，并完成存量 payment_terms_days→months 的幂等映射迁移与前后端/i18n/测试同步。
todos:
  - id: due-date-helper
    content: 在 model 新增 payment_terms_months 字段、预设校验、最近档位映射与月末对齐的 EnterpriseDueAt 算法
    status: pending
  - id: terms-backfill-migration
    content: 在 model/main.go 的 AutoMigrate 之后接入幂等回填迁移，把存量账期天数折算为月数档位
    status: pending
    dependencies:
      - due-date-helper
  - id: service-controller-wiring
    content: 服务层与控制器切换到 payment_terms_months，出账到期日改用 EnterpriseDueAt 计算
    status: pending
    dependencies:
      - due-date-helper
  - id: frontend-form-select
    content: 前端表单改为 1/2/3/6 个月预设下拉并补口径说明，详情页改为展示月数
    status: pending
    dependencies:
      - service-controller-wiring
  - id: i18n-and-lint
    content: 用 [skill:fix] 补齐七语言 key 并跑 oxlint、oxfmt 与 i18n:sync 校验
    status: pending
    dependencies:
      - frontend-form-select
  - id: tests-sqlite-mysql
    content: 新增到期日表驱动测试与 SQLite、MySQL 迁移幂等和回填映射测试
    status: pending
    dependencies:
      - terms-backfill-migration
      - service-controller-wiring
  - id: docs-and-sweep
    content: 用 [subagent:code-explorer] 清理旧字段残留并更新后付费计费文档的账期口径
    status: pending
    dependencies:
      - frontend-form-select
      - tests-sqlite-mysql
---

## 产品概述

将企业管理页（/enterprises）创建/编辑企业时的「账期天数」数字输入，改为按自然月计算账期：管理员只需选择「1 / 2 / 3 / 6 个月」中的一档，系统据此计算账单到期日。表单不再出现任意天数输入，避免出现 47 天、83 天这类无法对账的账期。

## 核心功能

- **录入方式变更**：创建与编辑企业的「计费配置」区块中，「账期天数」输入框替换为下拉选择，选项为 1 个月（月结）、2 个月、3 个月（季结）、6 个月（半年结）；默认 1 个月。
- **口径说明可见**：字段下方给出说明「出账日 + N 个自然月，同日到期；遇月末取当月最后一天」，让管理员在提交前就能预期到期日。
- **到期日按自然月对齐**：账单发出时，到期日 = 出账日 + N 个自然月；若出账日在月末，到期日取目标月最后一天；若目标月没有对应日（如 1 月 31 日 + 1 个月），取目标月最后一天。到期日当天内不算逾期。
- **详情页展示**：企业详情「计费配置」中的账期展示为「N 个月」，不再显示天数。
- **存量企业平滑过渡**：已存在的企业按原天数自动折算到最近的一档月数（约 30 天→1 个月、60 天→2 个月、90 天→3 个月、180 天→6 个月），升级后列表与详情直接显示月数，无需人工重录。
- **服务端强校验**：只接受 1/2/3/6 四档；其它值返回明确错误，不静默写入。

## 边界与范围

- 不保留自定义天数入口，兼容特殊合同的自由天数能力被移除。
- 仅影响「付款期限」这一项；账期起始日（1-28，决定出账周期）保持不变。
- 已发出的账单到期日不重算，只对新发出的账单生效。

## 技术栈

- 后端：Go 1.26、Gin、GORM v2（必须同时兼容 SQLite / MySQL 5.7.8+ / PostgreSQL 9.6+）
- 前端：React 19 + TypeScript + Tailwind CSS 4 + Base UI，表单控件复用 `web/src/components/ui/select.tsx`
- i18n：i18next，7 个 locale 扁平 JSON（en / zh / zh-TW / fr / ru / ja / vi）

## 实现方案

### 总体策略

把「天」换成「自然月」不是纯前端文案改动：`service/enterprise_statement.go:162` 的 `dueAt := now + PaymentTermsDays*86400` 决定了账单逾期判定，必须同步改算法。方案是「新增权威字段 + 单一到期日计算点 + 一次性幂等回填 + 前端预设下拉」四段式改造，避免双写与双口径。

### 关键决策与取舍

1. **新增列 `payment_terms_months`，不复用旧列改名**：旧列语义是「天数」，原地改语义会让存量 30 被读成 30 个月，风险极高。结构体移除 `PaymentTermsDays` 后，GORM 不会删除旧列，升级库保留一个只读死列，全新建库不再创建；回滚到旧版本时该列停留在最后写入值（默认 30），需在文档中标注。
2. **用 0 作为「未迁移」哨兵，而非 `default:1`**：若新列 `gorm:"default:1"`，MySQL/PostgreSQL 在 `ADD COLUMN` 时会把存量行填成 1，迁移无法区分「30 天折算的 1」与「用户本来选 1」。因此新列取 `gorm:"type:int;default:0"`，回填条件固定为 `WHERE payment_terms_months = 0`，天然幂等；应用层写入永远不小于 1，0 不会由业务产生。
3. **回填必须放在 `AutoMigrate` 之后**：`model/main.go` 的 `migrateDB()` 中自定义迁移（325-341 行）先于 `AutoMigrate`（342-390 行，`&Enterprise{}` 在 379 行）执行，新列尚不存在。回填函数在 `EnsureEnterpriseBuckets()` 附近调用，并以 `HasColumn(&Enterprise{}, "payment_terms_days")` 早退（全新库无旧列，直接跳过）。
4. **最近预设映射**：以天数为锚 1→30、2→60、3→90、6→180；`days <= 0 → 1`，`<= 45 → 1`，`<= 75 → 2`，`<= 135 → 3`，`> 135 → 6`（6 为上限档，365 天也落 6，避免超出预设集合）。
5. **到期日集中在模型层计算**：抽 `model.EnterpriseDueAt(issuedAt, months, timeZone) int64`，与 `EnterprisePeriodStart` 同放 `model/enterprise_runtime.go`（时区处理模式一致：`time.LoadLocation` 失败回退 `time.Local`）。`service` 只做调用，不再出现天数字面量算术。
6. **到期时刻取 23:59:59（企业时区）**：`model/billing_statement.go:472` 用 `due_at < now` 判逾期，若沿用出账时的时钟秒数，当天凌晨就会被判逾期，与「月结到期日」业务直觉冲突。
7. **服务端白名单而非宽松范围**：用户明确要求只允许预设值。`slices.Contains(EnterprisePaymentTermsMonthOptions, months)` 校验，错误文案走可翻译英文 key。

### 到期日算法（要点）

```
loc = 企业时区（空或非法 -> time.Local）
issued = time.Unix(issuedAt,0).In(loc)
months <= 0 -> 1
targetY, targetM = 由 issued 的年月 + months 归一化得到（不要直接 AddDate，避免 1/31 + 1m 溢出为 3/3）
lastDayOfTarget = 目标月天数
day = min(issued.Day(), lastDayOfTarget)
若 issued.Day() 已是 issued 所在月最后一天 -> day = lastDayOfTarget（月末对齐）
due = time.Date(targetY, targetM, day, 23, 59, 59, 0, loc)
```

复杂度 O(1)，无分配，不改动任何热路径；回填是一次性 O(n)，按档位分组后最多 4 条 `UPDATE ... WHERE id IN (...)`，在单事务内完成。

### 数据流

表单下拉（1/2/3/6）→ `payment_terms_months` 请求字段 → `EnterpriseInput.normalize()` 白名单校验 → `enterprises.payment_terms_months` → 出账 `IssueEnterpriseStatement` → `EnterpriseDueAt(now, months, tz)` → `billing_statements.due_at` → 定时任务 `MarkOverdueBillingStatements` 按到期日判逾期。

## 实施注意事项

- **不要 `DROP COLUMN`**：SQLite 与跨库风险高，旧列保留即可；不要为新列写 `default:1`。
- **不要用 `AddDate(0, months, 0)` 算到期日**：Go 会把 1/31 + 1 月规范化为 3/3，必须手算目标年月再夹取日期。
- **迁移日志**：复用 `common.SysLog(common.LogText("backfilled enterprise payment terms months: %d rows", n))`，只在 n > 0 时打印，避免每次启动刷屏。
- **API 兼容性**：旧字段 `payment_terms_days` 不再解析；前端与后端同版本发布，未传 `payment_terms_months` 时后端默认 1。
- **i18n 安全**：`web/src/i18n/locales/*.json` 含大量未提交的人工译文，只增删本需求相关 key，保持 `scripts/sync-i18n.mjs` 的 stableStringify 格式（2 空格缩进 + 结尾换行），禁止 `git checkout -- <dir>` 批量回滚。
- **前端校验**：沿用 `web/src/features/enterprises/index.tsx` 的 Select 用法（`items` 属性 + `SelectTrigger`/`SelectValue`/`SelectContent`/`SelectItem`），提交前把字符串转 number。
- **数据库验证口径**：本机只跑真实 SQLite + MySQL（`TEST_MYSQL_DSN`）；PostgreSQL 本机未安装，交付说明中必须标注未覆盖原因，不得声称三库全绿。
- **已发出账单**：`due_at` 只在 issue 时写入一次，不做历史重算；如需修正走作废重出。

## 架构设计

沿用现有分层，不新增模块：

- 模型层（`model/`）：字段定义、选项常量、校验、天数→月数映射、`EnterpriseDueAt` 时区日期算法、启动回填迁移。
- 服务层（`service/`）：`EnterpriseInput` 归一化与白名单、创建/更新字段写入、出账时调用到期日算法。
- 控制器层（`controller/`）：请求体字段更名，透传 service。
- 前端（`web/src/features/enterprises`）：表单下拉、详情展示、类型定义。
- i18n 与文档：locale 文件与 `docs/enterprise-postpaid-billing.md` 同步。

## 目录结构

```
new-api-enterprise/
├── model/
│   ├── enterprise.go                # [MODIFY] 删除 PaymentTermsDays，新增 PaymentTermsMonths(int, default:0)、
│   │                                #   EnterprisePaymentTermsMonthOptions={1,2,3,6}、ValidateEnterprisePaymentTermsMonths、
│   │                                #   NearestEnterprisePaymentTermsMonths(days) 最近预设映射（阈值 45/75/135，>135 归 6）
│   ├── enterprise_runtime.go        # [MODIFY] 新增 EnterpriseDueAt(issuedAt, months, timeZone)：时区解析复用现有模式，
│   │                                #   手算目标年月、min(day,lastDay)、月末对齐、时刻 23:59:59
│   ├── main.go                      # [MODIFY] migrateDB() 在 AutoMigrate 之后新增 migrateEnterprisePaymentTermsMonths()；
│   │                                #   函数内 HasColumn(payment_terms_days) 早退、WHERE months=0 分组批量 UPDATE、事务内执行、幂等
│   ├── enterprise_due_at_test.go    # [NEW] 表驱动：1/15+1m、1/31+1m、闰年 2024-01-31+1m、11/30+3m、12/31+2m、
│   │                                #   跨年、months=0/-1 归一、Asia/Shanghai 与空时区、23:59:59 断言
│   └── enterprise_migration_test.go # [MODIFY] 新增回填用例：真实 SQLite 临时文件，AutoMigrate 后手动 ADD COLUMN
│                                    #   payment_terms_days，写入 0/30/45/60/90/180/365 天，连跑两次回填断言映射
│                                    #   {1,1,1,2,3,6,6} 且第二次 0 行受影响；TEST_MYSQL_DSN 存在时用独立临时库覆盖
│                                    #   同一场景并 DROP DATABASE，未设置则 t.Skip
├── service/
│   ├── enterprise.go                # [MODIFY] EnterpriseInput 字段改 PaymentTermsMonths；normalize 默认 1 + 白名单校验
│   │                                #   （错误文案 "payment terms months must be one of 1, 2, 3, 6"）；
│   │                                #   创建与更新 fields 写 payment_terms_months
│   └── enterprise_statement.go      # [MODIFY] dueAt := model.EnterpriseDueAt(now, enterprise.PaymentTermsMonths, enterprise.TimeZone)，
│                                    #   删除 int64(PaymentTermsDays)*86400
├── controller/
│   └── enterprise.go                # [MODIFY] enterpriseRequest.PaymentTermsMonths json:"payment_terms_months"，
│                                    #   toInput() 同步改名
├── web/src/features/enterprises/
│   ├── types.ts                     # [MODIFY] Enterprise 与 EnterprisePayload 的 payment_terms_days 改为 payment_terms_months
│   ├── components/enterprise-form-sheet.tsx  # [MODIFY] FormState.paymentTermsMonths（emptyForm 默认 '1'、toForm 读新字段）；
│   │                                          #   「Payment terms (days)」Input 换成 Select（items=1/2/3/6，label 走 t()），
│   │                                          #   hint 说明自然月与月末对齐；提交 payment_terms_months: Number(...) || 1
│   └── components/enterprise-detail.tsx      # [MODIFY] 「Payment terms」展示改为 t('{{months}} months', ...)，
│                                             #   避免 0 值直接显示（回落 1）
├── web/src/i18n/locales/en.json     # [MODIFY] 新增 Payment terms (months)、{{months}} months、四档选项 label、
│                                    #   自然月/月末对齐 hint、新校验错误 key；删除 Payment terms (days)、{{days}} days、
│                                    #   payment terms days must be between 0 and 365
├── web/src/i18n/locales/{zh,zh-TW,fr,ru,ja,vi}.json  # [MODIFY] 与 en 同步增删同一批 key（人工译文，禁止整文件重写）
└── docs/enterprise-postpaid-billing.md  # [MODIFY] 字段表改为 PaymentTermsMonths int // 出账后 N 个自然月（1/2/3/6）；
                                       #   §7 补到期日算式、23:59:59 口径、存量天数→月数映射表、旧列保留与回滚说明
```

## 关键代码结构

```
// model/enterprise.go
var EnterprisePaymentTermsMonthOptions = []int{1, 2, 3, 6}

// ValidateEnterprisePaymentTermsMonths 只接受预设档位，空值由调用方归一为 1。
func ValidateEnterprisePaymentTermsMonths(months int) error

// NearestEnterprisePaymentTermsMonths 把存量账期天数折算到最近预设档位。
func NearestEnterprisePaymentTermsMonths(days int) int

// model/enterprise_runtime.go
// EnterpriseDueAt 返回出账后 N 个自然月的到期时刻（企业时区，目标日 23:59:59，月末对齐）。
func EnterpriseDueAt(issuedAt int64, months int, timeZone string) int64
```

## Agent Extensions

### SubAgent

- **code-explorer**
- Purpose: 在全仓库（Go 后端、web 前端、docs、测试）做一次 `payment_terms_days` / `PaymentTermsDays` 残留清单核对，确认除已列出文件外没有遗漏的调用点、导出模板或测试引用。
- Expected outcome: 输出一份零残留确认（或列出仍需修改的具体文件与行号），并据此补齐修改，避免出现前端已改、后端仍读旧字段的半迁移状态。

### Skill

- **fix**
- Purpose: 对改动后的前端文件执行 `oxlint -c .oxlintrc.json` 与 `oxfmt -c .oxfmtrc.json --check`，对后端执行 `gofmt` 与 `go vet`，修正格式化与 lint 问题。
- Expected outcome: 所有改动文件通过 lint/格式校验，`bun run i18n:sync` 报告无缺失或多余 key，可安全提交。