package model

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/QuantumNous/new-api/common"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// 账期账单与线下回款
// ---------------------------------------------------------------------------

const (
	BillingStatementStatusDraft         = "draft"
	BillingStatementStatusIssued        = "issued"
	BillingStatementStatusPartiallyPaid = "partially_paid"
	BillingStatementStatusPaid          = "paid"
	BillingStatementStatusOverdue       = "overdue"
	BillingStatementStatusVoid          = "void"

	OfflinePaymentMethodPrepaid = "prepaid"
)

var (
	ErrBillingStatementNotFound    = errors.New("billing statement not found")
	ErrBillingStatementStatus      = errors.New("billing statement status does not allow this operation")
	ErrBillingStatementHasPayments = errors.New("billing statement has received offline payments")
)

// BillingStatement 是账期账单快照。金额列一律为基准币分（int64），
// exchange_rate 记录出账时的 USD→基准币参考汇率，quota_per_unit 在出账时
// 固化，保证历史账单可复核。
type BillingStatement struct {
	Id                  int     `json:"id" gorm:"primaryKey"`
	EnterpriseId        int     `json:"enterprise_id" gorm:"index;uniqueIndex:uniq_enterprise_period,priority:1"`
	StatementNo         string  `json:"statement_no" gorm:"type:varchar(64);uniqueIndex"`
	PeriodStart         int64   `json:"period_start" gorm:"bigint;uniqueIndex:uniq_enterprise_period,priority:2"`
	PeriodEnd           int64   `json:"period_end" gorm:"bigint;uniqueIndex:uniq_enterprise_period,priority:3"`
	PeriodStartDay      int     `json:"period_start_day" gorm:"type:int"`
	PeriodEndDay        int     `json:"period_end_day" gorm:"type:int"`
	TotalQuota          int64   `json:"total_quota" gorm:"type:bigint;default:0"`
	TotalAmountCents    int64   `json:"total_amount_cents" gorm:"type:bigint;default:0"`
	PaidAmountCents     int64   `json:"paid_amount_cents" gorm:"type:bigint;default:0"`
	PrepaidAppliedQuota int64   `json:"prepaid_applied_quota" gorm:"type:bigint;default:0"`
	PrepaidAppliedCents int64   `json:"prepaid_applied_cents" gorm:"type:bigint;default:0"`
	Currency            string  `json:"currency" gorm:"type:varchar(8);default:'USD'"`
	ExchangeRate        float64 `json:"exchange_rate" gorm:"type:decimal(20,6);default:1"`
	QuotaPerUnit        float64 `json:"quota_per_unit" gorm:"type:decimal(20,6);default:0"`
	Status              string  `json:"status" gorm:"type:varchar(16);index"`
	RequestCount        int64   `json:"request_count" gorm:"type:bigint;default:0"`
	IssuedAt            int64   `json:"issued_at" gorm:"bigint;default:0"`
	DueAt               int64   `json:"due_at" gorm:"bigint;default:0"`
	VoidReason          string  `json:"void_reason" gorm:"type:varchar(255);default:''"`
	CreatedAt           int64   `json:"created_at" gorm:"bigint"`
	UpdatedAt           int64   `json:"updated_at" gorm:"bigint"`

	// 展示用字段，不落库：由 AttachBillingStatementEnterprises 在接口出口回填。
	EnterpriseName string `json:"enterprise_name,omitempty" gorm:"-"`
	EnterpriseCode string `json:"enterprise_code,omitempty" gorm:"-"`

	// 派生金额字段，不落库：billable_quota 是账单金额折算出的应收额度，
	// rounding_quota 是用量额度与应收额度的差额（>0 抹零让利，<0 进位多收）。
	BillableQuota int64 `json:"billable_quota" gorm:"-"`
	RoundingQuota int64 `json:"rounding_quota" gorm:"-"`
}

func (s *BillingStatement) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	s.CreatedAt = now
	s.UpdatedAt = now
	return nil
}

func (s *BillingStatement) BeforeUpdate(tx *gorm.DB) error {
	s.UpdatedAt = common.GetTimestamp()
	return nil
}

// BillingStatementItem 是按模型聚合的账单明细，同时保存折前与折后。
type BillingStatementItem struct {
	Id               int    `json:"id" gorm:"primaryKey"`
	StatementId      int    `json:"statement_id" gorm:"index"`
	ModelName        string `json:"model_name" gorm:"type:varchar(128);index"`
	RequestCount     int64  `json:"request_count" gorm:"type:bigint;default:0"`
	PromptTokens     int64  `json:"prompt_tokens" gorm:"type:bigint;default:0"`
	CompletionTokens int64  `json:"completion_tokens" gorm:"type:bigint;default:0"`
	Quota            int64  `json:"quota" gorm:"type:bigint;default:0"`
	BaseQuota        int64  `json:"base_quota" gorm:"type:bigint;default:0"`
	AdjustQuota      int64  `json:"adjust_quota" gorm:"type:bigint;default:0"`
	AmountCents      int64  `json:"amount_cents" gorm:"type:bigint;default:0"`
	BaseAmountCents  int64  `json:"base_amount_cents" gorm:"type:bigint;default:0"`
}

// OfflinePayment 是一次线下回款（或授信预收抵扣）。一笔账单允许多次部分回款。
type OfflinePayment struct {
	Id           int    `json:"id" gorm:"primaryKey"`
	EnterpriseId int    `json:"enterprise_id" gorm:"index"`
	StatementId  int    `json:"statement_id" gorm:"index"`
	AmountCents  int64  `json:"amount_cents" gorm:"type:bigint;default:0"`
	QuotaAmount  int64  `json:"quota_amount" gorm:"type:bigint;default:0"`
	Currency     string `json:"currency" gorm:"type:varchar(8);default:'USD'"`
	PaidAt       int64  `json:"paid_at" gorm:"bigint;index"`
	Method       string `json:"method" gorm:"type:varchar(32)"`
	ReferenceNo  string `json:"reference_no" gorm:"type:varchar(128);index"`
	VoucherUrl   string `json:"voucher_url" gorm:"type:varchar(512);default:''"`
	Operator     int    `json:"operator" gorm:"type:int;default:0"`
	Remark       string `json:"remark" gorm:"type:varchar(255);default:''"`
	CreatedAt    int64  `json:"created_at" gorm:"bigint"`
}

func (p *OfflinePayment) BeforeCreate(tx *gorm.DB) error {
	if p.CreatedAt == 0 {
		p.CreatedAt = common.GetTimestamp()
	}
	return nil
}

// ---------------------------------------------------------------------------
// 金额换算（基准币分 <-> quota），全程 decimal，不中途转 float。
// 额度本身按基准币记账，因此这里只经过 QuotaPerUnit，不再乘汇率。
// ---------------------------------------------------------------------------

func EnterpriseQuotaToCents(quota int64, quotaPerUnit float64) int64 {
	if quota == 0 {
		return 0
	}
	if quotaPerUnit <= 0 || math.IsNaN(quotaPerUnit) || math.IsInf(quotaPerUnit, 0) {
		return 0
	}
	baseAmount := decimal.NewFromInt(quota).Div(decimal.NewFromFloat(quotaPerUnit))
	return baseAmount.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
}

func EnterpriseCentsToQuota(cents int64, quotaPerUnit float64) int64 {
	if cents == 0 {
		return 0
	}
	if quotaPerUnit <= 0 || math.IsNaN(quotaPerUnit) || math.IsInf(quotaPerUnit, 0) {
		return 0
	}
	usd := decimal.NewFromInt(cents).Div(decimal.NewFromInt(100))
	return usd.Mul(decimal.NewFromFloat(quotaPerUnit)).Round(0).IntPart()
}

// EnterpriseBillableQuota 返回账单金额对应的应收额度。账单金额是应收的唯一权威，
// 原始用量额度只用于桶搬迁与核对；不足一分的差额按抹零处理。
// quota_per_unit 异常时回退为总用量额度，避免把应收静默清零。
func EnterpriseBillableQuota(statement *BillingStatement) int64 {
	if statement == nil {
		return 0
	}
	if statement.QuotaPerUnit <= 0 || math.IsNaN(statement.QuotaPerUnit) || math.IsInf(statement.QuotaPerUnit, 0) {
		return statement.TotalQuota
	}
	return EnterpriseCentsToQuota(statement.TotalAmountCents, statement.QuotaPerUnit)
}

// AttachBillingStatementAmounts 在接口出口回填应收额度与尾差，不落库。
func AttachBillingStatementAmounts(statements []*BillingStatement) {
	for _, statement := range statements {
		if statement == nil {
			continue
		}
		statement.BillableQuota = EnterpriseBillableQuota(statement)
		statement.RoundingQuota = statement.TotalQuota - statement.BillableQuota
	}
}

// AllocateBillingStatementItemAmounts 把账单金额按最大余数法分摊到按模型明细，
// 使明细金额合计与账单金额严格相等。余数相同时按额度降序、模型名升序，保证确定性。
func AllocateBillingStatementItemAmounts(items []*BillingStatementItem, totalAmountCents int64, quotaPerUnit float64) {
	if len(items) == 0 {
		return
	}
	if quotaPerUnit <= 0 || math.IsNaN(quotaPerUnit) || math.IsInf(quotaPerUnit, 0) {
		for _, item := range items {
			item.AmountCents = 0
		}
		return
	}
	type share struct {
		index     int
		remainder decimal.Decimal
	}
	unit := decimal.NewFromFloat(quotaPerUnit)
	shares := make([]share, len(items))
	var floorSum int64
	for i, item := range items {
		exact := decimal.NewFromInt(item.Quota).Div(unit).Mul(decimal.NewFromInt(100))
		floor := exact.Floor()
		item.AmountCents = floor.IntPart()
		floorSum += item.AmountCents
		shares[i] = share{index: i, remainder: exact.Sub(floor)}
	}
	remaining := totalAmountCents - floorSum
	if remaining > 0 {
		slices.SortFunc(shares, func(a, b share) int {
			if diff := b.remainder.Cmp(a.remainder); diff != 0 {
				return diff
			}
			if items[a.index].Quota != items[b.index].Quota {
				return cmp.Compare(items[b.index].Quota, items[a.index].Quota)
			}
			return cmp.Compare(items[a.index].ModelName, items[b.index].ModelName)
		})
		for i := 0; i < len(shares) && remaining > 0; i++ {
			items[shares[i].index].AmountCents++
			remaining--
		}
	}

	// 极端数据（decimal 精度或调整导致总盘与明细不一致）兜底：
	// 把剩余差额并入用量最大的一行，保证合计恒等于账单金额。
	var sum int64
	target := 0
	for i, item := range items {
		sum += item.AmountCents
		if item.Quota > items[target].Quota ||
			(item.Quota == items[target].Quota && item.ModelName < items[target].ModelName) {
			target = i
		}
	}
	if delta := totalAmountCents - sum; delta != 0 {
		items[target].AmountCents += delta
	}
}

// ---------------------------------------------------------------------------
// 账单查询
// ---------------------------------------------------------------------------

func GetBillingStatementById(id int) (*BillingStatement, error) {
	var statement BillingStatement
	err := DB.Where("id = ?", id).First(&statement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBillingStatementNotFound
	}
	if err != nil {
		return nil, err
	}
	return &statement, nil
}

func GetBillingStatementByPeriod(enterpriseId int, periodStart int64, periodEnd int64) (*BillingStatement, error) {
	var statement BillingStatement
	err := DB.Where("enterprise_id = ? AND period_start = ? AND period_end = ?", enterpriseId, periodStart, periodEnd).
		First(&statement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBillingStatementNotFound
	}
	if err != nil {
		return nil, err
	}
	return &statement, nil
}

type BillingStatementFilter struct {
	EnterpriseId int
	Status       string
	Keyword      string
	Offset       int
	Limit        int
}

func (f BillingStatementFilter) apply(tx *gorm.DB) *gorm.DB {
	if f.EnterpriseId > 0 {
		tx = tx.Where("enterprise_id = ?", f.EnterpriseId)
	}
	if f.Status != "" {
		tx = tx.Where("status = ?", f.Status)
	}
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		tx = tx.Where("statement_no LIKE ?", like)
	}
	return tx
}

func ListBillingStatements(filter BillingStatementFilter) ([]*BillingStatement, int64, error) {
	var total int64
	if err := filter.apply(DB.Model(&BillingStatement{})).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	var statements []*BillingStatement
	err := filter.apply(DB.Model(&BillingStatement{})).
		Order("id desc").
		Offset(filter.Offset).
		Limit(limit).
		Find(&statements).Error
	return statements, total, err
}

// AttachBillingStatementEnterprises 批量为账单回填企业名称与编码展示字段。
// 按去重后的企业 ID 做一次 IN 查询，避免列表逐条回查。
func AttachBillingStatementEnterprises(statements []*BillingStatement) error {
	ids := make([]int, 0, len(statements))
	for _, statement := range statements {
		if statement != nil && statement.EnterpriseId > 0 {
			ids = append(ids, statement.EnterpriseId)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)

	type enterpriseBrief struct {
		Id   int
		Name string
		Code string
	}
	var briefs []enterpriseBrief
	if err := DB.Model(&Enterprise{}).Select("id, name, code").Where("id IN ?", ids).Scan(&briefs).Error; err != nil {
		return err
	}
	byId := make(map[int]enterpriseBrief, len(briefs))
	for _, brief := range briefs {
		byId[brief.Id] = brief
	}
	for _, statement := range statements {
		if statement == nil {
			continue
		}
		if brief, ok := byId[statement.EnterpriseId]; ok {
			statement.EnterpriseName = brief.Name
			statement.EnterpriseCode = brief.Code
		}
	}
	return nil
}

func ListBillingStatementItems(statementId int) ([]*BillingStatementItem, error) {
	var items []*BillingStatementItem
	err := DB.Where("statement_id = ?", statementId).Order("quota DESC").Find(&items).Error
	return items, err
}

func ListOfflinePayments(statementId int) ([]*OfflinePayment, error) {
	var payments []*OfflinePayment
	err := DB.Where("statement_id = ?", statementId).Order("paid_at ASC, id ASC").Find(&payments).Error
	return payments, err
}

// ---------------------------------------------------------------------------
// 草稿
// ---------------------------------------------------------------------------

func CreateBillingStatement(statement *BillingStatement, items []*BillingStatementItem) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(statement).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return nil
		}
		for _, item := range items {
			item.StatementId = statement.Id
		}
		return tx.CreateInBatches(items, 100).Error
	})
}

func DeleteDraftBillingStatement(id int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var statement BillingStatement
		err := lockForUpdate(tx).Where("id = ?", id).First(&statement).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBillingStatementNotFound
		}
		if err != nil {
			return err
		}
		if statement.Status != BillingStatementStatusDraft {
			return ErrBillingStatementStatus
		}
		if err := tx.Where("statement_id = ?", id).Delete(&BillingStatementItem{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&BillingStatement{}).Error
	})
}

// ---------------------------------------------------------------------------
// 出账 / 回款 / 作废
// ---------------------------------------------------------------------------

// IssueBillingStatement 把账单从 draft 推进到 issued：0 号桶扣减原始用量额度，
// billed_unpaid 增加账单金额折算的应收额度；不足一分抹零。事务内只做确定性搬迁，不做聚合。
func IssueBillingStatement(statementId int, issuedAt int64, dueAt int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var statement BillingStatement
		err := lockForUpdate(tx).Where("id = ?", statementId).First(&statement).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBillingStatementNotFound
		}
		if err != nil {
			return err
		}
		if statement.Status == BillingStatementStatusIssued || statement.Status == BillingStatementStatusPartiallyPaid || statement.Status == BillingStatementStatusPaid {
			return nil // 幂等：已经发出
		}
		if statement.Status != BillingStatementStatusDraft {
			return ErrBillingStatementStatus
		}

		// 账单金额是应收的唯一权威：应收额度按金额折算，不足一分的差额抹零。
		// 桶仍按原始用量搬迁，因此桶级恒等式保持以 total_quota 为准。
		billableQuota := EnterpriseBillableQuota(&statement)
		if statement.TotalQuota != 0 {
			if err := tx.Model(&EnterpriseCreditBucket{}).
				Where("enterprise_id = ? AND bucket_no = ?", statement.EnterpriseId, 0).
				Update("credit_used", gorm.Expr("credit_used - ?", statement.TotalQuota)).Error; err != nil {
				return err
			}
		}

		// 先桶后企业：统一锁序，避免与状态变更构成死锁。
		var enterprise Enterprise
		if err := lockForUpdate(tx).Where("id = ?", statement.EnterpriseId).First(&enterprise).Error; err != nil {
			return err
		}
		if err := tx.Model(&Enterprise{}).Where("id = ?", enterprise.Id).
			Update("billed_unpaid", gorm.Expr("billed_unpaid + ?", billableQuota)).Error; err != nil {
			return err
		}

		prepaidQuota := min(max(enterprise.PrepaidCredit, 0), billableQuota)
		prepaidCents := EnterpriseQuotaToCents(prepaidQuota, statement.QuotaPerUnit)
		if prepaidCents > statement.TotalAmountCents {
			prepaidCents = statement.TotalAmountCents
			prepaidQuota = EnterpriseCentsToQuota(prepaidCents, statement.QuotaPerUnit)
		}
		if prepaidQuota > 0 {
			if err := tx.Model(&Enterprise{}).Where("id = ?", enterprise.Id).Updates(map[string]any{
				"prepaid_credit": gorm.Expr("prepaid_credit - ?", prepaidQuota),
				"billed_unpaid":  gorm.Expr("billed_unpaid - ?", prepaidQuota),
			}).Error; err != nil {
				return err
			}
			payment := &OfflinePayment{
				EnterpriseId: enterprise.Id,
				StatementId:  statement.Id,
				AmountCents:  prepaidCents,
				QuotaAmount:  prepaidQuota,
				Currency:     statement.Currency,
				PaidAt:       issuedAt,
				Method:       OfflinePaymentMethodPrepaid,
				ReferenceNo:  fmt.Sprintf("prepaid:%d", statement.Id),
				Remark:       "prepaid credit applied at issue",
			}
			if err := tx.Create(payment).Error; err != nil {
				return err
			}
		}

		status := BillingStatementStatusIssued
		// 零元账单（用量不足一分被抹平）出账即结清，不产生永远收不到的应收单。
		if statement.TotalAmountCents <= 0 || prepaidCents >= statement.TotalAmountCents {
			status = BillingStatementStatusPaid
		}
		if err := tx.Model(&BillingStatement{}).Where("id = ?", statement.Id).Updates(map[string]any{
			"status":                status,
			"issued_at":             issuedAt,
			"due_at":                dueAt,
			"paid_amount_cents":     prepaidCents,
			"prepaid_applied_quota": prepaidQuota,
			"prepaid_applied_cents": prepaidCents,
		}).Error; err != nil {
			return err
		}
		return syncEnterpriseCreditSnapshotTx(tx, enterprise.Id)
	})
}

// RegisterOfflinePayment 登记一次线下回款，允许分次；超额部分转入预收余额。
func RegisterOfflinePayment(payment *OfflinePayment) error {
	if payment == nil || payment.AmountCents <= 0 {
		return errors.New("offline payment amount must be positive")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var statement BillingStatement
		err := lockForUpdate(tx).Where("id = ?", payment.StatementId).First(&statement).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBillingStatementNotFound
		}
		if err != nil {
			return err
		}
		switch statement.Status {
		case BillingStatementStatusDraft, BillingStatementStatusVoid:
			return ErrBillingStatementStatus
		}
		if statement.Status == BillingStatementStatusPaid {
			return ErrBillingStatementStatus
		}

		// 应收额度以账单金额为准。预收抵扣行也写进 offline_payments，
		// 因此这里只累加 quota_amount，不再叠加 prepaid_applied_quota。
		billableQuota := EnterpriseBillableQuota(&statement)
		var appliedQuotaBefore int64
		if err := tx.Model(&OfflinePayment{}).
			Where("statement_id = ?", statement.Id).
			Select("COALESCE(SUM(quota_amount), 0)").
			Scan(&appliedQuotaBefore).Error; err != nil {
			return err
		}
		remainingQuota := billableQuota - appliedQuotaBefore
		if remainingQuota < 0 {
			remainingQuota = 0
		}

		remainingCents := statement.TotalAmountCents - statement.PaidAmountCents
		if remainingCents < 0 {
			remainingCents = 0
		}
		appliedCents := min(payment.AmountCents, remainingCents)
		overflowCents := payment.AmountCents - appliedCents

		paidAmount := statement.PaidAmountCents + appliedCents
		settled := paidAmount >= statement.TotalAmountCents
		var appliedQuota int64
		if settled {
			// 结清时核销完本账单的全部剩余应收额度，由最后一笔吸收
			// 「分 → quota」的换算尾差，保证 billed_unpaid 精确归零。
			appliedQuota = remainingQuota
		} else {
			appliedQuota = min(EnterpriseCentsToQuota(appliedCents, statement.QuotaPerUnit), remainingQuota)
		}
		overflowQuota := EnterpriseCentsToQuota(overflowCents, statement.QuotaPerUnit)

		status := BillingStatementStatusPartiallyPaid
		if settled {
			status = BillingStatementStatusPaid
		}
		if err := tx.Model(&BillingStatement{}).Where("id = ?", statement.Id).Updates(map[string]any{
			"paid_amount_cents": paidAmount,
			"status":            status,
		}).Error; err != nil {
			return err
		}

		enterpriseUpdates := map[string]any{
			"billed_unpaid": gorm.Expr("billed_unpaid - ?", appliedQuota),
		}
		if overflowQuota > 0 {
			enterpriseUpdates["prepaid_credit"] = gorm.Expr("prepaid_credit + ?", overflowQuota)
		}
		if err := tx.Model(&Enterprise{}).Where("id = ?", statement.EnterpriseId).
			Updates(enterpriseUpdates).Error; err != nil {
			return err
		}

		payment.EnterpriseId = statement.EnterpriseId
		payment.QuotaAmount = appliedQuota
		payment.Currency = statement.Currency
		if payment.PaidAt == 0 {
			payment.PaidAt = common.GetTimestamp()
		}
		return tx.Create(payment).Error
	})
}

// VoidBillingStatement 作废账单：仅未收到线下回款的账单可作废。
// 桶与预收余额一并回滚，保证额度恒等式不被破坏。
func VoidBillingStatement(statementId int, reason string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var statement BillingStatement
		err := lockForUpdate(tx).Where("id = ?", statementId).First(&statement).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrBillingStatementNotFound
		}
		if err != nil {
			return err
		}
		if statement.Status == BillingStatementStatusVoid {
			return nil
		}
		switch statement.Status {
		case BillingStatementStatusIssued, BillingStatementStatusOverdue, BillingStatementStatusPartiallyPaid:
		case BillingStatementStatusPaid:
			// 零元账单（用量不足一分被抹平）出账即结清，但没收到任何款项，仍允许作废。
			if statement.TotalAmountCents > 0 {
				return ErrBillingStatementStatus
			}
		default:
			return ErrBillingStatementStatus
		}
		if statement.PaidAmountCents != statement.PrepaidAppliedCents {
			return ErrBillingStatementHasPayments
		}

		if statement.TotalQuota != 0 {
			if err := tx.Model(&EnterpriseCreditBucket{}).
				Where("enterprise_id = ? AND bucket_no = ?", statement.EnterpriseId, 0).
				Update("credit_used", gorm.Expr("credit_used + ?", statement.TotalQuota)).Error; err != nil {
				return err
			}
		}
		// 出账记入的是应收额度，作废必须原额冲减，否则抹零部分会被重复计回应收。
		billableQuota := EnterpriseBillableQuota(&statement)
		updates := map[string]any{
			"billed_unpaid": gorm.Expr("billed_unpaid - ?", billableQuota),
		}
		if statement.PrepaidAppliedQuota > 0 {
			updates["prepaid_credit"] = gorm.Expr("prepaid_credit + ?", statement.PrepaidAppliedQuota)
			updates["billed_unpaid"] = gorm.Expr("billed_unpaid + ?", statement.PrepaidAppliedQuota-billableQuota)
		}
		if err := tx.Model(&Enterprise{}).Where("id = ?", statement.EnterpriseId).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Where("statement_id = ? AND method = ?", statement.Id, OfflinePaymentMethodPrepaid).
			Delete(&OfflinePayment{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&BillingStatement{}).Where("id = ?", statement.Id).Updates(map[string]any{
			"status":                BillingStatementStatusVoid,
			"void_reason":           reason,
			"paid_amount_cents":     0,
			"prepaid_applied_quota": 0,
			"prepaid_applied_cents": 0,
		}).Error; err != nil {
			return err
		}
		return syncEnterpriseCreditSnapshotTx(tx, statement.EnterpriseId)
	})
}

// MarkOverdueBillingStatements 把到期未结清的账单标记为 overdue，返回受影响行数。
func MarkOverdueBillingStatements(now int64) (int64, error) {
	result := DB.Model(&BillingStatement{}).
		Where("status IN ? AND due_at > 0 AND due_at < ? AND paid_amount_cents < total_amount_cents",
			[]string{BillingStatementStatusIssued, BillingStatementStatusPartiallyPaid}, now).
		Updates(map[string]any{"status": BillingStatementStatusOverdue, "updated_at": now})
	return result.RowsAffected, result.Error
}

func syncEnterpriseCreditSnapshotTx(tx *gorm.DB, enterpriseId int) error {
	var used int64
	if err := tx.Model(&EnterpriseCreditBucket{}).
		Where("enterprise_id = ?", enterpriseId).
		Select("COALESCE(SUM(credit_used), 0)").
		Scan(&used).Error; err != nil {
		return err
	}
	return tx.Model(&Enterprise{}).Where("id = ?", enterpriseId).
		Update("credit_used_snapshot", used).Error
}

// CountOpenBillingStatements 返回未结清且未作废的账单数量，用于删除账号前的保护。
func CountOpenBillingStatements(enterpriseId int) (int64, error) {
	var count int64
	err := DB.Model(&BillingStatement{}).
		Where("enterprise_id = ? AND status IN ?", enterpriseId, []string{
			BillingStatementStatusDraft,
			BillingStatementStatusIssued,
			BillingStatementStatusPartiallyPaid,
			BillingStatementStatusOverdue,
		}).
		Count(&count).Error
	return count, err
}

// SumIssuedStatementQuota 返回已发出（未作废）账单的额度合计。
// 桶级恒等式需要把它从桶余额里扣掉：出账只做搬迁，占用总量守恒。
func SumIssuedStatementQuota(enterpriseId int) (int64, error) {
	var total int64
	err := DB.Model(&BillingStatement{}).
		Where("enterprise_id = ? AND status IN ?", enterpriseId, []string{
			BillingStatementStatusIssued,
			BillingStatementStatusPartiallyPaid,
			BillingStatementStatusPaid,
			BillingStatementStatusOverdue,
		}).
		Select("COALESCE(SUM(total_quota), 0)").
		Scan(&total).Error
	return total, err
}

// BillingStatementSummary 是账单列表的跨企业汇总，与列表筛选无关。
type BillingStatementSummary struct {
	TotalStatements int64 `json:"total_statements"`
	TotalCents      int64 `json:"total_cents"`
	PaidCents       int64 `json:"paid_cents"`
	UnpaidCents     int64 `json:"unpaid_cents"`
}

// SumBillingStatements 汇总所有已出账账单：已付清账单也要计入账单数、
// 出账金额与回款金额；未出账草稿和已作废账单不计入。
func SumBillingStatements() (BillingStatementSummary, error) {
	var row BillingStatementSummary
	err := DB.Model(&BillingStatement{}).
		Where("status IN ?", []string{
			BillingStatementStatusIssued,
			BillingStatementStatusPartiallyPaid,
			BillingStatementStatusPaid,
			BillingStatementStatusOverdue,
		}).
		Select("COUNT(*) AS total_statements, COALESCE(SUM(total_amount_cents), 0) AS total_cents, COALESCE(SUM(paid_amount_cents), 0) AS paid_cents, COALESCE(SUM(total_amount_cents - paid_amount_cents), 0) AS unpaid_cents").
		Scan(&row).Error
	return row, err
}
