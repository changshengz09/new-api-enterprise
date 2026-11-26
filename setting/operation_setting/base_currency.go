package operation_setting

import (
	"errors"

	"github.com/QuantumNous/new-api/common"

	"github.com/shopspring/decimal"
)

// 基准货币是站内额度、余额、日志、订单与账单的记账币种。美元价目表
// （模型倍率、固定价、计费表达式、工具价与上游同步结果）在结算入口按
// GetUsdToBaseRate 一次性折算成基准币额度，不在存储层改写价目表。
const (
	BaseCurrencyUSD = "USD"
	BaseCurrencyCNY = "CNY"
)

// GetBaseCurrency 返回基准货币代码。未知值按美元处理，避免手工写坏配置后
// 把全站金额当成人民币。
func GetBaseCurrency() string {
	if generalSetting.BaseCurrency == BaseCurrencyCNY {
		return BaseCurrencyCNY
	}
	return BaseCurrencyUSD
}

// NormalizeBaseCurrency 把外部输入归一化为受支持的基准货币代码。
func NormalizeBaseCurrency(value string) string {
	if value == BaseCurrencyCNY {
		return BaseCurrencyCNY
	}
	return BaseCurrencyUSD
}

// IsValidBaseCurrency 判断输入是否为受支持的基准货币代码。
func IsValidBaseCurrency(value string) bool {
	return value == BaseCurrencyUSD || value == BaseCurrencyCNY
}

// IsCNYBase 是否以人民币作为基准货币。
func IsCNYBase() bool {
	return GetBaseCurrency() == BaseCurrencyCNY
}

// GetBaseCurrencySymbol 返回基准货币符号。
func GetBaseCurrencySymbol() string {
	if IsCNYBase() {
		return "¥"
	}
	return "$"
}

// IsQuotaDisplayTypeAllowed 判断展示类型能否与基准货币共存。人民币基准下
// 只允许人民币展示；美元基准保留现有的美元、人民币、自定义与 Tokens
// 展示能力。
func IsQuotaDisplayTypeAllowed(displayType string, baseCurrency string) bool {
	if NormalizeBaseCurrency(baseCurrency) == BaseCurrencyCNY {
		return displayType == QuotaDisplayTypeCNY
	}
	switch displayType {
	case QuotaDisplayTypeUSD, QuotaDisplayTypeCNY, QuotaDisplayTypeCustom, QuotaDisplayTypeTokens:
		return true
	default:
		return false
	}
}

// GetUsdToBaseRate 返回 1 美元折算的基准货币数（美元基准为 1，人民币基准
// 取 USDExchangeRate = 1 USD 兑多少人民币）。汇率非正值时返回 0，调用方
// 必须据此拒绝换算，而不是静默按 1:1 处理。
func GetUsdToBaseRate() float64 {
	if !IsCNYBase() {
		return 1
	}
	if USDExchangeRate <= 0 {
		return 0
	}
	return USDExchangeRate
}

// GetBaseToUsdRate 返回 1 基准货币折算的美元数（美元基准为 1，人民币基准
// 取汇率倒数）。汇率非正值时返回 0，调用方必须据此拒绝换算。
func GetBaseToUsdRate() float64 {
	if !IsCNYBase() {
		return 1
	}
	if USDExchangeRate <= 0 {
		return 0
	}
	return 1 / USDExchangeRate
}

// QuotaToBaseAmount 把额度换算成基准货币金额（1 基准货币 = QuotaPerUnit 额度）。
func QuotaToBaseAmount(quota int64) decimal.Decimal {
	if common.QuotaPerUnit <= 0 {
		return decimal.Zero
	}
	return decimal.NewFromInt(quota).Div(decimal.NewFromFloat(common.QuotaPerUnit))
}

// BaseAmountToQuota 把基准货币金额换算成额度。基准币金额到额度不再乘汇率。
func BaseAmountToQuota(amount decimal.Decimal) (decimal.Decimal, error) {
	if common.QuotaPerUnit <= 0 {
		return decimal.Zero, errors.New("quota per unit is misconfigured")
	}
	return amount.Mul(decimal.NewFromFloat(common.QuotaPerUnit)), nil
}

// USDToBaseAmount 把美元金额换算成基准货币金额。人民币基准下汇率非正值时
// 拒绝换算。
func USDToBaseAmount(usd decimal.Decimal) (decimal.Decimal, error) {
	rate := GetUsdToBaseRate()
	if rate <= 0 {
		return decimal.Zero, errors.New("USD exchange rate is not configured")
	}
	return usd.Mul(decimal.NewFromFloat(rate)), nil
}

// BaseToUSDAmount 把基准货币金额换算成美元金额。人民币基准下汇率非正值时
// 拒绝换算。
func BaseToUSDAmount(base decimal.Decimal) (decimal.Decimal, error) {
	rate := GetBaseToUsdRate()
	if rate <= 0 {
		return decimal.Zero, errors.New("USD exchange rate is not configured")
	}
	return base.Mul(decimal.NewFromFloat(rate)), nil
}

// UsdPriceToQuota 把美元价目表金额换算成基准币额度：先按汇率折成基准币，
// 再按 QuotaPerUnit 折成额度。
func UsdPriceToQuota(usd decimal.Decimal) (decimal.Decimal, error) {
	base, err := USDToBaseAmount(usd)
	if err != nil {
		return decimal.Zero, err
	}
	return BaseAmountToQuota(base)
}

// QuotaToUSD 把基准币额度折回美元，用于 *_usd / 插件 cost.usd 这类对外
// 契约字段。人民币基准下汇率非正值时返回 0，调用方不应把它当作可用报价。
func QuotaToUSD(quota int64) float64 {
	if common.QuotaPerUnit <= 0 {
		return 0
	}
	rate := GetUsdToBaseRate()
	if rate <= 0 {
		return 0
	}
	return float64(quota) / common.QuotaPerUnit / rate
}
