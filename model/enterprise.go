package model

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ---------------------------------------------------------------------------
// 企业主体（后付费授信月结）
// ---------------------------------------------------------------------------

const (
	EnterpriseStatusEnabled       = 1 // 正常
	EnterpriseStatusSuspended     = 2 // 挂起，拒绝新请求
	EnterpriseStatusClosed        = 3 // 关闭
	EnterpriseStatusBillingFrozen = 4 // 出账冻结，仅内部出账流程使用

	EnterpriseBillingModePrepaid  = "prepaid"
	EnterpriseBillingModePostpaid = "postpaid"

	EnterpriseCurrencyUSD = "USD"
	EnterpriseCurrencyCNY = "CNY"

	// EnterpriseCreditBucketCount 是授信余额的分桶数。bucket_no = crc32(request_id) % N。
	// 修改该值需要停写迁移（见 docs/enterprise-postpaid-billing.md）。
	EnterpriseCreditBucketCount = 32

	// DefaultEnterprisePaymentTermsMonths 是未指定账期时的默认付款期限（1 个自然月，即月结）。
	DefaultEnterprisePaymentTermsMonths = 1
)

var (
	ErrEnterpriseNotFound      = errors.New("enterprise not found")
	ErrEnterpriseSuspended     = errors.New("enterprise is suspended or closed")
	ErrEnterpriseBucketMissing = errors.New("enterprise credit bucket is missing")
	ErrEnterpriseUserBound     = errors.New("user is already bound to another enterprise")
)

// Enterprise 是企业授信主体，一个企业绑定一个主账号（不建成员体系）。
// 运行态权威值是 enterprise_credit_buckets 的 SUM，本表的 CreditUsedSnapshot
// 只是列表展示用的近似值，由聚合 writer 每 5 秒刷新。
type Enterprise struct {
	Id                 int    `json:"id" gorm:"primaryKey"`
	UserId             int    `json:"user_id" gorm:"uniqueIndex"`
	Name               string `json:"name" gorm:"type:varchar(128);index"`
	Code               string `json:"code" gorm:"type:varchar(64);uniqueIndex"`
	Status             int    `json:"status" gorm:"type:int;default:1;index"`
	BillingMode        string `json:"billing_mode" gorm:"type:varchar(16);default:'prepaid';index"`
	CreditLimit        int64  `json:"credit_limit" gorm:"type:bigint;default:0"`
	CreditUsedSnapshot int64  `json:"credit_used_snapshot" gorm:"type:bigint;default:0"`
	BilledUnpaid       int64  `json:"billed_unpaid" gorm:"type:bigint;default:0"`
	PrepaidCredit      int64  `json:"prepaid_credit" gorm:"type:bigint;default:0"`
	DiscountPermille   int    `json:"discount_permille" gorm:"type:int;default:1000"`
	SettlementDay      int    `json:"settlement_day" gorm:"type:int;default:1"`
	PaymentTermsMonths int    `json:"payment_terms_months" gorm:"type:int;default:1"`
	Currency           string `json:"currency" gorm:"type:varchar(8);default:'USD'"`
	TimeZone           string `json:"time_zone" gorm:"type:varchar(64);default:''"`
	InvoiceTitle       string `json:"invoice_title" gorm:"type:varchar(255);default:''"`
	TaxNo              string `json:"tax_no" gorm:"type:varchar(64);default:''"`
	MaxRequestQuota    int64  `json:"max_request_quota" gorm:"type:bigint;default:0"`
	HardStopQuota      int64  `json:"hard_stop_quota" gorm:"type:bigint;default:0"`
	AlertLevel         int    `json:"alert_level" gorm:"type:int;default:0"`
	CreatedAt          int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt          int64  `json:"updated_at" gorm:"bigint"`
}

func (e *Enterprise) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	e.CreatedAt = now
	e.UpdatedAt = now
	return nil
}

func (e *Enterprise) BeforeUpdate(tx *gorm.DB) error {
	e.UpdatedAt = common.GetTimestamp()
	return nil
}

func (e *Enterprise) IsPostpaid() bool {
	return e != nil && e.BillingMode == EnterpriseBillingModePostpaid
}

// NormalizeEnterpriseDiscountPermille 把折扣限制在 (0, 1000]，1000 表示不打折。
func NormalizeEnterpriseDiscountPermille(value int) int {
	if value <= 0 || value > 1000 {
		return 1000
	}
	return value
}

// ValidateEnterpriseSettlementDay 账期起始日限制在 1-28，避开月末。
func ValidateEnterpriseSettlementDay(day int) error {
	if day < 1 || day > 28 {
		return errors.New("settlement day must be between 1 and 28")
	}
	return nil
}

// EnterprisePaymentTermsMonthOptions 是账期可选的付款期限（自然月），
// 只接受月结/双月结/季结/半年结四档，避免出现无法对账的非整月账期。
var EnterprisePaymentTermsMonthOptions = []int{DefaultEnterprisePaymentTermsMonths, 2, 3, 6}

// ValidateEnterprisePaymentTermsMonths 校验账期月数是否在预设档位内。
// 未传值（0）由调用方归一为默认档位，不在此处兜底。
func ValidateEnterprisePaymentTermsMonths(months int) error {
	if !slices.Contains(EnterprisePaymentTermsMonthOptions, months) {
		return errors.New("payment terms months must be one of 1, 2, 3, 6")
	}
	return nil
}

func ValidateEnterpriseTimeZone(name string) error {
	if name == "" {
		return nil
	}
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("invalid time zone %q", name)
	}
	return nil
}

func ValidateEnterpriseCurrency(currency string) error {
	baseCurrency := operation_setting.GetBaseCurrency()
	if currency != baseCurrency {
		return fmt.Errorf("enterprise currency must be %s", baseCurrency)
	}
	return nil
}

// NormalizeEnterpriseCode 生成统一的账单号前缀形式。
func NormalizeEnterpriseCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ---------------------------------------------------------------------------
// 查询
// ---------------------------------------------------------------------------

func GetEnterpriseByUserId(userId int) (*Enterprise, error) {
	if userId <= 0 {
		return nil, ErrEnterpriseNotFound
	}
	var enterprise Enterprise
	err := DB.Where("user_id = ?", userId).First(&enterprise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEnterpriseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &enterprise, nil
}

func GetEnterpriseById(id int) (*Enterprise, error) {
	if id <= 0 {
		return nil, ErrEnterpriseNotFound
	}
	var enterprise Enterprise
	err := DB.Where("id = ?", id).First(&enterprise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEnterpriseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &enterprise, nil
}

func GetEnterpriseByCode(code string) (*Enterprise, error) {
	var enterprise Enterprise
	err := DB.Where("code = ?", code).First(&enterprise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEnterpriseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &enterprise, nil
}

// EnterpriseOwnerCandidate 是创建企业时的候选主账号用户。
// EnterpriseId > 0 表示该用户已绑定另一个企业，前端应禁止选中。
type EnterpriseOwnerCandidate struct {
	Id             int    `json:"id"`
	Username       string `json:"username"`
	DisplayName    string `json:"display_name"`
	Email          string `json:"email"`
	Status         int    `json:"status"`
	EnterpriseId   int    `json:"enterprise_id"`
	EnterpriseName string `json:"enterprise_name"`
}

// SearchEnterpriseOwnerCandidates 按关键字检索可作为企业主账号的用户。
// keyword 同时匹配用户名、显示名、邮箱与数字 ID，与用户管理页的搜索口径一致。
func SearchEnterpriseOwnerCandidates(keyword string, limit int) ([]EnterpriseOwnerCandidate, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	query := DB.Model(&User{}).
		Select(
			"users.id, users.username, users.display_name, users.email, users.status, " +
				"COALESCE(enterprises.id, 0) AS enterprise_id, COALESCE(enterprises.name, '') AS enterprise_name",
		).
		Joins("LEFT JOIN enterprises ON enterprises.user_id = users.id")
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		like := "%" + keyword + "%"
		condition := "users.username LIKE ? OR users.display_name LIKE ? OR users.email LIKE ?"
		args := []any{like, like, like}
		if keywordId, err := strconv.Atoi(keyword); err == nil {
			condition = "users.id = ? OR " + condition
			args = append([]any{keywordId}, args...)
		}
		query = query.Where("("+condition+")", args...)
	}
	candidates := make([]EnterpriseOwnerCandidate, 0, limit)
	if err := query.Order("users.id DESC").Limit(limit).Scan(&candidates).Error; err != nil {
		return nil, err
	}
	return candidates, nil
}

// EnterpriseOption 是企业选择器候选项，只含展示与筛选所需字段。
type EnterpriseOption struct {
	Id          int    `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Status      int    `json:"status"`
	BillingMode string `json:"billing_mode"`
}

// SearchEnterpriseOptions 按关键字检索企业选择器候选项。
// keyword 同时匹配名称、编码与数字 ID；limit 默认 20，上限 100。
func SearchEnterpriseOptions(keyword string, limit int) ([]EnterpriseOption, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := DB.Model(&Enterprise{}).Select("id, name, code, status, billing_mode")
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		like := "%" + keyword + "%"
		condition := "name LIKE ? OR code LIKE ?"
		args := []any{like, like}
		if keywordId, err := strconv.Atoi(keyword); err == nil {
			condition = "id = ? OR " + condition
			args = append([]any{keywordId}, args...)
		}
		query = query.Where("("+condition+")", args...)
	}
	options := make([]EnterpriseOption, 0, limit)
	if err := query.Order("id DESC").Limit(limit).Scan(&options).Error; err != nil {
		return nil, err
	}
	return options, nil
}

type EnterpriseFilter struct {
	Keyword         string
	BillingMode     string
	Status          int
	MinUsagePercent int
	MaxUsagePercent int
	Offset          int
	Limit           int
}

func (f EnterpriseFilter) apply(tx *gorm.DB) *gorm.DB {
	if keyword := strings.TrimSpace(f.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("name LIKE ? OR code LIKE ?", like, like)
	}
	if f.BillingMode != "" {
		tx = tx.Where("billing_mode = ?", f.BillingMode)
	}
	if f.Status > 0 {
		tx = tx.Where("status = ?", f.Status)
	}
	// 使用 occupied / credit_limit 的整数比较，避免 SQLite/MySQL 的除法差异。
	occupied := "credit_used_snapshot + billed_unpaid"
	if f.MinUsagePercent > 0 {
		tx = tx.Where("credit_limit > 0 AND ("+occupied+") * 100 >= credit_limit * ?", f.MinUsagePercent)
	}
	if f.MaxUsagePercent > 0 {
		tx = tx.Where("credit_limit > 0 AND ("+occupied+") * 100 <= credit_limit * ?", f.MaxUsagePercent)
	}
	return tx
}

func ListEnterprises(filter EnterpriseFilter) ([]*Enterprise, int64, error) {
	query := filter.apply(DB.Model(&Enterprise{}))
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	var enterprises []*Enterprise
	err := filter.apply(DB.Model(&Enterprise{})).
		Order("id desc").
		Offset(filter.Offset).
		Limit(limit).
		Find(&enterprises).Error
	return enterprises, total, err
}

// ---------------------------------------------------------------------------
// 写入
// ---------------------------------------------------------------------------

// CreateEnterprise 在同一个事务里创建企业并预置 32 个桶行。
func CreateEnterprise(enterprise *Enterprise) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(enterprise).Error; err != nil {
			return err
		}
		return ensureEnterpriseBucketsTx(tx, enterprise)
	})
}

func UpdateEnterprise(id int, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	fields["updated_at"] = common.GetTimestamp()
	result := DB.Model(&Enterprise{}).Where("id = ?", id).Updates(fields)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrEnterpriseNotFound
	}
	return nil
}

// UpdateEnterpriseStatus 同步企业状态到全部桶行。状态是准入判定的唯一依据，
// 因此企业行与桶行必须在同一事务内更新。
func UpdateEnterpriseStatus(id int, status int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&Enterprise{}).Where("id = ?", id).Updates(map[string]any{
			"status":     status,
			"updated_at": common.GetTimestamp(),
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrEnterpriseNotFound
		}
		return tx.Model(&EnterpriseCreditBucket{}).
			Where("enterprise_id = ?", id).
			Update("status", status).Error
	})
}

// SetEnterpriseBucketStatus 只改桶行状态，用于出账冻结/解冻，
// 不改变企业自身的启停状态。
func SetEnterpriseBucketStatus(id int, status int) error {
	return DB.Model(&EnterpriseCreditBucket{}).
		Where("enterprise_id = ?", id).
		Update("status", status).Error
}

// EnsureEnterpriseBuckets 在启动时为已有企业补齐桶行，幂等。
func EnsureEnterpriseBuckets() error {
	var enterprises []*Enterprise
	if err := DB.Select("id", "status").Find(&enterprises).Error; err != nil {
		return err
	}
	for _, enterprise := range enterprises {
		if err := ensureEnterpriseBucketsTx(DB, enterprise); err != nil {
			return err
		}
	}
	return nil
}

func ensureEnterpriseBucketsTx(tx *gorm.DB, enterprise *Enterprise) error {
	buckets := make([]EnterpriseCreditBucket, 0, EnterpriseCreditBucketCount)
	for i := range EnterpriseCreditBucketCount {
		buckets = append(buckets, EnterpriseCreditBucket{
			EnterpriseId: enterprise.Id,
			BucketNo:     i,
			Status:       enterprise.Status,
			CreditUsed:   0,
		})
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(buckets, EnterpriseCreditBucketCount).Error
}

func SyncEnterpriseCreditSnapshot(id int, used int64) error {
	return DB.Model(&Enterprise{}).Where("id = ?", id).Update("credit_used_snapshot", used).Error
}

// AdvanceEnterpriseAlertLevel 只在档位上升时写入，RowsAffected=1 的节点才发通知。
func AdvanceEnterpriseAlertLevel(id int, level int) (bool, error) {
	result := DB.Model(&Enterprise{}).
		Where("id = ? AND alert_level < ?", id, level).
		Update("alert_level", level)
	return result.RowsAffected == 1, result.Error
}

type EnterpriseDashboardStats struct {
	EnterpriseCount int64 `json:"enterprise_count"`
	TotalCredit     int64 `json:"total_credit"`
	CurrentUsed     int64 `json:"current_used"`
	BilledUnpaid    int64 `json:"billed_unpaid"`
}

func SumEnterpriseDashboardStats() (*EnterpriseDashboardStats, error) {
	var stats EnterpriseDashboardStats
	err := DB.Model(&Enterprise{}).Select(
		"COUNT(*) AS enterprise_count, COALESCE(SUM(credit_limit), 0) AS total_credit, COALESCE(SUM(credit_used_snapshot), 0) AS current_used, COALESCE(SUM(billed_unpaid), 0) AS billed_unpaid",
	).Scan(&stats).Error
	return &stats, err
}
