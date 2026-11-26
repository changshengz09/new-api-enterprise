---
name: enterprise-bills-month-period
overview: 把 /enterprise-bills「生成草稿」弹窗里的「账期开始 / 账期结束」两个日期字段合并为一个「账期」月份选择器；提交 `period_month`(YYYY-MM)，由后端在企业时区内解析为「当月 1 日 00:00:00 → 下月 1 日 00:00:00（不含）」的自然月区间并生成草稿。无数据库结构变更。
todos:
  - id: backend-month-range
    content: 新增 model.EnterpriseCalendarMonthRange 并补充表驱动单测
    status: completed
  - id: controller-period-month
    content: 在 CreateEnterpriseBillDraft 支持 period_month，兼容旧字段与留空回退
    status: completed
    dependencies:
      - backend-month-range
  - id: frontend-month-picker
    content: 把生成草稿弹窗改为单个账期月份字段并提交 period_month
    status: completed
  - id: i18n-and-docs
    content: 清理 7 个 locale 的废弃 key，并更新后付费计费文档第 7 节
    status: completed
    dependencies:
      - frontend-month-picker
  - id: tests-and-verify
    content: 更新页面 vitest 用例并运行 go test、vitest、oxlint、格式检查
    status: completed
    dependencies:
      - controller-period-month
      - i18n-and-docs
---

## 用户需求

把 `/enterprise-bills` 企业账单页「生成草稿」弹窗中的「账期开始」「账期结束」两个日期字段，合并为一个「账期」字段。选择某个月份后，系统自动匹配该月 1 日 00:00:00 到月末 23:59:59 这段时间，并按这段时间生成账单草稿。

## 产品概述

管理员在生成账单草稿时不再需要手动挑选起止两天，只需选定一个月份，整月用量即可聚合成草稿。页面其余部分（列表、统计卡、发出/作废/回款）不变。

## 核心功能

- **单一月份选择**：弹窗内「账期」为一个月份输入框，取代原来的两个日期框。
- **自动匹配整月**：选中月份后，字段下方显示该月的起止时间（如 `2026-10-01 00:00:00 → 2026-10-31 23:59:59`），提交后按该区间聚合草稿。
- **未来月份不可选**：只能选当前月及之前的月份。
- **留空沿用当前账期**：不选月份时仍按企业当前账期生成（保留现有行为），并带清空按钮。
- **同月去重**：同企业同月再次生成时，返回已有草稿（沿用现有规则）。

## 补充说明

- 「账期」按自然月计算，不受企业结算日影响。
- 账期结束在数据层保存为「下月 1 日 00:00:00（不含）」。它与「月末 23:59:59」覆盖的时间完全相同，并且与系统现有的聚合口径一致，否则会漏掉当月最后一天的用量。
- 起止时间按企业所在时区计算，而不是按管理员浏览器的时区。

## 技术栈

沿用项目现有技术栈，不引入新依赖：

- 后端：Go 1.26 + Gin，`controller/enterprise_bill.go` 与 `model/enterprise_runtime.go` 内的 `time` 标准库用法。
- 前端：React 19 + TypeScript，原生 `<Input type='month'>`（与本页原有 `type='date'` 的做法一致）。
- 国际化：`react-i18next`，7 个 locale 文件。

## 实现方案

### 关键决策

**1. 新增请求字段 `period_month`（`YYYY-MM`），由服务端解析区间**

前端只提交月份字符串，不自己算时间戳。服务端在 `CreateEnterpriseBillDraft` 中按企业时区解析为 `[当月 1 日 00:00:00, 下月 1 日 00:00:00)`。

原因：

- 日汇总聚合 `SumEnterpriseDaily` / `ListEnterpriseUsageByModel` 用的是 `day >= start AND day < end`，日志聚合 `SumEnterpriseLogUsage` 用的是 `created_at >= start AND created_at < end`，全部是半开区间。若把结束时间存成月末 23:59:59，`endDay` 就是月末当天，当月最后一天的用量会被排除。
- `billing_statements` 有唯一索引 `(enterprise_id, period_start, period_end)`。「留空 = 当前账期」生成的账单结束时间是下月 1 日 00:00:00。若月份选择的结束时间不同，结算日为 1 的企业同一个月可以生成两张账单，发出后 0 号桶会被重复扣减。两者边界一致时，唯一索引才能去重。
- 现有两个日期框把结束日按当天 00:00:00 提交，同样会漏掉结束日当天的用量。改为月份选择后该问题消失。

**2. 时区在服务端按 `enterprise.TimeZone` 计算**

日汇总桶按企业时区切天。浏览器本地时间在管理员与企业不同时区时会切错天。

**3. 月份控件用原生 `type='month'`**

现有 `DatePicker` / `Calendar` 是 react-day-picker 的日网格，不适合只选月份。原生控件无需新增依赖。

### 分支优先级（`CreateEnterpriseBillDraft`）

1. `period_month` 非空：解析月份；格式非法或月份起点晚于当前时间时返回 `Invalid parameters`。
2. 否则 `period_start` 和 `period_end` 均大于 0：沿用旧逻辑（保持旧调用兼容）。
3. 否则：回退到 `EnterprisePeriodStart`（当前账期），行为不变。

### 性能与影响面

- 无数据库模型、迁移、SQL 变更，不触发三数据库矩阵验证。
- 仅新增一个纯函数，时间复杂度 O(1)，无额外查询。
- `service.GenerateEnterpriseStatementDraft` 不改动。

## 目录结构

```
new-api-enterprise/
├── controller/
│   └── enterprise_bill.go                    # [MODIFY] enterpriseBillRequest 新增 PeriodMonth；
│                                              #   CreateEnterpriseBillDraft 增加月份解析分支，旧字段与留空回退保持不变
├── model/
│   ├── enterprise_runtime.go                  # [MODIFY] 新增 EnterpriseCalendarMonthRange(year, month, timeZone)，放在
│   │                                          #   EnterpriseDayRange 与 EnterprisePeriodStart 之间，时区回退方式与二者一致
│   └── enterprise_month_range_test.go         # [NEW] 表驱动单测：30/31 天月份、闰年 2 月、平年 2 月、12 月跨年、
│                                              #   指定时区下的 Unix 边界、非法时区回退 time.Local、空时区回退，
│                                              #   以及结算日=1 时与 EnterprisePeriodStart 边界一致（保证唯一索引去重）
├── docs/
│   └── enterprise-postpaid-billing.md        # [MODIFY] 第 7 节「生成草稿」补充 period_month 口径与半开区间说明
└── web/src/
    ├── features/enterprise-bills/
    │   ├── index.tsx                          # [MODIFY] draftStart/draftEnd 合并为 draftMonth；弹窗改为单个「账期」
    │   │                                      #   月份输入 + 清空按钮 + 起止时间预览；submitDraft 改传 period_month
    │   ├── api.ts                             # [MODIFY] createBillDraft 入参增加 period_month?: string
    │   └── __tests__/enterprise-bills-page.test.tsx  # [MODIFY] createBillDraft 提到 vi.hoisted；
    │                                              #   新增「选月份后只带 period_month」「留空不带账期字段」用例
    └── i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json  # [MODIFY] 删除废弃的 "Period start"、"Period end"；
                                                       #   若清空按钮需要文案则新增 "Clear"（en 为 "Clear"，zh 为「清空」）
```

## 关键代码结构

```
// model/enterprise_runtime.go
// EnterpriseCalendarMonthRange 返回 year 年 month 月在企业时区的
// [首日 00:00:00, 次月首日 00:00:00) 半开区间。
func EnterpriseCalendarMonthRange(year int, month time.Month, timeZone string) (time.Time, time.Time)

// controller/enterprise_bill.go
type enterpriseBillRequest struct {
	EnterpriseId int    `json:"enterprise_id"`
	PeriodMonth  string `json:"period_month"` // "YYYY-MM"，优先于 period_start/period_end
	PeriodStart  int64  `json:"period_start"`
	PeriodEnd    int64  `json:"period_end"`
}
```

```ts
// web/src/features/enterprise-bills/api.ts
export async function createBillDraft(payload: {
  enterprise_id: number
  period_month?: string
  period_start?: number
  period_end?: number
}): Promise<{ success: boolean; message?: string; data?: BillingStatement }>
```

## 实施注意事项

- **月份解析**：用 `time.Parse("2006-01", req.PeriodMonth)` 取 year 与 month，再交给 `EnterpriseCalendarMonthRange`；区间终点用 `start.AddDate(0, 1, 0)` 得到，可正确处理月末天数与闰年。
- **前端预览**：当月天数用 `new Date(Date.UTC(year, month, 0))` 取，纯日历计算，不受浏览器时区影响；只做展示，不参与提交。
- **`max` 属性**：月份输入的 `max` 设为当前年月（浏览器本地）。
- **locale 文件**：只精确替换涉及的 key 对应行，不整文件重写；不要对 `web/src/i18n/locales` 做任何 `git checkout --` 批量回滚。
- **Go 约定**：`gofmt`；该接口不涉及 JSON 编解码调用，现有 `c.ShouldBindJSON` 保持不变。
- **不自动执行** `bun run build`。

## 范围外（既有问题，不在本次处理）

- 列表与导出显示的账期结束日是「不含」的那一天（如 10 月账单显示为 `2026-10-01 - 2026-11-01`），所有账单均如此，历史数据也如此。
- 结算日不为 1 的企业，自然月草稿与当前账期草稿可能时间重叠；原来的任意日期区间同样存在该风险。