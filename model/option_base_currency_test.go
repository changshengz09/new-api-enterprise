package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func withLegacyPriceMigrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := DB
	previousOptions := common.OptionMap
	previousPrice := operation_setting.Price
	previousRate := operation_setting.USDExchangeRate
	previousBase := operation_setting.GetGeneralSetting().BaseCurrency

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Option{}, &SystemTask{}))
	DB = db
	common.OptionMap = map[string]string{}
	operation_setting.Price = 7.3
	operation_setting.USDExchangeRate = 7.3
	operation_setting.GetGeneralSetting().BaseCurrency = operation_setting.BaseCurrencyUSD

	t.Cleanup(func() {
		DB = previousDB
		common.OptionMap = previousOptions
		operation_setting.Price = previousPrice
		operation_setting.USDExchangeRate = previousRate
		operation_setting.GetGeneralSetting().BaseCurrency = previousBase
	})
	return db
}

func readOption(t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	var option Option
	require.NoError(t, db.Where(&Option{Key: key}).First(&option).Error)
	return option.Value
}

func TestLegacyPriceMigrationDividesOnce(t *testing.T) {
	db := withLegacyPriceMigrationDB(t)
	require.NoError(t, db.Create(&Option{Key: "Price", Value: "7.3"}).Error)

	require.NoError(t, migrateLegacyPriceToBaseCurrency())
	assert.Equal(t, "1", readOption(t, db, "Price"))
	assert.Equal(t, "true", readOption(t, db, legacyPriceMigrationKey))
	assert.InDelta(t, 1, operation_setting.Price, 1e-9)

	// A second startup must not divide the already-migrated value again.
	require.NoError(t, migrateLegacyPriceToBaseCurrency())
	assert.Equal(t, "1", readOption(t, db, "Price"))
}

func TestLegacyPriceMigrationSkipsDeploymentsWithBaseCurrency(t *testing.T) {
	db := withLegacyPriceMigrationDB(t)
	require.NoError(t, db.Create(&Option{Key: "Price", Value: "7.3"}).Error)
	require.NoError(t, db.Create(&Option{
		Key: "general_setting.base_currency", Value: operation_setting.BaseCurrencyCNY,
	}).Error)

	require.NoError(t, migrateLegacyPriceToBaseCurrency())
	assert.Equal(t, "7.3", readOption(t, db, "Price"))
	assert.Equal(t, "true", readOption(t, db, legacyPriceMigrationKey))
}

func TestLegacyPriceMigrationLeavesFreshDefaults(t *testing.T) {
	db := withLegacyPriceMigrationDB(t)

	require.NoError(t, migrateLegacyPriceToBaseCurrency())
	assert.Equal(t, "true", readOption(t, db, legacyPriceMigrationKey))
	assert.InDelta(t, 7.3, operation_setting.Price, 1e-9)
}
