package service

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// TestEnterpriseCreditMySQLMatrix 在真实 MySQL 上验证迁移幂等与分桶账务。
// 使用带前缀的独立表，结束后删除，避免污染既有库。
func TestEnterpriseCreditMySQLMatrix(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	const prefix = "ent_test_"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: prefix},
	})
	require.NoError(t, err)

	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	model.DB = db
	model.LOG_DB = db
	common.SetDatabaseTypes(common.DatabaseTypeMySQL, common.DatabaseTypeSQLite)
	model.InvalidateEnterpriseRuntimeCache()
	ResetEnterpriseDailyForTest()

	dropTables := func() {
		_ = db.Migrator().DropTable(
			&model.BillingStatementItem{},
			&model.BillingStatement{},
			&model.OfflinePayment{},
			&model.EnterpriseCreditAdjustment{},
			&model.EnterpriseCreditDaily{},
			&model.EnterpriseCreditHold{},
			&model.EnterpriseCreditBucket{},
			&model.Enterprise{},
		)
	}
	dropTables()
	t.Cleanup(func() {
		dropTables()
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
		model.InvalidateEnterpriseRuntimeCache()
		ResetEnterpriseDailyForTest()
	})

	migrate := func() error {
		return db.AutoMigrate(
			&model.Enterprise{},
			&model.EnterpriseCreditBucket{},
			&model.EnterpriseCreditHold{},
			&model.EnterpriseCreditDaily{},
			&model.EnterpriseCreditAdjustment{},
			&model.BillingStatement{},
			&model.BillingStatementItem{},
			&model.OfflinePayment{},
		)
	}
	require.NoError(t, migrate())
	require.NoError(t, migrate(), "migration must be idempotent")

	enterprise := createTestEnterprise(t, 9101, model.EnterpriseBillingModePostpaid, 1000)
	// 启动时的桶补建同样必须幂等。
	require.NoError(t, model.EnsureEnterpriseBuckets())
	require.NoError(t, model.EnsureEnterpriseBuckets())
	var bucketCount int64
	require.NoError(t, db.Model(&model.EnterpriseCreditBucket{}).
		Where("enterprise_id = ?", enterprise.Id).Count(&bucketCount).Error)
	assert.EqualValues(t, model.EnterpriseCreditBucketCount, bucketCount)

	runtime := requireEnterpriseRuntime(t, 9101)
	relayInfo := &relaycommon.RelayInfo{UserId: 9101, RequestId: "req-mysql"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(1000))
	require.NoError(t, funding.Settle(0))

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 1000, used)
	holds, err := model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, holds)

	FlushEnterpriseDaily()
	_, _, diff, err := CheckEnterpriseCreditIdentity(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, diff)
}

// TestEnterpriseCreditConcurrentMySQL 验证分桶在真实 MySQL 上的并发正确性：
// 1000 个并发预扣既不能丢，也不能重复。
func TestEnterpriseCreditConcurrentMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	const prefix = "ent_conc_"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: prefix},
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(64)
	sqlDB.SetMaxIdleConns(16)

	previousDB := model.DB
	previousLogDB := model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	model.DB = db
	model.LOG_DB = db
	common.SetDatabaseTypes(common.DatabaseTypeMySQL, common.DatabaseTypeSQLite)
	model.InvalidateEnterpriseRuntimeCache()
	ResetEnterpriseDailyForTest()

	dropTables := func() {
		_ = db.Migrator().DropTable(
			&model.EnterpriseCreditHold{},
			&model.EnterpriseCreditBucket{},
			&model.Enterprise{},
		)
	}
	dropTables()
	t.Cleanup(func() {
		dropTables()
		model.DB = previousDB
		model.LOG_DB = previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
		model.InvalidateEnterpriseRuntimeCache()
	})

	require.NoError(t, db.AutoMigrate(&model.Enterprise{}, &model.EnterpriseCreditBucket{}, &model.EnterpriseCreditHold{}))
	enterprise := createTestEnterprise(t, 9110, model.EnterpriseBillingModePostpaid, 1000)

	const workers = 1000
	const amount = 10
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			requestId := fmt.Sprintf("req-conc-%d", index)
			bucketNo := model.BucketNoForRequest(requestId)
			if err := model.ReserveEnterpriseCredit(enterprise.Id, bucketNo, requestId, amount, amount); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, workers*amount, used)

	holds, err := model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, workers*amount, holds)

	// 并发结算后桶不变、hold 归零。
	settleErrCh := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			requestId := fmt.Sprintf("req-conc-%d", index)
			bucketNo := model.BucketNoForRequest(requestId)
			if err := model.SettleEnterpriseCredit(enterprise.Id, bucketNo, requestId, 0); err != nil {
				settleErrCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(settleErrCh)
	for err := range settleErrCh {
		require.NoError(t, err)
	}
	used, err = model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, workers*amount, used)
	holds, err = model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, holds)
}
