package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	roundingTestQuotaPerUnit = 500000.0
	roundingTestDay          = 20260101
)

func TestEnterpriseStatementRoundingSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "statement-rounding.db")), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useRoundingTestDB(t, db, common.DatabaseTypeSQLite)
	verifyEnterpriseStatementRounding(t, db)
}

func TestEnterpriseStatementRoundingMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useRoundingTestDB(t, db, common.DatabaseTypeMySQL)
	verifyEnterpriseStatementRounding(t, db)
}

func useRoundingTestDB(t *testing.T, db *gorm.DB, dbType common.DatabaseType) {
	t.Helper()
	previousDB := DB
	previousLogDB := LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	DB = db
	LOG_DB = db
	common.SetDatabaseTypes(dbType, dbType)
	t.Cleanup(func() {
		DB = previousDB
		LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
	})
	require.NoError(t, db.AutoMigrate(
		&Enterprise{},
		&EnterpriseCreditBucket{},
		&EnterpriseCreditHold{},
		&EnterpriseCreditDaily{},
		&BillingStatement{},
		&BillingStatementItem{},
		&OfflinePayment{},
	))
}

// verifyEnterpriseStatementRounding 覆盖「账单金额是应收唯一权威」的核销闭环：
// 不足一分的尾差抹零后，账单付清时 billed_unpaid 必须精确归零，且桶级恒等式不变。
func verifyEnterpriseStatementRounding(t *testing.T, db *gorm.DB) {
	t.Run("full payment closes write-off", func(t *testing.T) {
		const id = 991001
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 166750)

		statement := newRoundingDraft(t, id, 166750, roundingTestQuotaPerUnit)
		assert.EqualValues(t, 33, statement.TotalAmountCents, "¥0.3335 出账按分取整为 ¥0.33")
		assert.EqualValues(t, 165000, EnterpriseBillableQuota(statement))

		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))
		assert.EqualValues(t, 165000, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Equal(t, BillingStatementStatusIssued, mustRoundingStatement(t, statement.Id).Status)
		assertRoundingIdentity(t, id)

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{
			StatementId: statement.Id,
			AmountCents: 33,
			Method:      "bank_transfer",
		}))
		enterprise := mustRoundingEnterprise(t, id)
		assert.Zero(t, enterprise.BilledUnpaid, "付清后不得残留 ¥0.0035")
		paid := mustRoundingStatement(t, statement.Id)
		assert.Equal(t, BillingStatementStatusPaid, paid.Status)
		assert.EqualValues(t, 33, paid.PaidAmountCents)
		assertRoundingIdentity(t, id)
	})

	t.Run("installments close on last payment", func(t *testing.T) {
		const id = 991002
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 166750)

		statement := newRoundingDraft(t, id, 166750, roundingTestQuotaPerUnit)
		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{StatementId: statement.Id, AmountCents: 10}))
		assert.EqualValues(t, 115000, mustRoundingEnterprise(t, id).BilledUnpaid)

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{StatementId: statement.Id, AmountCents: 10}))
		assert.EqualValues(t, 65000, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Equal(t, BillingStatementStatusPartiallyPaid, mustRoundingStatement(t, statement.Id).Status)

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{StatementId: statement.Id, AmountCents: 13}))
		assert.Zero(t, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Equal(t, BillingStatementStatusPaid, mustRoundingStatement(t, statement.Id).Status)
		assertRoundingIdentity(t, id)
	})

	t.Run("prepaid partial then cash closes", func(t *testing.T) {
		const id = 991003
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 166750)
		require.NoError(t, db.Model(&Enterprise{}).Where("id = ?", id).Update("prepaid_credit", 100000).Error)

		statement := newRoundingDraft(t, id, 166750, roundingTestQuotaPerUnit)
		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))

		issued := mustRoundingStatement(t, statement.Id)
		assert.EqualValues(t, 100000, issued.PrepaidAppliedQuota)
		assert.EqualValues(t, 20, issued.PaidAmountCents)
		assert.Equal(t, BillingStatementStatusIssued, issued.Status)
		assert.EqualValues(t, 65000, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Zero(t, mustRoundingEnterprise(t, id).PrepaidCredit)

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{StatementId: statement.Id, AmountCents: 13}))
		assert.Zero(t, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Equal(t, BillingStatementStatusPaid, mustRoundingStatement(t, statement.Id).Status)
		assertRoundingIdentity(t, id)
	})

	t.Run("void reverses issued receivable", func(t *testing.T) {
		const id = 991004
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 166750)

		statement := newRoundingDraft(t, id, 166750, roundingTestQuotaPerUnit)
		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))
		require.NoError(t, VoidBillingStatement(statement.Id, "rounding test"))

		assert.Zero(t, mustRoundingEnterprise(t, id).BilledUnpaid)
		assert.Equal(t, BillingStatementStatusVoid, mustRoundingStatement(t, statement.Id).Status)
		used, err := SumEnterpriseCreditUsed(id)
		require.NoError(t, err)
		assert.EqualValues(t, 166750, used, "作废按原始用量回补桶")
		assertRoundingIdentity(t, id)
	})

	t.Run("round-up keeps receivable consistent", func(t *testing.T) {
		const id = 991005
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 1)

		// quota_per_unit 不能被 100 整除时，分 -> quota 会进位；最后一笔回款吸收差额。
		statement := newRoundingDraft(t, id, 1, 150)
		assert.EqualValues(t, 1, statement.TotalAmountCents)
		assert.EqualValues(t, 2, EnterpriseBillableQuota(statement))
		AttachBillingStatementAmounts([]*BillingStatement{statement})
		assert.EqualValues(t, -1, statement.RoundingQuota)

		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))
		assert.EqualValues(t, 2, mustRoundingEnterprise(t, id).BilledUnpaid)

		require.NoError(t, RegisterOfflinePayment(&OfflinePayment{StatementId: statement.Id, AmountCents: 1}))
		assert.Zero(t, mustRoundingEnterprise(t, id).BilledUnpaid)
		assertRoundingIdentity(t, id)
	})

	t.Run("zero amount bill is paid at issue", func(t *testing.T) {
		const id = 991006
		resetRoundingScenario(t, db, id)
		seedRoundingUsage(t, db, id, 100)

		statement := newRoundingDraft(t, id, 100, roundingTestQuotaPerUnit)
		assert.Zero(t, statement.TotalAmountCents)
		require.NoError(t, IssueBillingStatement(statement.Id, common.GetTimestamp(), common.GetTimestamp()))

		assert.Equal(t, BillingStatementStatusPaid, mustRoundingStatement(t, statement.Id).Status)
		assert.Zero(t, mustRoundingEnterprise(t, id).BilledUnpaid)
		assertRoundingIdentity(t, id)
	})
}

func TestEnterpriseBillableQuotaFallback(t *testing.T) {
	statement := &BillingStatement{TotalQuota: 1234, TotalAmountCents: 100, QuotaPerUnit: 0}
	assert.EqualValues(t, 1234, EnterpriseBillableQuota(statement))
	assert.EqualValues(t, 0, EnterpriseBillableQuota(nil))

	AttachBillingStatementAmounts([]*BillingStatement{statement})
	assert.EqualValues(t, 1234, statement.BillableQuota)
	assert.Zero(t, statement.RoundingQuota)
}

func TestAllocateBillingStatementItemAmounts(t *testing.T) {
	items := []*BillingStatementItem{
		{ModelName: "b", Quota: 4},
		{ModelName: "a", Quota: 4},
		{ModelName: "c", Quota: 4},
	}
	// 每个明细 0.4 分，账单 1 分：余数相同按模型名升序补足，保证确定性。
	AllocateBillingStatementItemAmounts(items, 1, 1000)
	assert.EqualValues(t, 1, items[1].AmountCents)
	assert.Zero(t, items[0].AmountCents)
	assert.Zero(t, items[2].AmountCents)

	var sum int64
	for _, item := range items {
		sum += item.AmountCents
	}
	assert.EqualValues(t, 1, sum)
}

func resetRoundingScenario(t *testing.T, db *gorm.DB, id int) {
	t.Helper()
	var statements []BillingStatement
	require.NoError(t, db.Where("enterprise_id = ?", id).Find(&statements).Error)
	for _, statement := range statements {
		require.NoError(t, db.Where("statement_id = ?", statement.Id).Delete(&BillingStatementItem{}).Error)
		require.NoError(t, db.Where("statement_id = ?", statement.Id).Delete(&OfflinePayment{}).Error)
	}
	require.NoError(t, db.Where("enterprise_id = ?", id).Delete(&BillingStatement{}).Error)
	require.NoError(t, db.Where("enterprise_id = ?", id).Delete(&EnterpriseCreditDaily{}).Error)
	require.NoError(t, db.Where("enterprise_id = ?", id).Delete(&EnterpriseCreditHold{}).Error)
	require.NoError(t, db.Where("enterprise_id = ?", id).Delete(&EnterpriseCreditBucket{}).Error)
	require.NoError(t, db.Where("id = ?", id).Delete(&Enterprise{}).Error)

	enterprise := &Enterprise{
		Id:                 id,
		UserId:             id,
		Name:               fmt.Sprintf("rounding-%d", id),
		Code:               fmt.Sprintf("RT-%d", id),
		Status:             EnterpriseStatusEnabled,
		BillingMode:        EnterpriseBillingModePostpaid,
		Currency:           EnterpriseCurrencyCNY,
		DiscountPermille:   1000,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
	}
	require.NoError(t, CreateEnterprise(enterprise))
}

// seedRoundingUsage 模拟账期内已结算的用量：桶已扣、日汇总已落库。
func seedRoundingUsage(t *testing.T, db *gorm.DB, id int, quota int64) {
	t.Helper()
	require.NoError(t, db.Model(&EnterpriseCreditBucket{}).
		Where("enterprise_id = ? AND bucket_no = ?", id, 0).
		Update("credit_used", quota).Error)
	require.NoError(t, db.Create(&EnterpriseCreditDaily{
		EnterpriseId: id,
		Day:          roundingTestDay,
		ModelName:    "rounding-model",
		Quota:        quota,
		BaseQuota:    quota,
		RequestCount: 1,
	}).Error)
}

func newRoundingDraft(t *testing.T, id int, quota int64, quotaPerUnit float64) *BillingStatement {
	t.Helper()
	statement := &BillingStatement{
		EnterpriseId:     id,
		StatementNo:      fmt.Sprintf("RT-BILL-%d", id),
		PeriodStart:      1767225600,
		PeriodEnd:        1769904000,
		PeriodStartDay:   roundingTestDay,
		PeriodEndDay:     20260201,
		TotalQuota:       quota,
		TotalAmountCents: EnterpriseQuotaToCents(quota, quotaPerUnit),
		Currency:         EnterpriseCurrencyCNY,
		QuotaPerUnit:     quotaPerUnit,
		Status:           BillingStatementStatusDraft,
	}
	require.NoError(t, CreateBillingStatement(statement, nil))
	return statement
}

func mustRoundingEnterprise(t *testing.T, id int) *Enterprise {
	t.Helper()
	enterprise, err := GetEnterpriseById(id)
	require.NoError(t, err)
	return enterprise
}

func mustRoundingStatement(t *testing.T, id int) *BillingStatement {
	t.Helper()
	statement, err := GetBillingStatementById(id)
	require.NoError(t, err)
	return statement
}

// assertRoundingIdentity 复算桶级恒等式，确认尾差处理没有破坏额度账面。
func assertRoundingIdentity(t *testing.T, id int) {
	t.Helper()
	actual, err := SumEnterpriseCreditUsed(id)
	require.NoError(t, err)
	quota, _, adjust, _, err := SumEnterpriseDaily(id, 0, 99999999)
	require.NoError(t, err)
	holds, err := SumEnterpriseHolds(id)
	require.NoError(t, err)
	issued, err := SumIssuedStatementQuota(id)
	require.NoError(t, err)
	assert.Equal(t, quota+adjust+holds-issued, actual)
}
