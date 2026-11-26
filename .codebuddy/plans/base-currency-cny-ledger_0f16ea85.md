---
name: base-currency-cny-ledger
overview: 在「货币与展示」页新增部署级基准货币（USD/CNY），以基准币作为额度、余额、日志、充值、套餐与企业账单的记账与展示币种；模型价目表仍按美元维护并在结算入口一次性折算；有业务数据后锁定基准币；人民币基准下显示模式固定为人民币，支付通道按可换算/不兼容即拒绝处理。
todos:
  - id: backend-base-currency
    content: 后端新增基准币配置、锁定探测、状态暴露与旧 Price 幂等迁移
    status: completed
  - id: backend-pricing
    content: 用 [subagent:code-explorer] 审计并改造计价链路：倍率、固定价、表达式、音频、工具费、违规费、日志与 *_usd 契约
    status: completed
    dependencies:
      - backend-base-currency
  - id: backend-payments
    content: 改造充值、订阅与支付通道的报价、加额度、通道币种守卫
    status: completed
    dependencies:
      - backend-base-currency
  - id: backend-enterprise
    content: 企业账单改为基准币记账，更新回款、Excel 导出与设计文档
    status: completed
    dependencies:
      - backend-base-currency
  - id: frontend-currency-core
    content: 前端接入 baseCurrency，重构金额格式化与 quota 双向换算
    status: completed
    dependencies:
      - backend-base-currency
  - id: frontend-settings
    content: 设置页新增基准币下拉、锁定态、显示模式联动与支付页币种文案
    status: completed
    dependencies:
      - frontend-currency-core
  - id: frontend-money-pages
    content: 钱包、套餐、日志、企业账单页面按基准币与通道币种展示
    status: completed
    dependencies:
      - frontend-currency-core
  - id: verification
    content: 补双库与前端测试，运行 [skill:code-reviewer]、[skill:frontend-code-review]、[skill:fix] 完成验收
    status: completed
    dependencies:
      - backend-pricing
      - backend-payments
      - backend-enterprise
      - frontend-settings
      - frontend-money-pages
---

## 产品概述

在系统设置「货币与展示」页新增部署级“基准货币”，让人民币部署从记账、报价到展示都以人民币为口径；美元部署保持现状。基准货币只能在系统尚无业务数据时选择，定型后锁定。

## 核心功能

- **基准货币选择**：`/system-settings/billing/currency` 页面顶部新增“基准货币”下拉，可选美元或人民币，附说明“决定全站额度、订单、账单与报价的记账币种”。
- **定型锁定**：全新空库可选择；一旦存在充值、订阅、额度、日志、兑换码、企业账单或回款等业务数据，下拉置灰并提示“已产生业务数据，基准货币不可更改”，服务端同时拒绝绕过前端的修改。
- **显示模式联动**：基准货币为人民币时，显示模式固定为“元”，不再提供美元、自定义货币、Tokens Only；基准货币为美元时，显示模式保持现状，可选美元、元、自定义货币、Tokens Only。
- **全站金额口径**：用户余额、额度、已用额度、令牌额度、日志成本、充值到账额度、订阅套餐额度、企业账单与线下回款全部按基准货币记账；模型定价页、用量日志、账单和导出展示对应币种。
- **支付通道**：易支付按人民币结算，人民币基准下 1:1，美元基准下按汇率把美元报价换算为人民币实收；Waffo 要求通道币种与基准币一致；Stripe、Creem、Waffo Pancake 固定美元价对象，人民币基准下下单直接拒绝并给出可翻译提示。
- **企业后付费账单**：账单币种、应付金额、已付金额、预收抵扣、线下回款和 Excel 导出跟随基准货币；历史账单保留自身币种快照。
- **视觉与交互**：基准货币下拉与既有表单风格一致；切换时联动显示/隐藏汇率、自定义币种、显示模式字段；人民币基准下出现信息条，说明记账口径、模型价目表折算方式和不可用支付通道；锁定态保留 tooltip 说明。

## 技术栈

- 后端：Go 1.26、Gin、GORM v2、`shopspring/decimal`；沿用现有 `setting/config` 配置注册与 `model.Option` 存储，不新增数据库列。
- 前端：React 19、TypeScript、Rsbuild、Tailwind CSS、Base UI、TanStack Query、Zustand；沿用 `useSettingsForm`、`useUpdateOption`、`useSystemOptions` 和 `lib/currency.ts` 体系。
- 数据库：SQLite、MySQL、PostgreSQL；本机验证 SQLite 与 MySQL（`TEST_MYSQL_DSN="root:123456@tcp(127.0.0.1:3306)/new-api?charset=utf8mb4&parseTime=True"`），PostgreSQL 未安装需如实标注。
- 测试：Go `testing` 与 testify；前端 Vitest 与 Testing Library；格式校验用 `gofmt`、`oxlint`、`oxfmt`。

## 关键决策与取舍

### 1. 币种层次

- **基准币是内部记账币种**：`users.quota`、`used_quota`、`tokens.remain_quota`、`logs.quota`、订阅 `TotalAmount`、充值 `Amount`、套餐 `PriceAmount`、充值与订阅订单 `Money`、企业账单分、线下回款分，全部按基准币解释。
- **美元价目表保留**：`ModelRatio`、`ModelPrice`、`CompletionRatio/CacheRatio/ImageRatio/AudioRatio`、`billing_setting.billing_expr` 系数、`tool_price_setting.prices`、上游模型价格同步结果仍按美元维护。原因是表达式系数无法安全批量重写，上游同步会再次写回美元；改写存储倍率不可逆且会破坏同步。
- **唯一换算点**：
- USD 价目到基准币额度：`quota = usdPrice × UsdToBaseRate × QuotaPerUnit`。
- 基准币金额到额度：`quota = baseAmount × QuotaPerUnit`，不再乘汇率。
- 额度到基准币金额：`baseAmount = quota ÷ QuotaPerUnit`。
- `QuotaPerUnit` 语义改为“每 1 基准币对应多少额度”，默认仍 500000；人民币基准下 1 元等于 500000 额度。
- 该方案在记账、扣费、日志、余额、订单、账单层面完全实现人民币口径；只是价目表输入仍来自美元。若后续要求在存储层把每个倍率数字改写成人民币，需要单列表达式改写与上游同步改造，风险显著更高。

### 2. 基准币配置与校验

新增 `setting/operation_setting/base_currency.go`：

- 常量 `BaseCurrencyUSD`、`BaseCurrencyCNY`。
- `GetBaseCurrency()`、`IsCNYBase()`、`IsValidBaseCurrency()`、`NormalizeBaseCurrency()`。
- `GetUsdToBaseRate()`：USD 基准返回 1；CNY 基准返回 `USDExchangeRate`，非正值返回 0 并在金额换算处 fail-closed。
- `GetBaseToUsdRate()`：USD 基准返回 1；CNY 基准返回 `1 / USDExchangeRate`。
- `IsQuotaDisplayTypeAllowed(displayType, baseCurrency)`：USD 基准允许 `USD/CNY/CUSTOM/TOKENS`；CNY 基准仅允许 `CNY`。
- `QuotaToBaseAmount`、`BaseAmountToQuota`、`UsdPriceToQuota` 等单点 helper，禁止调用点自行乘汇率。

`GeneralSetting` 增加 `BaseCurrency string json:"base_currency"`，默认 `USD`。`GetStatus` 增加 `base_currency`；`GetOptions` 增加合成项 `BaseCurrencyLocked`，读取失败按已锁定处理。

`controller/option.go UpdateOption` 增加：

- `case "general_setting.base_currency"`：校验 USD 或 CNY；目标值不等于当前值时调用 `model.HasBusinessData()`，为真则拒绝；读取失败也拒绝。
- `case "general_setting.quota_display_type"`：用 `IsQuotaDisplayTypeAllowed` 拒绝非法组合。
- 保存基准币时用 `model.UpdateOptionsBulk` 同时写入基准币和归一化后的展示模式，避免两步写入产生非法中间态。
- 审计只记录 `option.update` 与 key，不记录值。

`model/option.go` 的旧字段兼容逻辑改为：`DisplayInCurrencyEnabled=true` 写当前基准币；`false` 在 USD 基准写 `TOKENS`，在 CNY 基准写 `CNY`。`LoadOptionsFromDatabase` 载入后归一化非法展示模式，避免手工改库后运行时出现人民币基准加美元展示。

### 3. 定型锁定

新增 `model/base_currency.go` 的 `HasBusinessData()`，用方言通用的 `SELECT 1 ... LIMIT 1` 探测，不使用 `COUNT`。探测范围比参考实现更严，因为本次切换的是记账币种：

- `top_ups` 任意行。
- `subscription_orders` 任意行。
- `subscription_plans` 中 `price_amount > 0 OR total_amount > 0`。
- `users` 中 `quota <> 0 OR used_quota <> 0`。
- `tokens` 中 `remain_quota <> 0 OR used_quota <> 0`。
- `redemptions` 任意行（未使用兑换码也按当前币种解释）。
- `checkins` 任意行。
- `enterprises` 任意行（企业币种）。
- `billing_statements` 任意行。
- `offline_payments` 任意行。
- 主库 `logs` 有行；若日志外置或关闭，用 `users.used_quota` 代理。
- 可选 `tasks`、`midjourneys` 中 `quota <> 0`。

表不存在时按无数据处理；首次探测为 true 后可在进程内缓存，避免每次 `GetOptions` 全量探测。测试需提供缓存重置手段。

### 4. 计价链路改造

统一定义 `PriceData.UsdToBaseRate`（`types/price_data.go`），在请求开始时从 `operation_setting.GetUsdToBaseRate()` 取值并冻结；预扣与结算必须使用同一快照，避免请求中途改汇率导致不一致。

需要改造的计价点：

- `relay/helper/price.go`：倍率预扣、固定价预扣、按次/按量、阶梯预扣。
- `service/text_quota.go`：倍率结算、固定价结算、Gemini 音频输入、工具调用附加费。
- `service/quota.go`：`calculateAudioQuota` 的固定价与倍率路径；`CalcOpenRouterCacheCreateTokens` 保持 USD 成本推导，不重复乘汇率。
- `service/image_billing.go`、`service/violation_fee.go`、`relay/relay_task.go`：所有固定价或倍率转额度处乘 `UsdToBaseRate`。
- `pkg/billingexpr/types.go` 的 `BillingSnapshot` 增加 `UsdToBaseRate`（旧快照 0 视为 1）；`pkg/billingexpr/settle.go` 的 `quotaConversion` 使用该字段；`modelPriceHelperTiered` 写入快照；`service/tiered_settle.go` 刷新分组比例时保留该字段。
- `relay/requestplugin/report.go`、`socket.go`、`task_report.go`：`cost.USD = quota / QuotaPerUnit / UsdToBaseRate`，保持对插件契约的 USD 语义。
- `controller/billing.go`：`*_usd` 字段统一按 `quota / QuotaPerUnit / UsdToBaseRate` 输出，删除按展示类型换算的逻辑；这是“基准币记账”的明确例外，避免破坏 OpenAI 兼容客户端。
- `logger/logger.go`：`FormatQuota`、`LogQuota` 先算 `baseAmount = quota / QuotaPerUnit`，再按展示模式输出；CNY 基准下不再二次乘汇率。

所有中间金额在生成时就归一化为基准币额度，禁止把未乘汇率的工具费/音频费与已乘汇率的阶梯额度直接相加。

### 5. 充值、订阅与支付通道

- 充值 `amount` 统一为基准币额度；`getTopUpQuota`、`getMinTopup`、`getMaxTopUpAmount` 改为基准币口径，非 TOKENS 时 `quota = amount × QuotaPerUnit`。
- `TopUp.Amount` 存基准币额度；`TopUp.Money` 存通道实际收款币种金额：
- 易支付：CNY；USD 基准下 `charge = basePay × USDExchangeRate`，CNY 基准下 `charge = basePay`。
- Stripe：USD，仅 USD 基准可用。
- Creem：产品币种，仅 USD 基准可用。
- Waffo：`WaffoCurrency`，必须等于基准币。
- Waffo Pancake：USD，仅 USD 基准可用。
- 加额度路径：
- 易支付、Waffo、Waffo Pancake 按 `TopUp.Amount × QuotaPerUnit`。
- Stripe 保持现有按 `Money` 加额度，避免改变存量行为；CNY 基准下直接拒绝。
- Creem 仍把 `Amount` 作为 quota。
- `ManualCompleteTopUp` 对 Stripe 保持按 `Money`，其余按 `Amount`。
- 新增 `usdBaseCurrencyError` 与 `baseCurrencyMismatchError` 守卫，Stripe/Creem/Pancake 在 CNY 基准下、Waffo 币种不一致时拒绝下单。
- 订阅：`plan.Currency` 写基准币；`calcSubscriptionBalanceQuota = price × QuotaPerUnit`；epay 订阅实收按基准币乘汇率规则；Stripe/Creem/Pancake 订阅在 CNY 基准下拒绝。
- 前端支付确认同时展示“到账额度（基准币）”与“实付金额（通道币种）”，按支付方式推断实际币种，避免把 CNY 实收显示成 USD。

### 6. 企业后付费账单

- `Enterprise.Currency` 改为基准币；`ValidateEnterpriseCurrency` 接受当前基准币，创建/更新时强制写入。
- `BillingStatement.Currency` 取 `enterprise.Currency`；金额列改为基准币分；`EnterpriseQuotaToCents` 保持 `quota ÷ QuotaPerUnit × 100`，语义改为基准币分。
- `ExchangeRate` 存 `GetUsdToBaseRate()` 作为美元价目表参考汇率快照，不再参与金额换算；`QuotaPerUnit` 快照保留。
- `OfflinePayment.AmountCents` 为基准币分；`Currency` 取账单币种；`QuotaAmount = cents ÷ 100 × QuotaPerUnit`。
- `service/enterprise_export.go` 直接按分除以 100 输出，表头用 `statement.Currency`；删除按展示模式乘汇率的逻辑；可附“参考汇率 1 USD = X CNY”。
- 前端 `enterprise-bills/lib.ts` 的 `formatCents` 改为基准币格式化；回款输入与提交改为基准币分直接换算。
- 修订 `docs/enterprise-postpaid-billing.md` 中“无 base_currency、企业币种固定 USD、账单金额存 USD 分”的决策与汇率快照说明。

### 7. 前端金额体系

`CurrencyConfig` 增加 `baseCurrency: 'USD' | 'CNY'`，默认 `USD`；`status-query.ts` 映射 `base_currency`；`auth/types.ts` 两处 status 类型补字段。

`lib/currency.ts` 统一提供：

- `getBaseCurrencyRate(config)`：CNY 基准取 `usdExchangeRate`，USD 基准取 1。
- `getBaseMoneyMeta(config)`：基准币自身的符号与汇率，CNY 基准为 CNY/1，USD 基准为 USD/1。
- `formatBaseAmount(amountBase)`：把基准币金额按展示模式格式化；CNY 基准直接显示元；USD 基准加 CNY 展示时乘汇率；TOKENS 时换算为额度。
- `formatCurrencyFromUSD` 保持“入参是 USD”的语义，用于模型价目表、日志单价、`*_usd`。
- `formatBillingCurrencyFromUSD` 在 TOKENS 时回落基准币。
- `formatQuotaWithCurrency(quota)`：非 TOKENS 时先 `quota / QuotaPerUnit` 得基准币金额，再走 `formatBaseAmount`；禁止先当 USD 再乘展示汇率。
- `parseQuotaFromDollars`、`quotaUnitsToDollars`、`quotaUnitsToEditableAmount` 改为“展示金额与基准币与额度”的双向换算。
- 新增 `formatPaymentAmount(amount, currency)`，按支付通道实际币种格式化，不跟随展示模式。

`lib/format.ts` 的 `formatQuota`、`formatLogQuota` 自动继承基准币逻辑；注释改为“QuotaPerUnit 等于每 1 基准币额度”。

前端页面改造：

- 钱包预设金额直接用基准币展示；`calculatePresetPricing` 不再乘 `usdExchangeRate`；支付确认按通道币种展示实付。
- 账单历史 `Amount` 用基准币，`Money` 按 provider 推断通道币种。
- 订阅价格、余额成本、订单金额按基准币；CNY 基准下隐藏或禁用 Stripe/Creem/Pancake 支付入口。
- 用量日志成本走 `formatLogQuota`；模型单价继续走 `formatBillingCurrencyFromUSD`，`model_ratio × 2` 仍是 USD/1M。
- 企业账单按基准币分格式化。
- 管理端用户额度、兑换码、邀请奖励、签到额度、令牌额度统一走 `formatQuota` 与 `parseQuotaFromDollars`，文案说明“额度按基准币计价”。

### 8. 设置页 UI

- `PricingSection` 顶部新增基准货币下拉；`section-registry.tsx` 传入 `base_currency` 与 `baseCurrencyLocked`；`billing/index.tsx` 与 `types.ts` 增加默认值和类型。
- 锁定态 disabled 并显示提示；未锁定可选择，保存后 `STATUS_RELATED_KEYS` 触发 status 刷新。
- CNY 基准下显示模式固定为元，隐藏自定义币种、Tokens Only、`DisplayInCurrencyEnabled` 开关；USD 基准保持现状。
- CNY 基准下必须显示 `USDExchangeRate`，标签为“1 USD 等于多少 CNY，用于美元价目表折算”；`QuotaPerUnit` 描述改为“每 1 基准货币对应的额度数量”。
- 支付设置页顶部增加“本页金额均按基准货币 X 录入”；`Price`、`StripeUnitPrice`、`WaffoUnitPrice` 标签改为“每 1 基准币额度的售价”；最低充值额标签使用基准币；CNY 基准下给 Stripe/Creem/Pancake 卡片加不可用提示；`WaffoCurrency` 显示基准币或提示必须一致。
- 金额预设编辑器与折扣弹窗的 ` 改为基准币符号，预设值不乘展示汇率。
- 7 个 locale 逐 key 新增英文源串，不使用脚本覆盖已有译文。

### 9. 兼容性与迁移

- 既有部署没有 `base_currency`，默认 USD，因已有数据而锁定 USD，行为不变。
- `Price` 旧语义是“本地货币（CNY）每 1 USD 额度”，新语义是“基准币每 1 基准币额度”。启动时仅当数据库中存在 `Price` 选项行且不存在 `base_currency` 时，执行一次性迁移：`newPrice = oldPrice / USDExchangeRate`，写入 marker 选项 `base_currency_price_migrated`；全新部署默认 `Price=1`，不迁移。
- `StripeUnitPrice` 保持存量值不变，避免改变 Stripe 实际价对象与预览；仅将默认值改为 1，并修正标签。`WaffoUnitPrice`、`WaffoPancakeUnitPrice` 默认 1 保持不变。
- 不新增数据库列；企业币种、账单币种字段已存在。`BillingSnapshot` 新增字段是 JSON 快照，旧日志反序列化为 0 时按 1 处理。
- 迁移函数放入 `model/main.go` 的启动迁移序列，在 `model.InitOptionMap()` 之后执行，保证幂等；SQLite 与 MySQL 各启动两次验证。

### 10. 性能、可靠性与安全

- 锁定探测使用 `SELECT 1 ... LIMIT 1`，避免大表 `COUNT`；`GetOptions` 是低频管理端接口，可接受；一旦锁定可在进程内缓存 true。
- 金额换算全程 `decimal`，保留 `WalletQuotaFromDecimalStrict`、`QuotaFromDecimalChecked` 的溢出保护与饱和日志。
- 汇率非正值时拒绝换算，不静默按 1 处理，避免错价。
- 支付通道不匹配时 fail-closed，返回带 `message_key` 的可翻译错误，不写敏感信息到日志。
- 审计只记录配置 key，不记录价格、密钥或汇率值。

## 架构图

```mermaid
flowchart LR
  A[USD 价目表<br/>ModelRatio/ModelPrice/Expr/ToolPrice] -->|乘 UsdToBaseRate| B[基准币金额]
  B -->|乘 QuotaPerUnit| C[quota 记账]
  C -->|除 QuotaPerUnit| B
  B --> D[余额/日志/账单/展示]
  E[后台录入金额<br/>充值/套餐/通道单价] -->|乘 QuotaPerUnit| C
  F[展示模式] -->|基准币到展示币| D
  G[基准币配置] -->|锁定与校验| E
```

## 目录结构

```text
setting/operation_setting/general_setting.go        [MODIFY] 增加 BaseCurrency 字段与默认值
setting/operation_setting/base_currency.go          [NEW]    基准币常量、汇率、展示模式合法性与金额 helper
setting/operation_setting/payment_setting_old.go    [MODIFY] Price 默认 1，补充基准币语义注释
setting/payment_stripe.go                           [MODIFY] StripeUnitPrice 默认 1，补充币种语义
controller/option.go                                [MODIFY] 基准币与展示模式校验、批量保存、BaseCurrencyLocked
controller/misc.go                                  [MODIFY] /api/status 暴露 base_currency
controller/billing.go                               [MODIFY] *_usd 按 quota/QPU/rate 输出
controller/topup.go                                 [MODIFY] 额度换算、epay 人民币实收、锁定口径
controller/topup_stripe.go                          [MODIFY] CNY 基准拒绝、金额口径
controller/topup_creem.go                           [MODIFY] CNY 基准拒绝、产品币种校验
controller/topup_waffo.go                           [MODIFY] WaffoCurrency 与基准币一致校验
controller/topup_waffo_pancake.go                   [MODIFY] CNY 基准拒绝、金额口径
model/base_currency.go                              [NEW]    HasBusinessData 锁定探测与探测缓存
model/topup.go                                      [MODIFY] 各通道加额度按基准币口径，Stripe 保持 Money
model/subscription.go                               [MODIFY] calcSubscriptionBalanceQuota 按基准币
model/option.go                                     [MODIFY] 旧 DisplayInCurrencyEnabled 映射、载入后归一化
model/main.go                                       [MODIFY] 启动迁移挂载
controller/subscription.go                          [MODIFY] plan.Currency 取基准币
controller/subscription_payment_epay.go             [MODIFY] 人民币实收与订单金额
controller/subscription_payment_stripe.go           [MODIFY] CNY 基准拒绝
controller/subscription_payment_creem.go            [MODIFY] CNY 基准拒绝
controller/subscription_payment_waffo_pancake.go    [MODIFY] CNY 基准拒绝
relay/helper/price.go                               [MODIFY] 预扣金额乘 UsdToBaseRate 并写入 PriceData 快照
service/text_quota.go                               [MODIFY] 倍率/固定价/音频/工具费结算乘汇率
service/quota.go                                    [MODIFY] 音频计费乘汇率
service/image_billing.go                            [MODIFY] 图片按次/按量计费乘汇率
service/violation_fee.go                            [MODIFY] 违规费乘汇率
service/tiered_settle.go                            [MODIFY] 刷新分组比例时保留汇率快照
relay/relay_task.go                                 [MODIFY] 任务计费乘汇率
relay/requestplugin/report.go                       [MODIFY] cost.USD 折回美元
relay/requestplugin/socket.go                       [MODIFY] cost.USD 折回美元
relay/requestplugin/task_report.go                  [MODIFY] cost.USD 折回美元
pkg/billingexpr/types.go                            [MODIFY] BillingSnapshot 增加 UsdToBaseRate
pkg/billingexpr/settle.go                           [MODIFY] quotaConversion 使用汇率快照
types/price_data.go                                 [MODIFY] PriceData 增加 UsdToBaseRate
logger/logger.go                                    [MODIFY] FormatQuota/LogQuota 按基准币输出
model/billing_statement.go                          [MODIFY] 账单金额改为基准币分，币种注释与默认值
model/enterprise.go                                 [MODIFY] 企业币种跟随基准币
service/enterprise_statement.go                     [MODIFY] 出账币种、参考汇率与金额口径
service/enterprise_export.go                        [MODIFY] Excel 直接按账单币种输出
docs/enterprise-postpaid-billing.md                 [MODIFY] 修订币种决策与风险说明

web/src/stores/system-config-store.ts               [MODIFY] CurrencyConfig 增加 baseCurrency
web/src/lib/status-query.ts                         [MODIFY] 映射 base_currency
web/src/features/auth/types.ts                      [MODIFY] status 类型补 base_currency
web/src/lib/currency.ts                             [MODIFY] 基准币格式化、quota 双向换算、支付币种格式化
web/src/lib/format.ts                               [MODIFY] formatQuota/formatLogQuota 跟随基准币
web/src/features/system-settings/types.ts           [MODIFY] BillingSettings 增加基准币与锁定字段
web/src/features/system-settings/billing/index.tsx  [MODIFY] 默认值增加 base_currency/BaseCurrencyLocked
web/src/features/system-settings/billing/section-registry.tsx [MODIFY] 传入基准币与锁定态
web/src/features/system-settings/general/pricing-section.tsx  [MODIFY] 基准币下拉、锁定、显示模式联动、提示
web/src/features/system-settings/hooks/use-update-option.ts   [MODIFY] STATUS_RELATED_KEYS 增加基准币
web/src/features/system-settings/integrations/payment-settings-section.tsx [MODIFY] 币种标签、通道不可用提示
web/src/features/system-settings/integrations/waffo-settings-section.tsx   [MODIFY] 通道币种与单价标签
web/src/features/system-settings/integrations/amount-options-visual-editor.tsx [MODIFY] 基准币符号
web/src/features/system-settings/integrations/amount-discount-dialog.tsx      [MODIFY] 基准币符号
web/src/features/wallet/index.tsx                   [MODIFY] 移除预设汇率乘法
web/src/features/wallet/lib/format.ts               [MODIFY] 预设计价改基准币
web/src/features/wallet/components/recharge-form-card.tsx [MODIFY] 金额标签与预设展示
web/src/features/wallet/components/subscription-plans-card.tsx [MODIFY] 套餐价与余额成本
web/src/features/wallet/components/dialogs/payment-confirm-dialog.tsx [MODIFY] 到账额度与实付分离
web/src/features/wallet/components/dialogs/billing-history-dialog.tsx [MODIFY] 订单金额按通道币种
web/src/features/wallet/my-orders-page.tsx          [MODIFY] 订单金额与币种
web/src/features/subscriptions/lib/plan-form.ts     [MODIFY] 提交基准币
web/src/features/subscriptions/components/subscriptions-mutate-drawer.tsx [MODIFY] 价格标签与 Pancake 入口
web/src/features/subscriptions/components/dialogs/subscription-purchase-dialog.tsx [MODIFY] 余额成本与通道可用性
web/src/features/subscriptions/components/dialogs/user-subscriptions-dialog.tsx [MODIFY] 去掉美元硬编码
web/src/features/usage-logs/components/dialogs/details-dialog.tsx [MODIFY] 确认 quota 走基准币格式化
web/src/features/usage-logs/components/columns/common-logs-columns.tsx [MODIFY] 确认成本与单价口径
web/src/features/enterprise-bills/lib.ts            [MODIFY] 账单分按基准币格式化
web/src/features/pricing/**                         [MODIFY] 模型价目表保持 USD 到展示币种换算
web/src/features/model-pricing/currency.ts          [MODIFY] 定价编辑器按基准币展示与回填
web/src/i18n/locales/{en,zh,zh-TW,fr,ru,ja,vi}.json [MODIFY] 新增基准币与通道提示文案
```

## 关键代码结构

后端单点换算契约：

```
func GetBaseCurrency() string
func IsCNYBase() bool
func GetUsdToBaseRate() float64
func GetBaseToUsdRate() float64
func IsQuotaDisplayTypeAllowed(displayType string, baseCurrency string) bool
func UsdPriceToQuota(usdPrice decimal.Decimal) (decimal.Decimal, error)
func BaseAmountToQuota(amount decimal.Decimal) (decimal.Decimal, error)
func QuotaToBaseAmount(quota int64) decimal.Decimal
```

前端配置契约：

```ts
export type BaseCurrency = 'USD' | 'CNY'

export interface CurrencyConfig {
  baseCurrency: BaseCurrency
  displayInCurrency: boolean
  quotaDisplayType: CurrencyDisplayType
  quotaPerUnit: number
  usdExchangeRate: number
  customCurrencySymbol: string
  customCurrencyExchangeRate: number
}
```

## 实施顺序

1. 先落后端基准币配置、锁定探测、状态与迁移，保证 USD 部署行为不变。
2. 再改计价链路，用测试锁定“USD 基准不变、CNY 基准乘汇率”的不变量。
3. 然后改充值、订阅、支付通道与企业账单。
4. 前端先改货币核心与状态，再改设置页，最后改各金额页面。
5. 最后跑 SQLite 与 MySQL 双库启动、前后端测试、格式化与代码评审。

## 验证方案

- 后端单测：基准币 helper、展示模式合法性、空库可改与有数据拒绝、Price 迁移幂等；USD 与 CNY 基准下倍率、固定价、阶梯表达式、音频、工具费、违规费、任务费的 quota；预扣与结算一致；各充值通道报价与加额度；epay 双基准；Waffo 币种不一致拒绝；Stripe/Creem/Pancake CNY 基准拒绝；订阅余额扣费与 epay 实收；企业账单分、回款、导出。
- 前端单测：USD 基准加 CNY 展示、CNY 基准加 CNY 展示、TOKENS、CUSTOM 四种格式化；设置页锁定与联动；钱包预设与支付确认；套餐价格与余额成本；企业账单格式。
- 手工回归：全新库选 CNY 走充值、模型调用、日志、订阅、出账、回款全链路；全新库选 USD 走 epay 人民币实收；既有库确认基准币置灰且 Price 迁移后实收金额不变；CNY 基准下三条美元通道被拒绝并提示。
- 数据库：SQLite 与 MySQL 各启动两次验证迁移幂等；记录版本与结果；PostgreSQL 未验证需明确标注。

## Agent Extensions

### SubAgent

- **code-explorer**
- Purpose: 审计全仓 `common.QuotaPerUnit`、`formatQuota`、`formatCurrencyFromUSD`、`formatLocalCurrencyAmount` 的所有调用点，确认计价与展示改造无遗漏。
- Expected outcome: 输出后端与前端逐文件调用清单，标注每处应使用“USD 价目表换算”“基准币金额格式化”还是“通道币种格式化”。

### Skill

- **code-reviewer**
- Purpose: 评审后端基准币配置、锁定探测、计价换算、支付通道守卫与企业账单改造。
- Expected outcome: 输出可执行缺陷清单，确认无二次换算、无预扣结算不一致、无数据库方言问题、无越权改动。
- **frontend-code-review**
- Purpose: 评审前端货币格式化、设置页联动、钱包/套餐/日志/企业账单页面的口径一致性。
- Expected outcome: 确认基准币与展示币不串、支付实收币种正确、i18n key 齐全、锁定态与条件渲染正确。
- **fix**
- Purpose: 收敛 Go 的 gofmt 与前端 oxlint/oxfmt 问题。
- Expected outcome: 所有改动文件通过格式与 lint 校验。