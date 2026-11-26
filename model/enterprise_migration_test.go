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

// TestEnterpriseMigrationIsIdempotent 在真实 SQLite 文件上连续迁移两次，
// 并验证已有企业的桶行会被幂等补齐。
func TestEnterpriseMigrationIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "enterprise.db")), &gorm.Config{})
	require.NoError(t, err)

	previousDB := DB
	previousLogDB := LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	DB = db
	LOG_DB = db
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		DB = previousDB
		LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
	})
	// Windows 上文件锁必须显式关闭，否则 TempDir 清理失败；后注册先执行。
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() {
			_ = sqlDB.Close()
		})
	}

	migrate := func() error {
		return db.AutoMigrate(
			&Enterprise{},
			&EnterpriseCreditBucket{},
			&EnterpriseCreditHold{},
			&EnterpriseCreditDaily{},
			&EnterpriseCreditAdjustment{},
			&BillingStatement{},
			&BillingStatementItem{},
			&OfflinePayment{},
		)
	}
	require.NoError(t, migrate())
	require.NoError(t, migrate(), "running the same migration twice must be a no-op")

	enterprise := &Enterprise{
		UserId:      9301,
		Name:        "Migration Test",
		Code:        "MIG9301",
		Status:      EnterpriseStatusEnabled,
		BillingMode: EnterpriseBillingModePostpaid,
		Currency:    EnterpriseCurrencyUSD,
	}
	require.NoError(t, CreateEnterprise(enterprise))
	require.NoError(t, EnsureEnterpriseBuckets())
	require.NoError(t, EnsureEnterpriseBuckets())

	var bucketCount int64
	require.NoError(t, DB.Model(&EnterpriseCreditBucket{}).
		Where("enterprise_id = ? AND status = ?", enterprise.Id, EnterpriseStatusEnabled).
		Count(&bucketCount).Error)
	assert.EqualValues(t, EnterpriseCreditBucketCount, bucketCount)
}

// TestEnterpriseMigrationMySQL 在真实 MySQL 上确认账期月数列可被重复迁移。
func TestEnterpriseMigrationMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_MYSQL_DSN"))
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	require.NoError(t, db.AutoMigrate(&Enterprise{}))
	assert.True(t, db.Migrator().HasColumn(&Enterprise{}, "payment_terms_months"))
	require.NoError(t, db.AutoMigrate(&Enterprise{}), "running the same migration twice must be a no-op")
}
