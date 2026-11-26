package model

import (
	"errors"
	"hash/crc32"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ---------------------------------------------------------------------------
// 授信运行态：分桶余额、在途预扣、日汇总、调整台账
// ---------------------------------------------------------------------------

// EnterpriseCreditBucket 是授信余额的分片。单桶可为负，只有 SUM 有业务含义。
// Status 冗余自 enterprises.status，让准入成为「单桶条件更新」，挂起立即生效。
type EnterpriseCreditBucket struct {
	EnterpriseId int   `json:"enterprise_id" gorm:"primaryKey;autoIncrement:false"`
	BucketNo     int   `json:"bucket_no" gorm:"primaryKey;autoIncrement:false"`
	Status       int   `json:"status" gorm:"type:int;default:1"`
	CreditUsed   int64 `json:"credit_used" gorm:"type:bigint;default:0"`
}

// EnterpriseCreditHold 记录一次请求的累计预扣额（覆盖写，不累加）。
// 行数等于在途请求数，不按时间分区：主键是 request_id，分区会破坏全局唯一。
type EnterpriseCreditHold struct {
	RequestId    string `json:"request_id" gorm:"type:varchar(64);primaryKey"`
	EnterpriseId int    `json:"enterprise_id" gorm:"index"`
	BucketNo     int    `json:"bucket_no" gorm:"type:int"`
	Amount       int64  `json:"amount" gorm:"type:bigint;default:0"`
	CreatedAt    int64  `json:"created_at" gorm:"autoCreateTime;index"`
}

// EnterpriseCreditDaily 是出账权威口径，按企业时区的 YYYYMMDD 聚合到模型。
// Quota 为折后额度，BaseQuota 为折前额度，AdjustQuota 独立归因（旁路与人工调整）。
type EnterpriseCreditDaily struct {
	EnterpriseId int    `json:"enterprise_id" gorm:"primaryKey;autoIncrement:false"`
	Day          int    `json:"day" gorm:"type:int;primaryKey;autoIncrement:false"`
	ModelName    string `json:"model_name" gorm:"type:varchar(128);primaryKey"`
	Quota        int64  `json:"quota" gorm:"type:bigint;default:0"`
	BaseQuota    int64  `json:"base_quota" gorm:"type:bigint;default:0"`
	AdjustQuota  int64  `json:"adjust_quota" gorm:"type:bigint;default:0"`
	RequestCount int64  `json:"request_count" gorm:"type:bigint;default:0"`
}

// EnterpriseCreditAdjustment 承载旁路结算与人工调整。BusinessKey 唯一，
// 冲突即视为已处理，使重试/重放天然幂等。
type EnterpriseCreditAdjustment struct {
	Id           int    `json:"id" gorm:"primaryKey"`
	BusinessKey  string `json:"business_key" gorm:"type:varchar(96);uniqueIndex"`
	EnterpriseId int    `json:"enterprise_id" gorm:"index"`
	BucketNo     int    `json:"bucket_no" gorm:"type:int"`
	Day          int    `json:"day" gorm:"type:int;index"`
	ModelName    string `json:"model_name" gorm:"type:varchar(128);default:''"`
	Amount       int64  `json:"amount" gorm:"type:bigint;default:0"`
	Reason       string `json:"reason" gorm:"type:varchar(32)"`
	Remark       string `json:"remark" gorm:"type:varchar(255);default:''"`
	CreatedAt    int64  `json:"created_at" gorm:"autoCreateTime"`
}

const (
	EnterpriseAdjustReasonTaskDelta   = "task_delta"
	EnterpriseAdjustReasonTaskRefund  = "task_refund"
	EnterpriseAdjustReasonRelay       = "relay"
	EnterpriseAdjustReasonViolation   = "violation"
	EnterpriseAdjustReasonRealtime    = "realtime"
	EnterpriseAdjustReasonManual      = "manual"
	EnterpriseAdjustReasonCrashRepair = "crash_repair"
)

// BucketNoForRequest 把请求分散到不同桶，写入随机、读取永远 SUM。
func BucketNoForRequest(requestId string) int {
	if requestId == "" {
		return 0
	}
	return int(crc32.ChecksumIEEE([]byte(requestId)) % EnterpriseCreditBucketCount)
}

// ---------------------------------------------------------------------------
// 预扣 / 结算 / 退款
// ---------------------------------------------------------------------------

// ReserveEnterpriseCredit 在单事务内完成「单桶条件更新 + hold 覆盖写」。
// holdAmount 是会话的累计预扣值，delta 是本次增量。
func ReserveEnterpriseCredit(enterpriseId int, bucketNo int, requestId string, delta int64, holdAmount int64) error {
	if enterpriseId <= 0 || requestId == "" {
		return errors.New("invalid enterprise credit reservation")
	}
	if delta <= 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&EnterpriseCreditBucket{}).
			Where("enterprise_id = ? AND bucket_no = ? AND status = ?", enterpriseId, bucketNo, EnterpriseStatusEnabled).
			Update("credit_used", gorm.Expr("credit_used + ?", delta))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&EnterpriseCreditBucket{}).
				Where("enterprise_id = ? AND bucket_no = ?", enterpriseId, bucketNo).
				Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return ErrEnterpriseBucketMissing
			}
			return ErrEnterpriseSuspended
		}
		hold := EnterpriseCreditHold{
			RequestId:    requestId,
			EnterpriseId: enterpriseId,
			BucketNo:     bucketNo,
			Amount:       holdAmount,
			CreatedAt:    common.GetTimestamp(),
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "request_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"enterprise_id", "bucket_no", "amount"}),
		}).Create(&hold).Error
	})
}

// SettleEnterpriseCredit 删除 hold 并按差额调整桶。先删 hold 保证幂等：
// 删除不到行即表示已经结算/退款过，直接返回，不重复扣减。
func SettleEnterpriseCredit(enterpriseId int, bucketNo int, requestId string, delta int64) error {
	if requestId == "" {
		return errors.New("request id is empty")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("request_id = ?", requestId).Delete(&EnterpriseCreditHold{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if delta > 0 {
				common.SysLog(common.LogText("enterprise credit settlement found no hold (enterpriseId=%d, requestId=%s, delta=%d)", enterpriseId, requestId, delta))
			}
			return nil
		}
		if delta == 0 {
			return nil
		}
		return tx.Model(&EnterpriseCreditBucket{}).
			Where("enterprise_id = ? AND bucket_no = ?", enterpriseId, bucketNo).
			Update("credit_used", gorm.Expr("credit_used + ?", delta)).Error
	})
}

// RefundEnterpriseCredit 回补整笔预扣。行锁 + 删除抢占，RowsAffected=0 即已收敛。
func RefundEnterpriseCredit(requestId string) error {
	if requestId == "" {
		return errors.New("request id is empty")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var hold EnterpriseCreditHold
		err := lockForUpdate(tx).Where("request_id = ?", requestId).First(&hold).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result := tx.Where("request_id = ?", requestId).Delete(&EnterpriseCreditHold{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if hold.Amount == 0 {
			return nil
		}
		return tx.Model(&EnterpriseCreditBucket{}).
			Where("enterprise_id = ? AND bucket_no = ?", hold.EnterpriseId, hold.BucketNo).
			Update("credit_used", gorm.Expr("credit_used - ?", hold.Amount)).Error
	})
}

// RollbackEnterpriseCreditReserve 部分回滚一次补扣：桶减回 delta，hold 金额同步减少。
func RollbackEnterpriseCreditReserve(enterpriseId int, bucketNo int, requestId string, delta int64) error {
	if delta <= 0 || requestId == "" {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var hold EnterpriseCreditHold
		err := lockForUpdate(tx).Where("request_id = ?", requestId).First(&hold).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		nextAmount := hold.Amount - delta
		if nextAmount < 0 {
			nextAmount = 0
		}
		if err := tx.Model(&EnterpriseCreditBucket{}).
			Where("enterprise_id = ? AND bucket_no = ?", enterpriseId, bucketNo).
			Update("credit_used", gorm.Expr("credit_used - ?", delta)).Error; err != nil {
			return err
		}
		if nextAmount == 0 {
			return tx.Where("request_id = ?", requestId).Delete(&EnterpriseCreditHold{}).Error
		}
		return tx.Model(&EnterpriseCreditHold{}).Where("request_id = ?", requestId).
			Update("amount", nextAmount).Error
	})
}

// SettleEnterpriseCreditFromLog 用于残留 hold 巡检：日志显示请求已经结算，
// 但 hold 还在（结算事务或投递中断）。把桶修正到日志额度，并把漏记的额度补进日汇总。
func SettleEnterpriseCreditFromLog(hold *EnterpriseCreditHold, actualQuota int64, day int, modelName string) error {
	if hold == nil || hold.RequestId == "" {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("request_id = ?", hold.RequestId).Delete(&EnterpriseCreditHold{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		bucketDelta := actualQuota - hold.Amount
		if bucketDelta != 0 {
			if err := tx.Model(&EnterpriseCreditBucket{}).
				Where("enterprise_id = ? AND bucket_no = ?", hold.EnterpriseId, hold.BucketNo).
				Update("credit_used", gorm.Expr("credit_used + ?", bucketDelta)).Error; err != nil {
				return err
			}
		}
		if actualQuota > 0 && day > 0 {
			daily := EnterpriseCreditDaily{
				EnterpriseId: hold.EnterpriseId,
				Day:          day,
				ModelName:    modelName,
				Quota:        actualQuota,
				BaseQuota:    actualQuota,
				RequestCount: 1,
			}
			return tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "enterprise_id"}, {Name: "day"}, {Name: "model_name"}},
				DoUpdates: clause.Assignments(map[string]any{
					"quota":         gorm.Expr("quota + ?", actualQuota),
					"base_quota":    gorm.Expr("base_quota + ?", actualQuota),
					"request_count": gorm.Expr("request_count + 1"),
				}),
			}).Create(&daily).Error
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// 旁路调整
// ---------------------------------------------------------------------------

// AdjustEnterpriseCredit 写入幂等调整项，并在同一事务内改桶与 daily.adjust_quota。
// syncBucket=false 用于 crash_repair：桶已经扣过，只补 daily。
func AdjustEnterpriseCredit(adjustment *EnterpriseCreditAdjustment, syncBucket bool) (bool, error) {
	if adjustment == nil || adjustment.BusinessKey == "" {
		return false, errors.New("invalid enterprise credit adjustment")
	}
	applied := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		adjustment.CreatedAt = common.GetTimestamp()
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(adjustment)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		applied = true
		if syncBucket && adjustment.Amount != 0 {
			if err := tx.Model(&EnterpriseCreditBucket{}).
				Where("enterprise_id = ? AND bucket_no = ?", adjustment.EnterpriseId, adjustment.BucketNo).
				Update("credit_used", gorm.Expr("credit_used + ?", adjustment.Amount)).Error; err != nil {
				return err
			}
		}
		if adjustment.Day <= 0 || adjustment.Amount == 0 {
			return nil
		}
		return addEnterpriseDailyAdjustment(tx, adjustment)
	})
	return applied, err
}

func addEnterpriseDailyAdjustment(tx *gorm.DB, adjustment *EnterpriseCreditAdjustment) error {
	daily := EnterpriseCreditDaily{
		EnterpriseId: adjustment.EnterpriseId,
		Day:          adjustment.Day,
		ModelName:    adjustment.ModelName,
		AdjustQuota:  adjustment.Amount,
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "enterprise_id"}, {Name: "day"}, {Name: "model_name"}},
		DoUpdates: clause.Assignments(map[string]any{
			"adjust_quota": gorm.Expr("adjust_quota + ?", adjustment.Amount),
		}),
	}).Create(&daily).Error
}

// ---------------------------------------------------------------------------
// 日汇总
// ---------------------------------------------------------------------------

type EnterpriseCreditDailyDelta struct {
	EnterpriseId int
	Day          int
	ModelName    string
	Quota        int64
	BaseQuota    int64
	RequestCount int64
}

func ApplyEnterpriseDailyDelta(delta EnterpriseCreditDailyDelta) error {
	if delta.EnterpriseId <= 0 || delta.Day <= 0 {
		return errors.New("invalid enterprise daily delta")
	}
	daily := EnterpriseCreditDaily{
		EnterpriseId: delta.EnterpriseId,
		Day:          delta.Day,
		ModelName:    delta.ModelName,
		Quota:        delta.Quota,
		BaseQuota:    delta.BaseQuota,
		RequestCount: delta.RequestCount,
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "enterprise_id"}, {Name: "day"}, {Name: "model_name"}},
		DoUpdates: clause.Assignments(map[string]any{
			"quota":         gorm.Expr("quota + ?", delta.Quota),
			"base_quota":    gorm.Expr("base_quota + ?", delta.BaseQuota),
			"request_count": gorm.Expr("request_count + ?", delta.RequestCount),
		}),
	}).Create(&daily).Error
}

// ---------------------------------------------------------------------------
// 汇总查询
// ---------------------------------------------------------------------------

func SumEnterpriseCreditUsed(enterpriseId int) (int64, error) {
	var used int64
	err := DB.Model(&EnterpriseCreditBucket{}).
		Where("enterprise_id = ?", enterpriseId).
		Select("COALESCE(SUM(credit_used), 0)").
		Scan(&used).Error
	return used, err
}

func SumEnterpriseCreditUsedBatch() (map[int]int64, error) {
	type row struct {
		EnterpriseId int
		Used         int64
	}
	var rows []row
	err := DB.Model(&EnterpriseCreditBucket{}).
		Select("enterprise_id, COALESCE(SUM(credit_used), 0) AS used").
		Group("enterprise_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[int]int64, len(rows))
	for _, item := range rows {
		result[item.EnterpriseId] = item.Used
	}
	return result, nil
}

func SumEnterpriseHolds(enterpriseId int) (int64, error) {
	var amount int64
	err := DB.Model(&EnterpriseCreditHold{}).
		Where("enterprise_id = ?", enterpriseId).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&amount).Error
	return amount, err
}

// SumEnterpriseDaily 返回 [startDay, endDay) 的折后、折前、调整与请求数合计。
func SumEnterpriseDaily(enterpriseId int, startDay int, endDay int) (quota int64, baseQuota int64, adjustQuota int64, requestCount int64, err error) {
	var row struct {
		Quota        int64
		BaseQuota    int64
		AdjustQuota  int64
		RequestCount int64
	}
	err = DB.Model(&EnterpriseCreditDaily{}).
		Where("enterprise_id = ? AND day >= ? AND day < ?", enterpriseId, startDay, endDay).
		Select("COALESCE(SUM(quota), 0) AS quota, COALESCE(SUM(base_quota), 0) AS base_quota, COALESCE(SUM(adjust_quota), 0) AS adjust_quota, COALESCE(SUM(request_count), 0) AS request_count").
		Scan(&row).Error
	return row.Quota, row.BaseQuota, row.AdjustQuota, row.RequestCount, err
}

type EnterpriseUsageRow struct {
	ModelName    string `json:"model_name"`
	Quota        int64  `json:"quota"`
	BaseQuota    int64  `json:"base_quota"`
	AdjustQuota  int64  `json:"adjust_quota"`
	RequestCount int64  `json:"request_count"`
}

func ListEnterpriseUsageByModel(enterpriseId int, startDay int, endDay int) ([]EnterpriseUsageRow, error) {
	var rows []EnterpriseUsageRow
	err := DB.Model(&EnterpriseCreditDaily{}).
		Where("enterprise_id = ? AND day >= ? AND day < ?", enterpriseId, startDay, endDay).
		Select("model_name, COALESCE(SUM(quota), 0) AS quota, COALESCE(SUM(base_quota), 0) AS base_quota, COALESCE(SUM(adjust_quota), 0) AS adjust_quota, COALESCE(SUM(request_count), 0) AS request_count").
		Group("model_name").
		Order("quota DESC").
		Scan(&rows).Error
	return rows, err
}

type EnterpriseUsageDayRow struct {
	Day          int   `json:"day"`
	Quota        int64 `json:"quota"`
	BaseQuota    int64 `json:"base_quota"`
	AdjustQuota  int64 `json:"adjust_quota"`
	RequestCount int64 `json:"request_count"`
}

func ListEnterpriseUsageByDay(enterpriseId int, startDay int, endDay int) ([]EnterpriseUsageDayRow, error) {
	var rows []EnterpriseUsageDayRow
	err := DB.Model(&EnterpriseCreditDaily{}).
		Where("enterprise_id = ? AND day >= ? AND day < ?", enterpriseId, startDay, endDay).
		Select("day, COALESCE(SUM(quota), 0) AS quota, COALESCE(SUM(base_quota), 0) AS base_quota, COALESCE(SUM(adjust_quota), 0) AS adjust_quota, COALESCE(SUM(request_count), 0) AS request_count").
		Group("day").
		Order("day ASC").
		Scan(&rows).Error
	return rows, err
}

// ListEnterpriseDailyRows 返回按天按模型的明细，用于账单出账与日级核对。
func ListEnterpriseDailyRows(enterpriseId int, startDay int, endDay int) ([]EnterpriseCreditDaily, error) {
	var rows []EnterpriseCreditDaily
	err := DB.Where("enterprise_id = ? AND day >= ? AND day < ?", enterpriseId, startDay, endDay).
		Order("day ASC, model_name ASC").
		Find(&rows).Error
	return rows, err
}

// ---------------------------------------------------------------------------
// 巡检
// ---------------------------------------------------------------------------

func ListStaleEnterpriseHolds(before int64, limit int) ([]EnterpriseCreditHold, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	var holds []EnterpriseCreditHold
	err := DB.Where("created_at < ?", before).Order("created_at ASC").Limit(limit).Find(&holds).Error
	return holds, err
}

func DeleteEnterpriseHold(requestId string) (int64, error) {
	result := DB.Where("request_id = ?", requestId).Delete(&EnterpriseCreditHold{})
	return result.RowsAffected, result.Error
}

// HasEnterpriseConsumeLog 判断某个请求是否已经写入消费日志（跨进程崩溃后的判定依据）。
func HasEnterpriseConsumeLog(requestId string) (bool, error) {
	if requestId == "" {
		return false, nil
	}
	var count int64
	err := LOG_DB.Model(&Log{}).
		Where("request_id = ? AND type = ?", requestId, LogTypeConsume).
		Limit(1).
		Count(&count).Error
	return count > 0, err
}

// GetEnterpriseConsumeQuotaByRequest 取某个请求已经结算的额度，用于崩溃巡检修正桶。
func GetEnterpriseConsumeQuotaByRequest(requestId string) (int64, error) {
	var row struct {
		Quota int64
	}
	err := LOG_DB.Model(&Log{}).
		Where("request_id = ? AND type = ?", requestId, LogTypeConsume).
		Select("COALESCE(SUM(quota), 0) AS quota").
		Scan(&row).Error
	return row.Quota, err
}
