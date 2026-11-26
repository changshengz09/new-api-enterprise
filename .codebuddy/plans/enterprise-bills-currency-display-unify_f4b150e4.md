---
name: enterprise-bills-currency-display-unify
overview: 统一企业账单页（/enterprise-bills）及全部企业相关页面的金额展示口径，使其严格跟随「系统设置 → 计费 → 货币与展示（/system-settings/billing/currency）」的 Display Mode（USD/CNY/CUSTOM，TOKENS 时账单金额回落 USD）；同时把「登记线下回款」输入框改为按显示币种录入并换算回 USD 分提交，并让后端 xlsx 导出同样按显示模式换算。
todos:
  - id: billing-currency-helpers
    content: 在 @/lib/currency 增加账单币种展示与反算助手，重写 formatCents 并补失败用例
    status: completed
  - id: enterprise-amounts
    content: 统一企业账单列表、详情抽屉与自助页金额调用并订阅展示配置
    status: completed
    dependencies:
      - billing-currency-helpers
  - id: payment-input
    content: 线下回款表单改为按显示币种录入、回填与换算美元分，更新账单说明
    status: completed
    dependencies:
      - enterprise-amounts
  - id: i18n-keys
    content: 补齐 7 个 locale 新增金额与说明文案并执行 bun run i18n:sync
    status: completed
    dependencies:
      - payment-input
  - id: export-display-currency
    content: 后端 xlsx 导出按显示模式换算并标注币种汇率，补 Go 单测与文档口径
    status: completed
  - id: verify-and-review
    content: 运行 typecheck、lint、vitest 与 go test，用 [skill:fix] 修复并用 [skill:frontend-code-review] 复核
    status: completed
    dependencies:
      - billing-currency-helpers
      - enterprise-amounts
      - payment-input
      - i18n-keys
      - export-display-currency
---

## 产品概述

企业账单相关页面的所有金额统一按「系统设置 → 计费 → 货币与展示（/system-settings/billing/currency）」的显示模式渲染，消除同一页面内美元/人民币混用、同一金额两种口径的问题。

## 核心功能

- 统一账单金额口径：/enterprise-bills 顶部统计卡（账单数、应结总额、已收回、未收）、列表的总额/已付金额、账单详情抽屉（总额、已付、未收、预收抵扣、按模型金额、回款时间线）全部按同一格式化规则渲染。
- 覆盖同一数据源的其它页面：/enterprise 企业自助页的账单卡片与详情弹窗；/enterprises 企业列表/详情内的金额列保持同一口径，并清理重复的金额格式化实现。
- 显示模式映射：USD 显示美元；CNY 按设置汇率折算为人民币并显示人民币符号；自定义币种按自定义汇率与符号显示；Tokens Only 模式下账单金额回落美元（账单金额不显示为 token 数量）。
- 「登记线下回款」表单跟随显示模式：金额标签显示当前币种，占位与「Fill outstanding」按显示币种回填，提交时自动换算为美元分，避免运营人员按美元数值误填。
- 导出跟随显示模式：xlsx 概览、按模型明细、回款记录中的金额按当前显示币种换算，并在概览标注账本币种、展示币种及所用换算汇率，便于财务复核。
- 账本口径不变：数据库仍以美元分记账，账单汇率与额度单位快照字段保留，仅展示与录入层做换算。

## 技术栈选择

- 前端：React 19 + TypeScript + TanStack Query + Zustand + Tailwind，沿用 `@/lib/currency`、`@/lib/format` 既有封装，i18next 七语 locale。
- 后端：Go（Gin + GORM）+ excelize 生成 xlsx，配置读取沿用 `setting/operation_setting`。
- 测试：Vitest + React Testing Library；Go 标准 `testing` + `require`。

## 实现方案

### 1. 单一金额口径（前端）

账单金额的唯一格式化入口改为 `formatBillingCurrencyFromUSD`：USD 分 → USD → 按显示模式换算。为此：

- 在 `web/src/lib/currency.ts` 增补账单语义的公开访问器，复用私有 `getBillingDisplayMeta`（Tokens Only 时回落 USD，保证账单金额永不显示 tokens）：
- `getBillingCurrencyDisplay()` 返回 `{ config, meta }`；
- `getBillingCurrencyLabel()` 返回 USD/CNY/自定义符号，Tokens Only 回落 USD；
- `parseBillingAmountToUSD(amount)` 做反向换算（汇率非正时按 1 处理，防 NaN/Infinity）。
- 重写 `web/src/features/enterprise-bills/lib.ts` 的 `formatCents(cents)`：删除 `exchangeRate` 参数，内部只调 `formatBillingCurrencyFromUSD((cents||0)/100)`。约因：`statement.exchange_rate` 恒为 1，旧实现走 `formatLocalCurrencyAmount(usd * rate)`，只套符号不乘汇率，导致明细比统计卡小 `USDExchangeRate` 倍。
- 删除 `web/src/features/enterprises/lib.ts` 中同源的死代码 `formatCents` 与失效 import（该副本无调用方；该页额度类字段已走 `formatQuota`，本身符合显示模式）。
- 所有调用点去掉 `statement.exchange_rate` 实参：`enterprise-bills/index.tsx`、`bill-detail-sheet.tsx`、`enterprise/index.tsx`。
- 组件需订阅展示配置（`useSystemConfigStore((state) => state.config.currency)`），沿用 `user-quota-cell.tsx` 的既有做法，保证切换显示模式后金额即时刷新，而非依赖重新挂载。

### 2. 回款录入反向换算

- 新增 `centsToBillingInput(cents)`（USD 分 → 显示币种可编辑金额，保留 2 位小数）与 `billingInputToCents(value)`（显示币种 → USD 分）。
- 回款表单：占位与标签使用当前币种（插值 i18n key），「Fill outstanding」填入 `centsToBillingInput(unpaidCents)`，提交时 `amount_cents = billingInputToCents(input)`；后端接口契约与账本换算（`EnterpriseCentsToQuota`、溢缴转预收）完全不变。

### 3. 导出跟随显示模式（后端）

- `service/enterprise_export.go`：把 `centsToDisplay` 替换为按展示口径换算的助手（USD 分 → USD → `operation_setting.GetUsdToCurrencyRate(operation_setting.USDExchangeRate)`；`QuotaDisplayTypeTokens` 时按 USD），`rate` 非正按 1，格式化保留 2 位小数。
- 概览页：保留「账本币种」（USD），新增「展示币种」与「换算汇率（1 USD = X）」，金额使用换算后数值；明细与回款表金额列同样换算，列头标注展示币种。`GetCurrencySymbol()` 在 Tokens 模式返回空串，需回落 `。

### 性能与可靠性

- 所有格式化均为 O(1) 纯计算，列表逐行调用无额外网络/存储开销，不新增查询与状态。
- 反向换算做边界保护：空值返回 0，非有限数返回 0，汇率非正按 1，避免出现 NaN 金额被提交。
- 未引入新依赖、未改数据库结构，blast radius 限定在企业账单相关页面与导出。

## 实现要点

- 账本语义不变：表内仍为 USD 分；`currency`/`exchange_rate`/`quota_per_unit` 快照字段保留（前端不再用于展示换算），回款接口仍收 USD 分。
- Tokens Only 模式必须回落 USD，不可改为 token 数量，保持 `getBillingDisplayMeta` 既有契约。
- 金额展示禁止直接使用 `Intl.NumberFormat`；输入精度沿用既有 digitsLarge=2 / digitsSmall=4 约定。
- 新增 i18n key 必须同时写入 7 个 locale（en/zh/zh-TW/fr/ru/ja/vi），执行 `cd web && bun run i18n:sync` 后人工补齐译文；旧 key（如 `Amount (USD)`）可保留但不再引用。
- 修 bug 先补失败用例；禁止对目录做批量 git 回滚（工作区存在大量未提交译文）。
- 验证：`cd web && bun check -b`、`bun run lint`（改动文件）、`bun run test`（受影响用例）、`gofmt` + `go test ./service/ -run Enterprise`。

## 架构设计

数据流：账单记录（USD 分）→ 前端页面调用 `formatCents` → `getBillingDisplayMeta`（读 Zustand 中的 display mode / 汇率）→ 输出展示字符串；回款表单反向：输入显示币种金额 → `parseBillingAmountToUSD` → USD 分 → 既有回款接口。后端导出：账单记录 → 展示币种换算助手（读 `general_setting`）→ xlsx 单元格 + 币种/汇率标注。前后端共用同一规则：USD/CNY/CUSTOM 按汇率换算，Tokens 回落 USD。

## 目录结构

```
web/src/lib/currency.ts                                  # [MODIFY] 新增账单币种访问器：getBillingCurrencyDisplay / getBillingCurrencyLabel / parseBillingAmountToUSD，复用私有 getBillingDisplayMeta，统一 Tokens 回落 USD 与汇率兜底
web/src/features/enterprise-bills/lib.ts                 # [MODIFY] formatCents 改为 formatBillingCurrencyFromUSD 单一路径并删除 exchangeRate 参数；新增 centsToBillingInput / billingInputToCents
web/src/features/enterprise-bills/index.tsx              # [MODIFY] 统计卡与列表金额去掉 exchange_rate 实参；订阅展示配置
web/src/features/enterprise-bills/components/bill-detail-sheet.tsx # [MODIFY] 详情金额统一 formatCents；回款表单按显示币种录入/回填/换算；说明文案改为「USD 记账 + 按展示币种换算」
web/src/features/enterprise/index.tsx                    # [MODIFY] 自助页账单卡片与详情弹窗金额去掉 exchange_rate 实参；说明文案同口径；订阅展示配置
web/src/features/enterprises/lib.ts                      # [MODIFY] 删除死代码 formatCents 及失效 import，保留 formatQuota 相关额度口径
web/src/i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json      # [MODIFY] 新增回款金额占位（带币种插值）与账单说明文案，7 个语言同步
web/src/features/enterprise-bills/__tests__/currency-format.test.ts # [NEW] 覆盖 USD/CNY/CUSTOM/TOKENS 四态与往返换算，先写失败用例再修复
web/src/features/enterprise-bills/__tests__/enterprise-bills-page.test.tsx # [MODIFY] 增加 CNY 模式下列表与统计卡金额一致性的回归用例
service/enterprise_export.go                             # [MODIFY] 导出金额按 general_setting 换算；概览新增展示币种/换算汇率；Tokens 回落 USD，rate 非正按 1
service/enterprise_export_test.go                        # [NEW] 纯换算助手单测（不依赖 DB），覆盖 CNY/USD/自定义/Tokens 与非法汇率
docs/enterprise-postpaid-billing.md                      # [MODIFY] 补充「页面与导出一律按 quota_display_type 换算，账本与快照字段不变」的口径说明
```

## 关键接口

```ts
// web/src/lib/currency.ts
export function getBillingCurrencyDisplay(): { config: CurrencyConfig; meta: DisplayMeta }
export function getBillingCurrencyLabel(): string
export function parseBillingAmountToUSD(amount: number): number

// web/src/features/enterprise-bills/lib.ts
export function formatCents(cents: number | null | undefined): string
export function centsToBillingInput(cents: number | null | undefined): number
export function billingInputToCents(amount: number): number
```

```
// service/enterprise_export.go
// 把 USD 分换算为站点展示币种金额字符串（保留 2 位小数，Tokens 模式回落 USD）
func billingDisplayAmount(cents int64) string
// 展示币种标签：USD / CNY / 自定义符号，Tokens 模式返回 "USD"
func billingDisplayCurrencyLabel() string
```

## Agent Extensions

### Skill

- **fix**
- Purpose: 在改动完成后统一执行类型检查、lint 与格式化，并修复命中问题
- Expected outcome: `bun check -b`、受影响文件 lint、格式化检查全部通过
- **frontend-code-review**
- Purpose: 复核金额格式化、币种换算与回款录入改动是否符合前端约定（复用 `@/lib/currency`、无直接 Intl、无精度丢失）
- Expected outcome: 产出针对本次改动文件的审查结论并修复指出的问题