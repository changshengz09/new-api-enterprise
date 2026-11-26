package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetEnterpriseTables(t *testing.T) {
	t.Helper()
	require.NoError(t, model.DB.AutoMigrate(
		&model.Enterprise{},
		&model.EnterpriseCreditBucket{},
		&model.EnterpriseCreditHold{},
		&model.EnterpriseCreditDaily{},
		&model.EnterpriseCreditAdjustment{},
		&model.BillingStatement{},
		&model.BillingStatementItem{},
		&model.OfflinePayment{},
	))
	for _, table := range []any{
		&model.Enterprise{},
		&model.EnterpriseCreditBucket{},
		&model.EnterpriseCreditHold{},
		&model.EnterpriseCreditDaily{},
		&model.EnterpriseCreditAdjustment{},
		&model.BillingStatement{},
		&model.BillingStatementItem{},
		&model.OfflinePayment{},
	} {
		require.NoError(t, model.DB.Where("1 = 1").Delete(table).Error)
	}
	model.InvalidateEnterpriseRuntimeCache()
	ResetEnterpriseDailyForTest()
}

func createTestEnterprise(t *testing.T, userId int, mode string, discount int) *model.Enterprise {
	t.Helper()
	enterprise := &model.Enterprise{
		UserId:             userId,
		Name:               "Test Enterprise",
		Code:               "TE" + time.Now().Format("150405.000000"),
		Status:             model.EnterpriseStatusEnabled,
		BillingMode:        mode,
		Currency:           model.EnterpriseCurrencyUSD,
		DiscountPermille:   discount,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
		CreditLimit:        1_000_000,
	}
	require.NoError(t, model.CreateEnterprise(enterprise))
	model.InvalidateEnterpriseRuntimeCache()
	return enterprise
}

func requireEnterpriseRuntime(t *testing.T, userId int) *model.EnterpriseRuntime {
	t.Helper()
	runtime, err := model.GetEnterpriseRuntime(userId)
	require.NoError(t, err)
	require.NotNil(t, runtime)
	return runtime
}

func TestCreditFundingPreConsumeSettleZeroRemovesHold(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9001, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9001)

	relayInfo := &relaycommon.RelayInfo{UserId: 9001, RequestId: "req-zero-delta"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(100))

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 100, used)

	require.NoError(t, funding.Settle(0))
	holds, err := model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, holds, "zero-delta settlement must delete the hold")

	used, err = model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 100, used)

	FlushEnterpriseDaily()
	quota, base, adjust, count, err := model.SumEnterpriseDaily(enterprise.Id, 0, 99999999)
	require.NoError(t, err)
	assert.EqualValues(t, 100, quota)
	assert.EqualValues(t, 100, base)
	assert.EqualValues(t, 0, adjust)
	assert.EqualValues(t, 1, count)
}

func TestCreditFundingSettleDeltaAndDiscount(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9002, model.EnterpriseBillingModePostpaid, 900)
	runtime := requireEnterpriseRuntime(t, 9002)

	relayInfo := &relaycommon.RelayInfo{UserId: 9002, RequestId: "req-delta"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(100))
	require.NoError(t, funding.Settle(20))

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 120, used)

	FlushEnterpriseDaily()
	quota, base, _, _, err := model.SumEnterpriseDaily(enterprise.Id, 0, 99999999)
	require.NoError(t, err)
	assert.EqualValues(t, 120, quota)
	assert.EqualValues(t, 133, base, "base quota is quota * 1000 / discount, rounded down")
}

func TestCreditFundingRefundIsIdempotent(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9003, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9003)

	relayInfo := &relaycommon.RelayInfo{UserId: 9003, RequestId: "req-refund"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(100))
	require.NoError(t, funding.Refund())
	require.NoError(t, funding.Refund())

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, used)
	holds, err := model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, holds)
}

func TestEnterpriseCreditAdjustmentIsIdempotent(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9004, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9004)

	applied, err := ApplyEnterpriseCreditAdjustment(runtime, 50, model.EnterpriseAdjustReasonRelay, "relay:adjust-1", "gpt-test")
	require.NoError(t, err)
	assert.True(t, applied)
	applied, err = ApplyEnterpriseCreditAdjustment(runtime, 50, model.EnterpriseAdjustReasonRelay, "relay:adjust-1", "gpt-test")
	require.NoError(t, err)
	assert.False(t, applied, "duplicate business key must be a no-op")

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 50, used)
}

func TestEnterpriseCreditRejectsSuspendedAndMissingBucket(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9005, model.EnterpriseBillingModePostpaid, 1000)

	require.NoError(t, model.SetEnterpriseBucketStatus(enterprise.Id, model.EnterpriseStatusSuspended))
	err := model.ReserveEnterpriseCredit(enterprise.Id, 0, "req-suspended", 10, 10)
	require.ErrorIs(t, err, model.ErrEnterpriseSuspended)

	missing := &model.Enterprise{
		UserId:      9006,
		Name:        "No Buckets",
		Code:        "NB9006",
		Status:      model.EnterpriseStatusEnabled,
		BillingMode: model.EnterpriseBillingModePostpaid,
	}
	require.NoError(t, model.DB.Create(missing).Error)
	err = model.ReserveEnterpriseCredit(missing.Id, 0, "req-missing", 10, 10)
	require.ErrorIs(t, err, model.ErrEnterpriseBucketMissing)
}

func TestEnterpriseCreditIdentityAndCrashRepair(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9007, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9007)

	relayInfo := &relaycommon.RelayInfo{UserId: 9007, RequestId: "req-identity"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(100))
	require.NoError(t, funding.Settle(0))
	FlushEnterpriseDaily()

	_, _, diff, err := CheckEnterpriseCreditIdentity(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, diff)

	// 模拟「桶已扣、daily 少记」：把该请求所在的桶改成 130，恒等式必须暴露差额。
	bucketNo := model.BucketNoForRequest("req-identity")
	require.NoError(t, model.DB.Model(&model.EnterpriseCreditBucket{}).
		Where("enterprise_id = ? AND bucket_no = ?", enterprise.Id, bucketNo).
		Update("credit_used", 130).Error)

	_, _, diff, err = CheckEnterpriseCreditIdentity(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 30, diff)

	repaired, err := RepairEnterpriseCreditCrash(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 30, repaired)

	_, _, diff, err = CheckEnterpriseCreditIdentity(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, diff)
}

func TestEnterpriseStatementLifecycle(t *testing.T) {
	resetEnterpriseTables(t)
	t.Setenv("ENTERPRISE_BILLING_FREEZE_WAIT_SECONDS", "0")
	enterprise := createTestEnterprise(t, 9008, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9008)

	relayInfo := &relaycommon.RelayInfo{UserId: 9008, RequestId: "req-statement"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(5_000_000))
	require.NoError(t, funding.Settle(0))
	FlushEnterpriseDaily()

	periodStart, periodEnd := model.EnterprisePeriodStart(time.Now(), enterprise.SettlementDay, enterprise.TimeZone)
	statement, err := GenerateEnterpriseStatementDraft(enterprise.Id, periodStart, periodEnd)
	require.NoError(t, err)
	require.EqualValues(t, 5_000_000, statement.TotalQuota)
	require.EqualValues(t, model.BillingStatementStatusDraft, statement.Status)

	require.NoError(t, IssueEnterpriseStatement(statement.Id))
	issued, err := model.GetBillingStatementById(statement.Id)
	require.NoError(t, err)
	assert.Equal(t, model.BillingStatementStatusIssued, issued.Status)

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, used, "issuing moves the amount out of the buckets")
	reloaded, err := model.GetEnterpriseById(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 5_000_000, reloaded.BilledUnpaid)

	half := issued.TotalAmountCents / 2
	_, err = RegisterEnterpriseStatementPayment(statement.Id, OfflinePaymentInput{AmountCents: half, Method: "bank_transfer"}, 1)
	require.NoError(t, err)
	partially, err := model.GetBillingStatementById(statement.Id)
	require.NoError(t, err)
	assert.Equal(t, model.BillingStatementStatusPartiallyPaid, partially.Status)

	_, err = RegisterEnterpriseStatementPayment(statement.Id, OfflinePaymentInput{AmountCents: issued.TotalAmountCents - half, Method: "bank_transfer"}, 1)
	require.NoError(t, err)
	paid, err := model.GetBillingStatementById(statement.Id)
	require.NoError(t, err)
	assert.Equal(t, model.BillingStatementStatusPaid, paid.Status)

	reloaded, err = model.GetEnterpriseById(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, reloaded.BilledUnpaid)

	data, err := ExportEnterpriseStatementXLSX(statement.Id)
	require.NoError(t, err)
	require.Greater(t, len(data), 2)
	assert.Equal(t, "PK", string(data[:2]), "xlsx is a zip container")

	err = VoidEnterpriseStatement(statement.Id, "test")
	require.ErrorIs(t, err, model.ErrBillingStatementStatus)
}

func TestEnterpriseStatementVoidRestoresBuckets(t *testing.T) {
	resetEnterpriseTables(t)
	t.Setenv("ENTERPRISE_BILLING_FREEZE_WAIT_SECONDS", "0")
	enterprise := createTestEnterprise(t, 9009, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9009)

	relayInfo := &relaycommon.RelayInfo{UserId: 9009, RequestId: "req-void"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(200))
	require.NoError(t, funding.Settle(0))
	FlushEnterpriseDaily()

	periodStart, periodEnd := model.EnterprisePeriodStart(time.Now(), enterprise.SettlementDay, enterprise.TimeZone)
	statement, err := GenerateEnterpriseStatementDraft(enterprise.Id, periodStart, periodEnd)
	require.NoError(t, err)
	require.NoError(t, IssueEnterpriseStatement(statement.Id))

	require.NoError(t, VoidEnterpriseStatement(statement.Id, "wrong invoice"))
	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 200, used, "voiding restores the bucket")
	reloaded, err := model.GetEnterpriseById(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, reloaded.BilledUnpaid, "voiding rolls back the receivable")
}
