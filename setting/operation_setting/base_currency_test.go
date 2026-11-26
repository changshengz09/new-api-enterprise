package operation_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withBaseCurrency(t *testing.T, base string, rate float64) {
	t.Helper()
	saved := *GetGeneralSetting()
	savedRate := USDExchangeRate
	savedQuotaPerUnit := common.QuotaPerUnit
	t.Cleanup(func() {
		*GetGeneralSetting() = saved
		USDExchangeRate = savedRate
		common.QuotaPerUnit = savedQuotaPerUnit
	})
	GetGeneralSetting().BaseCurrency = base
	USDExchangeRate = rate
	common.QuotaPerUnit = 500000
}

func TestBaseCurrencyValidationAndDisplayModes(t *testing.T) {
	assert.True(t, IsValidBaseCurrency(BaseCurrencyUSD))
	assert.True(t, IsValidBaseCurrency(BaseCurrencyCNY))
	assert.False(t, IsValidBaseCurrency("EUR"))
	assert.Equal(t, BaseCurrencyUSD, NormalizeBaseCurrency("EUR"))
	assert.Equal(t, BaseCurrencyCNY, NormalizeBaseCurrency(BaseCurrencyCNY))

	withBaseCurrency(t, BaseCurrencyCNY, 7.3)
	assert.True(t, IsQuotaDisplayTypeAllowed(QuotaDisplayTypeCNY, BaseCurrencyCNY))
	for _, displayType := range []string{
		QuotaDisplayTypeUSD,
		QuotaDisplayTypeTokens,
		QuotaDisplayTypeCustom,
	} {
		assert.False(t, IsQuotaDisplayTypeAllowed(displayType, BaseCurrencyCNY), displayType)
	}

	withBaseCurrency(t, BaseCurrencyUSD, 7.3)
	for _, displayType := range []string{
		QuotaDisplayTypeUSD,
		QuotaDisplayTypeCNY,
		QuotaDisplayTypeTokens,
		QuotaDisplayTypeCustom,
	} {
		assert.True(t, IsQuotaDisplayTypeAllowed(displayType, BaseCurrencyUSD), displayType)
	}
}

func TestBaseCurrencyRateAndQuotaConversions(t *testing.T) {
	withBaseCurrency(t, BaseCurrencyUSD, 7.3)
	assert.InDelta(t, 1, GetUsdToBaseRate(), 1e-12)
	assert.InDelta(t, 1, GetBaseToUsdRate(), 1e-12)
	quota, err := UsdPriceToQuota(decimal.NewFromInt(10))
	require.NoError(t, err)
	assert.True(t, quota.Equal(decimal.NewFromInt(5_000_000)), quota.String())
	usd := QuotaToUSD(5_000_000)
	assert.InDelta(t, 10, usd, 1e-9)

	withBaseCurrency(t, BaseCurrencyCNY, 7.3)
	assert.InDelta(t, 7.3, GetUsdToBaseRate(), 1e-12)
	base, err := USDToBaseAmount(decimal.NewFromInt(10))
	require.NoError(t, err)
	assert.True(t, base.Equal(decimal.NewFromFloat(73)), base.String())

	quota, err = UsdPriceToQuota(decimal.NewFromInt(10))
	require.NoError(t, err)
	// 10 USD -> 73 CNY -> 36.5M quota (500k quota per CNY).
	assert.True(t, quota.Equal(decimal.NewFromInt(36_500_000)), quota.String())
	assert.InDelta(t, 10, QuotaToUSD(36_500_000), 1e-9)

	// Base-currency amounts convert to quota without applying the rate again.
	baseQuota, err := BaseAmountToQuota(decimal.NewFromInt(10))
	require.NoError(t, err)
	assert.True(t, baseQuota.Equal(decimal.NewFromInt(5_000_000)), baseQuota.String())
	assert.True(t, QuotaToBaseAmount(5_000_000).Equal(decimal.NewFromInt(10)))
}

func TestBaseCurrencyRejectsMissingExchangeRate(t *testing.T) {
	withBaseCurrency(t, BaseCurrencyCNY, 0)
	assert.Zero(t, GetUsdToBaseRate())
	assert.Zero(t, GetBaseToUsdRate())
	_, err := USDToBaseAmount(decimal.NewFromInt(10))
	require.Error(t, err)
	_, err = UsdPriceToQuota(decimal.NewFromInt(10))
	require.Error(t, err)
	assert.Zero(t, QuotaToUSD(5_000_000))
}
