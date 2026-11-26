package model

import (
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// businessDataLocked 缓存“已存在业务数据”的探测结果。数据只会增加，一旦
// 为 true 就无需再次探测；测试可通过 ResetBusinessDataCacheForTest 重置。
var businessDataLocked atomic.Bool

// HasBusinessData reports whether the deployment already holds business data
// that is denominated in the current base currency. The base currency decides
// the unit of every wallet balance, quota, order and statement, so switching it
// after such data exists would silently change the value of existing records.
//
// A fresh deployment creates a root account with a bootstrap quota; that quota
// alone must not lock the base currency, otherwise the operator could never
// choose CNY. Any consumption or any non-root balance does lock it.
func HasBusinessData() (bool, error) {
	if businessDataLocked.Load() {
		return true, nil
	}
	// No database means no business records (read-only config views and unit
	// tests without a DB).
	if DB == nil {
		return false, nil
	}
	queries := []struct {
		query *gorm.DB
		table any
	}{
		{DB.Model(&TopUp{}), &TopUp{}},
		{DB.Model(&SubscriptionOrder{}), &SubscriptionOrder{}},
		{DB.Model(&SubscriptionPlan{}).Where("price_amount > 0 OR total_amount > 0"), &SubscriptionPlan{}},
		{DB.Model(&User{}).Where("used_quota <> 0 OR (role <> ? AND quota <> 0)", common.RoleRootUser), &User{}},
		{DB.Model(&Token{}).Where("remain_quota <> 0 OR used_quota <> 0"), &Token{}},
		{DB.Model(&Redemption{}), &Redemption{}},
		{DB.Model(&Checkin{}), &Checkin{}},
		{DB.Model(&Enterprise{}), &Enterprise{}},
		{DB.Model(&BillingStatement{}), &BillingStatement{}},
		{DB.Model(&OfflinePayment{}), &OfflinePayment{}},
		{DB.Model(&Task{}).Where("quota <> 0"), &Task{}},
		{DB.Model(&Log{}).Where("type IN ?", []int{LogTypeTopup, LogTypeConsume}), &Log{}},
	}
	for _, probe := range queries {
		exists, err := tableHasRows(probe.query, probe.table)
		if err != nil {
			return false, err
		}
		if exists {
			businessDataLocked.Store(true)
			return true, nil
		}
	}
	return false, nil
}

// tableHasRows answers "does this query match at least one row" without counting
// the table, using a dialect-neutral SELECT 1 ... LIMIT 1. Missing tables are
// treated as empty so an older database can still choose its base currency.
func tableHasRows(query *gorm.DB, table any) (bool, error) {
	if query == nil || !query.Migrator().HasTable(table) {
		return false, nil
	}
	var probe int
	if err := query.Select("1").Limit(1).Scan(&probe).Error; err != nil {
		return false, err
	}
	return probe == 1, nil
}

// ResetBusinessDataCacheForTest clears the cached lock result. It exists only
// for tests that create and remove business data within one process.
func ResetBusinessDataCacheForTest() {
	businessDataLocked.Store(false)
}
