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

func newEnterpriseOptionSQLite(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "enterprise-option.db")), &gorm.Config{})
	require.NoError(t, err)
	// Windows 上文件锁必须显式关闭，否则 TempDir 清理失败。
	if sqlDB, dbErr := db.DB(); dbErr == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	require.NoError(t, db.AutoMigrate(&Enterprise{}, &BillingStatement{}))
	return db
}

func runEnterpriseOptionAssertions(t *testing.T) {
	t.Helper()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	first := &Enterprise{
		UserId:             1,
		Name:               "Alpha Cloud " + suffix,
		Code:               "ALPHA-" + suffix,
		Status:             EnterpriseStatusEnabled,
		BillingMode:        EnterpriseBillingModePostpaid,
		Currency:           EnterpriseCurrencyUSD,
		DiscountPermille:   1000,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
	}
	second := &Enterprise{
		UserId:             2,
		Name:               "Beta Media " + suffix,
		Code:               "BETA-" + suffix,
		Status:             EnterpriseStatusSuspended,
		BillingMode:        EnterpriseBillingModePrepaid,
		Currency:           EnterpriseCurrencyUSD,
		DiscountPermille:   1000,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
	}
	require.NoError(t, DB.Create(first).Error)
	require.NoError(t, DB.Create(second).Error)

	// 名称模糊匹配。
	options, err := SearchEnterpriseOptions("Alpha Cloud "+suffix, 20)
	require.NoError(t, err)
	require.Len(t, options, 1)
	assert.Equal(t, first.Id, options[0].Id)
	assert.Equal(t, first.Name, options[0].Name)
	assert.Equal(t, first.Code, options[0].Code)
	assert.Equal(t, EnterpriseStatusEnabled, options[0].Status)
	assert.Equal(t, EnterpriseBillingModePostpaid, options[0].BillingMode)

	// 编码模糊匹配。
	options, err = SearchEnterpriseOptions("BETA-"+suffix, 20)
	require.NoError(t, err)
	require.Len(t, options, 1)
	assert.Equal(t, second.Id, options[0].Id)

	// 数字关键字按企业 ID 精确命中（同时保留模糊匹配）。
	options, err = SearchEnterpriseOptions(strconv.Itoa(second.Id), 50)
	require.NoError(t, err)
	found := false
	for _, option := range options {
		if option.Id == second.Id {
			found = true
			break
		}
	}
	assert.True(t, found, "numeric keyword must match the enterprise ID")

	// 同一关键字命中两家企业时按 id 倒序返回，limit 生效。
	options, err = SearchEnterpriseOptions(suffix, 1)
	require.NoError(t, err)
	require.Len(t, options, 1)
	assert.Equal(t, second.Id, options[0].Id, "options are ordered by newest enterprise first")

	// 非正 limit 回落默认值，超上限不报错。
	options, err = SearchEnterpriseOptions(suffix, 0)
	require.NoError(t, err)
	assert.Len(t, options, 2)

	options, err = SearchEnterpriseOptions("", 1000)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(options), 100)
}

func TestSearchEnterpriseOptions(t *testing.T) {
	useEnterpriseOwnerCandidateDB(t, newEnterpriseOptionSQLite(t), common.DatabaseTypeSQLite)
	runEnterpriseOptionAssertions(t)
}

func TestAttachBillingStatementEnterprises(t *testing.T) {
	useEnterpriseOwnerCandidateDB(t, newEnterpriseOptionSQLite(t), common.DatabaseTypeSQLite)

	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	enterprise := &Enterprise{
		UserId:             1,
		Name:               "Attach Target " + suffix,
		Code:               "ATTACH-" + suffix,
		Status:             EnterpriseStatusEnabled,
		BillingMode:        EnterpriseBillingModePostpaid,
		Currency:           EnterpriseCurrencyUSD,
		DiscountPermille:   1000,
		SettlementDay:      1,
		PaymentTermsMonths: 1,
	}
	require.NoError(t, DB.Create(enterprise).Error)

	statements := []*BillingStatement{
		{EnterpriseId: enterprise.Id, StatementNo: "ATTACH-" + suffix, Status: BillingStatementStatusDraft},
		{EnterpriseId: enterprise.Id + 1000, StatementNo: "MISS-" + suffix, Status: BillingStatementStatusDraft},
		nil,
	}
	require.NoError(t, AttachBillingStatementEnterprises(statements))

	assert.Equal(t, enterprise.Name, statements[0].EnterpriseName)
	assert.Equal(t, enterprise.Code, statements[0].EnterpriseCode)
	// 企业已被删除时保留空值，由前端回退显示 ID。
	assert.Empty(t, statements[1].EnterpriseName)
	assert.Empty(t, statements[1].EnterpriseCode)

	// 空输入不触碰数据库且不报错。
	require.NoError(t, AttachBillingStatementEnterprises(nil))
	require.NoError(t, AttachBillingStatementEnterprises([]*BillingStatement{}))
}

func TestSearchEnterpriseOptionsMySQL(t *testing.T) {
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
	if !db.Migrator().HasTable(&Enterprise{}) || !db.Migrator().HasTable(&BillingStatement{}) {
		t.Skip("MySQL test database is not migrated")
	}

	tx := db.Begin()
	require.NoError(t, tx.Error)
	// 事务回滚，避免在共享测试库留下数据。
	t.Cleanup(func() { _ = tx.Rollback().Error })
	useEnterpriseOwnerCandidateDB(t, tx, common.DatabaseTypeMySQL)

	runEnterpriseOptionAssertions(t)
}
