package service

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/require"
)

// 账单金额以基准币分记账，导出直接按分/100 输出，不再跟随展示模式换算。
func TestBillingDisplayAmountUsesBaseCurrencyCents(t *testing.T) {
	settings := operation_setting.GetGeneralSetting()
	previousType := settings.QuotaDisplayType
	previousSymbol := settings.CustomCurrencySymbol
	previousCustomRate := settings.CustomCurrencyExchangeRate
	previousExchangeRate := operation_setting.USDExchangeRate
	t.Cleanup(func() {
		settings.QuotaDisplayType = previousType
		settings.CustomCurrencySymbol = previousSymbol
		settings.CustomCurrencyExchangeRate = previousCustomRate
		operation_setting.USDExchangeRate = previousExchangeRate
	})

	settings.QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY
	operation_setting.USDExchangeRate = 7
	require.Equal(t, "100.00", billingDisplayAmount(10_000))

	settings.QuotaDisplayType = operation_setting.QuotaDisplayTypeCustom
	settings.CustomCurrencySymbol = "€"
	settings.CustomCurrencyExchangeRate = 0.5
	require.Equal(t, "100.00", billingDisplayAmount(10_000))

	settings.QuotaDisplayType = operation_setting.QuotaDisplayTypeTokens
	require.Equal(t, "100.00", billingDisplayAmount(10_000))
	require.Equal(t, "0.01", billingDisplayAmount(1))
}
