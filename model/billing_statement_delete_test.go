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

func TestDeleteDraftBillingStatementSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "statement-delete.db")), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useStatementDeleteDB(t, db, common.DatabaseTypeSQLite)
	verifyDraftStatementDeletion(t, db)
}

func TestDeleteDraftBillingStatementMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	useStatementDeleteDB(t, db, common.DatabaseTypeMySQL)
	verifyDraftStatementDeletion(t, db)
}

func useStatementDeleteDB(t *testing.T, db *gorm.DB, dbType common.DatabaseType) {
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
	require.NoError(t, db.AutoMigrate(&BillingStatement{}, &BillingStatementItem{}, &OfflinePayment{}))
}

func verifyDraftStatementDeletion(t *testing.T, db *gorm.DB) {
	t.Helper()
	const draftEnterpriseID = 990001
	const issuedEnterpriseID = 990002
	cleanupIDs := []int{draftEnterpriseID, issuedEnterpriseID}

	var stale []BillingStatement
	require.NoError(t, db.Where("enterprise_id IN ?", cleanupIDs).Find(&stale).Error)
	for _, statement := range stale {
		require.NoError(t, db.Where("statement_id = ?", statement.Id).Delete(&BillingStatementItem{}).Error)
	}
	require.NoError(t, db.Where("enterprise_id IN ?", cleanupIDs).Delete(&BillingStatement{}).Error)
	t.Cleanup(func() {
		var remaining []BillingStatement
		if db.Where("enterprise_id IN ?", cleanupIDs).Find(&remaining).Error != nil {
			return
		}
		for _, statement := range remaining {
			_ = db.Where("statement_id = ?", statement.Id).Delete(&BillingStatementItem{}).Error
		}
		_ = db.Where("enterprise_id IN ?", cleanupIDs).Delete(&BillingStatement{}).Error
	})

	statement := &BillingStatement{
		EnterpriseId: draftEnterpriseID,
		StatementNo:  "TEST-DELETE-990001",
		PeriodStart:  1767225600,
		PeriodEnd:    1767312000,
		Status:       BillingStatementStatusDraft,
	}
	require.NoError(t, CreateBillingStatement(statement, []*BillingStatementItem{
		{ModelName: "delete-test-model", Quota: 100},
	}))

	require.NoError(t, DeleteDraftBillingStatement(statement.Id))
	_, err := GetBillingStatementById(statement.Id)
	assert.ErrorIs(t, err, ErrBillingStatementNotFound)
	var itemCount int64
	require.NoError(t, db.Model(&BillingStatementItem{}).Where("statement_id = ?", statement.Id).Count(&itemCount).Error)
	assert.Zero(t, itemCount)

	issued := &BillingStatement{
		EnterpriseId: issuedEnterpriseID,
		StatementNo:  "TEST-DELETE-990002",
		PeriodStart:  1767225600,
		PeriodEnd:    1767312000,
		Status:       BillingStatementStatusIssued,
	}
	require.NoError(t, db.Create(issued).Error)
	assert.ErrorIs(t, DeleteDraftBillingStatement(issued.Id), ErrBillingStatementStatus)
}
