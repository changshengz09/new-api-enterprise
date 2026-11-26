package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEnterpriseInputNormalizePaymentTermsMonths 账期只接受 1/2/3/6 个自然月，未传时默认 1。
func TestEnterpriseInputNormalizePaymentTermsMonths(t *testing.T) {
	for _, months := range model.EnterprisePaymentTermsMonthOptions {
		input, err := EnterpriseInput{Name: "Acme", Code: "ACME", PaymentTermsMonths: months}.normalize()
		require.NoError(t, err)
		assert.Equal(t, months, input.PaymentTermsMonths)
	}

	input, err := EnterpriseInput{Name: "Acme", Code: "ACME"}.normalize()
	require.NoError(t, err)
	assert.Equal(t, model.DefaultEnterprisePaymentTermsMonths, input.PaymentTermsMonths)

	for _, months := range []int{-1, 4, 12} {
		_, err := EnterpriseInput{Name: "Acme", Code: "ACME", PaymentTermsMonths: months}.normalize()
		require.EqualError(t, err, "payment terms months must be one of 1, 2, 3, 6")
	}
}
