package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withTopUpBaseCurrency(t *testing.T, base string, rate float64) {
	t.Helper()
	saved := *operation_setting.GetGeneralSetting()
	savedRate := operation_setting.USDExchangeRate
	savedQuotaPerUnit := common.QuotaPerUnit
	t.Cleanup(func() {
		*operation_setting.GetGeneralSetting() = saved
		operation_setting.USDExchangeRate = savedRate
		common.QuotaPerUnit = savedQuotaPerUnit
	})
	operation_setting.GetGeneralSetting().BaseCurrency = base
	operation_setting.USDExchangeRate = rate
	common.QuotaPerUnit = 500000
}

func TestEpayChargeMoneyFollowsBaseCurrency(t *testing.T) {
	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyUSD, 7.3)
	assert.InDelta(t, 73, epayChargeMoney(10), 1e-9)
	assert.Zero(t, epayChargeMoney(0))

	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyCNY, 7.3)
	assert.InDelta(t, 10, epayChargeMoney(10), 1e-9)

	// A CNY quote is already CNY, so the USD exchange rate does not matter.
	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyCNY, 0)
	assert.InDelta(t, 10, epayChargeMoney(10), 1e-9)

	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyUSD, 0)
	assert.Zero(t, epayChargeMoney(10))
}

func TestTopUpQuotaIsAlreadyBaseCurrency(t *testing.T) {
	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyCNY, 7.3)
	operation_setting.GetGeneralSetting().QuotaDisplayType = operation_setting.QuotaDisplayTypeCNY

	quota, err := getTopUpQuota(10)
	require.NoError(t, err)
	assert.Equal(t, 5_000_000, quota, "10 CNY credits 10 CNY worth of quota")

	maxAmount := getMaxTopUpAmount()
	assert.Positive(t, maxAmount)
}

func TestUSDOnlyChannelsRejectCNYBase(t *testing.T) {
	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyUSD, 7.3)
	assert.NoError(t, usdBaseCurrencyError("Stripe"))

	withTopUpBaseCurrency(t, operation_setting.BaseCurrencyCNY, 7.3)
	require.Error(t, usdBaseCurrencyError("Stripe"))
}
