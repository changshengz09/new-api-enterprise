package model

import (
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

func TestSumBillingStatementsSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "statement-summary.db")), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useStatementSummaryDB(t, db, common.DatabaseTypeSQLite)
	verifyStatementSummaryIncludesPaid(t, db)
}

func TestSumBillingStatementsMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useStatementSummaryDB(t, db, common.DatabaseTypeMySQL)
	verifyStatementSummaryIncludesPaid(t, db)
}

func useStatementSummaryDB(t *testing.T, db *gorm.DB, dbType common.DatabaseType) {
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
	require.NoError(t, db.AutoMigrate(&BillingStatement{}))
}

func verifyStatementSummaryIncludesPaid(t *testing.T, db *gorm.DB) {
	t.Helper()
	const baseEnterpriseID = 993000
	enterpriseIDs := []int{
		baseEnterpriseID + 1,
		baseEnterpriseID + 2,
		baseEnterpriseID + 3,
		baseEnterpriseID + 4,
		baseEnterpriseID + 5,
		baseEnterpriseID + 6,
	}

	var stale []BillingStatement
	require.NoError(t, db.Where("enterprise_id IN ?", enterpriseIDs).Find(&stale).Error)
	for _, statement := range stale {
		require.NoError(t, db.Where("statement_id = ?", statement.Id).Delete(&BillingStatementItem{}).Error)
	}
	require.NoError(t, db.Where("enterprise_id IN ?", enterpriseIDs).Delete(&BillingStatement{}).Error)
	t.Cleanup(func() {
		var remaining []BillingStatement
		if db.Where("enterprise_id IN ?", enterpriseIDs).Find(&remaining).Error != nil {
			return
		}
		for _, statement := range remaining {
			_ = db.Where("statement_id = ?", statement.Id).Delete(&BillingStatementItem{}).Error
		}
		_ = db.Where("enterprise_id IN ?", enterpriseIDs).Delete(&BillingStatement{}).Error
	})

	before, err := SumBillingStatements()
	require.NoError(t, err)

	statements := []*BillingStatement{
		{EnterpriseId: enterpriseIDs[0], StatementNo: "TEST-SUMMARY-PAID", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusPaid, TotalAmountCents: 10000, PaidAmountCents: 10000},
		{EnterpriseId: enterpriseIDs[1], StatementNo: "TEST-SUMMARY-ISSUED", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusIssued, TotalAmountCents: 5000},
		{EnterpriseId: enterpriseIDs[2], StatementNo: "TEST-SUMMARY-PARTIAL", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusPartiallyPaid, TotalAmountCents: 3000, PaidAmountCents: 1000},
		{EnterpriseId: enterpriseIDs[3], StatementNo: "TEST-SUMMARY-OVERDUE", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusOverdue, TotalAmountCents: 2000, PaidAmountCents: 500},
		{EnterpriseId: enterpriseIDs[4], StatementNo: "TEST-SUMMARY-DRAFT", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusDraft, TotalAmountCents: 9999},
		{EnterpriseId: enterpriseIDs[5], StatementNo: "TEST-SUMMARY-VOID", PeriodStart: 1767225600, PeriodEnd: 1767312000, Status: BillingStatementStatusVoid, TotalAmountCents: 8888},
	}
	for _, statement := range statements {
		require.NoError(t, db.Create(statement).Error)
	}

	after, err := SumBillingStatements()
	require.NoError(t, err)
	assert.EqualValues(t, 4, after.TotalStatements-before.TotalStatements)
	assert.EqualValues(t, 20000, after.TotalCents-before.TotalCents)
	assert.EqualValues(t, 11500, after.PaidCents-before.PaidCents)
	assert.EqualValues(t, 8500, after.UnpaidCents-before.UnpaidCents)
}
