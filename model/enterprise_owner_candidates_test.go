package model

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func newEnterpriseOwnerCandidateSQLite(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "enterprise-owner.db")), &gorm.Config{})
	require.NoError(t, err)
	// Windows 上文件锁必须显式关闭，否则 TempDir 清理失败。
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	require.NoError(t, db.AutoMigrate(&User{}, &Enterprise{}))
	return db
}

func useEnterpriseOwnerCandidateDB(t *testing.T, db *gorm.DB, dbType common.DatabaseType) {
	t.Helper()
	previousDB, previousLogDB := DB, LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	DB, LOG_DB = db, db
	common.SetDatabaseTypes(dbType, dbType)
	t.Cleanup(func() {
		DB, LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
	})
}

// runEnterpriseOwnerCandidateAssertions 用唯一后缀隔离数据，可复用在不同数据库上。
func runEnterpriseOwnerCandidateAssertions(t *testing.T) {
	t.Helper()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	owner := &User{
		Username:    "owner-" + suffix,
		DisplayName: "Owner " + suffix,
		Email:       "owner-" + suffix + "@example.com",
		Status:      common.UserStatusEnabled,
		AffCode:     "aff-owner-" + suffix,
	}
	other := &User{
		Username:    "other-" + suffix,
		DisplayName: "Other " + suffix,
		Email:       "other-" + suffix + "@example.com",
		Status:      common.UserStatusEnabled,
		AffCode:     "aff-other-" + suffix,
	}
	deleted := &User{
		Username:    "gone-" + suffix,
		DisplayName: "Gone " + suffix,
		Email:       "gone-" + suffix + "@example.com",
		Status:      common.UserStatusEnabled,
		AffCode:     "aff-gone-" + suffix,
	}
	require.NoError(t, DB.Create(owner).Error)
	require.NoError(t, DB.Create(other).Error)
	require.NoError(t, DB.Create(deleted).Error)

	enterprise := &Enterprise{
		UserId:             owner.Id,
		Name:               "Owner Enterprise " + suffix,
		Code:               "OWNER" + suffix,
		Status:             EnterpriseStatusEnabled,
		BillingMode:        EnterpriseBillingModePrepaid,
		Currency:           EnterpriseCurrencyUSD,
		DiscountPermille:   1000,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
	}
	require.NoError(t, DB.Create(enterprise).Error)

	// 用户名 / 显示名 / 邮箱模糊匹配，并带出已绑定企业信息。
	candidates, err := SearchEnterpriseOwnerCandidates("owner-"+suffix, 20)
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, owner.Id, candidates[0].Id)
	assert.Equal(t, owner.Username, candidates[0].Username)
	assert.Equal(t, owner.DisplayName, candidates[0].DisplayName)
	assert.Equal(t, enterprise.Id, candidates[0].EnterpriseId)
	assert.Equal(t, enterprise.Name, candidates[0].EnterpriseName)

	// 未绑定企业的用户必须返回 enterprise_id=0 与空企业名（LEFT JOIN 空值归一化）。
	candidates, err = SearchEnterpriseOwnerCandidates("other-"+suffix, 20)
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, other.Id, candidates[0].Id)
	assert.Zero(t, candidates[0].EnterpriseId)
	assert.Empty(t, candidates[0].EnterpriseName)
	assert.Equal(t, other.Email, candidates[0].Email)

	// 数字关键字按用户 ID 精确命中（同时保留模糊匹配）。
	candidates, err = SearchEnterpriseOwnerCandidates(strconv.Itoa(other.Id), 50)
	require.NoError(t, err)
	found := false
	for _, candidate := range candidates {
		if candidate.Id == other.Id {
			found = true
			break
		}
	}
	assert.True(t, found, "numeric keyword must match the user ID")

	// 软删除用户不得出现在候选中。
	require.NoError(t, DB.Delete(deleted).Error)
	candidates, err = SearchEnterpriseOwnerCandidates("gone-"+suffix, 20)
	require.NoError(t, err)
	assert.Empty(t, candidates)
}

func TestSearchEnterpriseOwnerCandidates(t *testing.T) {
	useEnterpriseOwnerCandidateDB(t, newEnterpriseOwnerCandidateSQLite(t), common.DatabaseTypeSQLite)
	runEnterpriseOwnerCandidateAssertions(t)
}

func TestSearchEnterpriseOwnerCandidatesLimit(t *testing.T) {
	useEnterpriseOwnerCandidateDB(t, newEnterpriseOwnerCandidateSQLite(t), common.DatabaseTypeSQLite)

	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	first := &User{Username: "first-" + suffix, DisplayName: "First", Status: common.UserStatusEnabled, AffCode: "aff-first-" + suffix}
	second := &User{Username: "second-" + suffix, DisplayName: "Second", Status: common.UserStatusEnabled, AffCode: "aff-second-" + suffix}
	require.NoError(t, DB.Create(first).Error)
	require.NoError(t, DB.Create(second).Error)

	candidates, err := SearchEnterpriseOwnerCandidates("", 1)
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	assert.Equal(t, second.Id, candidates[0].Id, "candidates are ordered by newest user first")

	// 非正 limit 回落默认值 20，超上限夹到 50。
	candidates, err = SearchEnterpriseOwnerCandidates("", 0)
	require.NoError(t, err)
	require.Len(t, candidates, 2)

	candidates, err = SearchEnterpriseOwnerCandidates("", 1000)
	require.NoError(t, err)
	require.Len(t, candidates, 2)
}

func TestSearchEnterpriseOwnerCandidatesMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	// 不在这里改表结构：测试库应由正常启动迁移创建好。
	if !db.Migrator().HasTable(&User{}) || !db.Migrator().HasTable(&Enterprise{}) {
		t.Skip("MySQL test database is not migrated")
	}

	tx := db.Begin()
	require.NoError(t, tx.Error)
	// 事务回滚，避免在共享测试库留下数据。
	t.Cleanup(func() { _ = tx.Rollback().Error })
	useEnterpriseOwnerCandidateDB(t, tx, common.DatabaseTypeMySQL)

	runEnterpriseOwnerCandidateAssertions(t)
}
