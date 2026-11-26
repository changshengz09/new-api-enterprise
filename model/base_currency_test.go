package model

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func withBaseCurrencyProbeDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&TopUp{},
		&SubscriptionOrder{},
		&SubscriptionPlan{},
		&User{},
		&Token{},
		&Redemption{},
		&Checkin{},
		&Enterprise{},
		&BillingStatement{},
		&OfflinePayment{},
		&Task{},
		&Log{},
	))
	DB = db
	ResetBusinessDataCacheForTest()
	t.Cleanup(func() {
		DB = previousDB
		ResetBusinessDataCacheForTest()
	})
	return db
}

func clearBusinessTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, table := range []any{
		&TopUp{},
		&SubscriptionOrder{},
		&SubscriptionPlan{},
		&User{},
		&Token{},
		&Redemption{},
		&Checkin{},
		&Enterprise{},
		&BillingStatement{},
		&OfflinePayment{},
		&Task{},
		&Log{},
	} {
		require.NoError(t, db.Where("1 = 1").Delete(table).Error)
	}
	ResetBusinessDataCacheForTest()
}

func assertBusinessData(t *testing.T, expected bool) {
	t.Helper()
	locked, err := HasBusinessData()
	require.NoError(t, err)
	assert.Equal(t, expected, locked)
}

func TestHasBusinessDataFreshDeployment(t *testing.T) {
	db := withBaseCurrencyProbeDB(t)

	// The bootstrap root quota is part of an empty deployment and must not lock
	// the base currency.
	require.NoError(t, db.Create(&User{
		Username: "root",
		Role:     common.RoleRootUser,
		AffCode:  "root",
		Quota:    100_000_000,
	}).Error)
	assertBusinessData(t, false)

	// A free plan is configuration, not a trade.
	require.NoError(t, db.Create(&SubscriptionPlan{
		Title: "Free", PriceAmount: 0, TotalAmount: 0,
		DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
	}).Error)
	assertBusinessData(t, false)
}

// The probe uses dialect-neutral SELECT 1 ... LIMIT 1 and simple comparisons;
// run it against a real MySQL server when TEST_MYSQL_DSN is configured.
func TestHasBusinessDataRunsOnMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TEST_MYSQL_DSN to run the MySQL probe")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	previousDB := DB
	DB = db
	ResetBusinessDataCacheForTest()
	t.Cleanup(func() {
		DB = previousDB
		ResetBusinessDataCacheForTest()
	})

	_, err = HasBusinessData()
	require.NoError(t, err)
}

func TestHasBusinessDataLocksOnEachMoneyRecord(t *testing.T) {
	db := withBaseCurrencyProbeDB(t)

	cases := []struct {
		name string
		seed func()
	}{
		{
			name: "non-root wallet balance",
			seed: func() {
				require.NoError(t, db.Create(&User{
					Username: "user", Role: common.RoleCommonUser, AffCode: "user", Quota: 1,
				}).Error)
			},
		},
		{
			name: "used quota",
			seed: func() {
				require.NoError(t, db.Create(&User{
					Username: "used", Role: common.RoleCommonUser, AffCode: "used", UsedQuota: 1,
				}).Error)
			},
		},
		{
			name: "top-up order",
			seed: func() {
				require.NoError(t, db.Create(&TopUp{
					UserId: 1, Amount: 1, Money: 1, TradeNo: "TOPUP-1", Status: common.TopUpStatusPending,
				}).Error)
			},
		},
		{
			name: "priced subscription plan",
			seed: func() {
				require.NoError(t, db.Create(&SubscriptionPlan{
					Title: "Paid", PriceAmount: 9.9, DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
				}).Error)
			},
		},
		{
			name: "subscription plan quota",
			seed: func() {
				require.NoError(t, db.Create(&SubscriptionPlan{
					Title: "Quota", TotalAmount: 500000, DurationUnit: SubscriptionDurationMonth, DurationValue: 1,
				}).Error)
			},
		},
		{
			name: "subscription order",
			seed: func() {
				require.NoError(t, db.Create(&SubscriptionOrder{
					UserId: 1, PlanId: 1, Money: 9.9, TradeNo: "SUB-1",
				}).Error)
			},
		},
		{
			name: "token balance",
			seed: func() {
				require.NoError(t, db.Create(&Token{
					UserId: 1, Key: "token-key", RemainQuota: 1,
				}).Error)
			},
		},
		{
			name: "redemption code",
			seed: func() {
				require.NoError(t, db.Create(&Redemption{
					Key: "redemption-key", Quota: 1,
				}).Error)
			},
		},
		{
			name: "check-in record",
			seed: func() {
				require.NoError(t, db.Create(&Checkin{
					UserId: 1, CheckinDate: "2026-11-25", QuotaAwarded: 1,
				}).Error)
			},
		},
		{
			name: "enterprise",
			seed: func() {
				require.NoError(t, db.Create(&Enterprise{
					UserId: 1, Name: "Ent", Code: "ENT1", Currency: EnterpriseCurrencyUSD,
				}).Error)
			},
		},
		{
			name: "billing statement",
			seed: func() {
				require.NoError(t, db.Create(&BillingStatement{
					EnterpriseId: 1, StatementNo: "ES-1", Status: BillingStatementStatusDraft,
				}).Error)
			},
		},
		{
			name: "offline payment",
			seed: func() {
				require.NoError(t, db.Create(&OfflinePayment{
					EnterpriseId: 1, StatementId: 1, AmountCents: 100,
				}).Error)
			},
		},
		{
			name: "task quota",
			seed: func() {
				require.NoError(t, db.Create(&Task{
					UserId: 1, TaskID: "task-1", Quota: 1,
				}).Error)
			},
		},
		{
			name: "consume log",
			seed: func() {
				require.NoError(t, db.Create(&Log{
					UserId: 1, Type: LogTypeConsume, Quota: 1,
				}).Error)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearBusinessTables(t, db)
			tc.seed()
			assertBusinessData(t, true)
		})
	}
}
