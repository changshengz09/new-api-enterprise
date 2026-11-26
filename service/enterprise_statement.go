package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// ---------------------------------------------------------------------------
// 账期账单：草稿、发出、回款、作废
// ---------------------------------------------------------------------------

const (
	defaultEnterpriseFreezeWaitSeconds = 6
	maxEnterpriseFreezeWaitSeconds     = 300
)

var ErrEnterprisePaymentInput = errors.New("invalid offline payment")

func enterpriseFreezeWait() time.Duration {
	seconds := common.GetEnvOrDefault("ENTERPRISE_BILLING_FREEZE_WAIT_SECONDS", defaultEnterpriseFreezeWaitSeconds)
	if seconds < 0 {
		seconds = 0
	}
	if seconds > maxEnterpriseFreezeWaitSeconds {
		seconds = maxEnterpriseFreezeWaitSeconds
	}
	return time.Duration(seconds) * time.Second
}

// GenerateEnterpriseStatementDraft 从日汇总生成账单草稿。重复调用返回已有草稿。
func GenerateEnterpriseStatementDraft(enterpriseId int, periodStart time.Time, periodEnd time.Time) (*model.BillingStatement, error) {
	if !periodEnd.After(periodStart) {
		return nil, errors.New("billing period end must be after start")
	}
	enterprise, err := model.GetEnterpriseById(enterpriseId)
	if err != nil {
		return nil, err
	}
	existing, err := model.GetBillingStatementByPeriod(enterpriseId, periodStart.Unix(), periodEnd.Unix())
	if err == nil {
		if existing.Status == model.BillingStatementStatusDraft {
			return existing, nil
		}
		return nil, model.ErrBillingStatementStatus
	}
	if err != model.ErrBillingStatementNotFound {
		return nil, err
	}

	// 结算侧是异步聚合，出账前先把本节点的增量落库。
	FlushEnterpriseDaily()

	startDay := model.EnterpriseDay(periodStart.Unix(), enterprise.TimeZone)
	endDay := model.EnterpriseDay(periodEnd.Unix(), enterprise.TimeZone)
	quota, _, adjustQuota, requestCount, err := model.SumEnterpriseDaily(enterpriseId, startDay, endDay)
	if err != nil {
		return nil, err
	}
	totalQuota := quota + adjustQuota

	usageRows, err := model.ListEnterpriseUsageByModel(enterpriseId, startDay, endDay)
	if err != nil {
		return nil, err
	}
	tokenUsage := map[string]model.EnterpriseLogUsageRow{}
	if common.LogConsumeEnabled {
		rows, logErr := model.SumEnterpriseLogUsage(enterprise.UserId, periodStart.Unix(), periodEnd.Unix())
		if logErr != nil {
			common.SysError(common.LogText("failed to aggregate statement token usage (enterprise=%d): %s", enterpriseId, logErr.Error()))
		} else {
			for _, row := range rows {
				tokenUsage[row.ModelName] = row
			}
		}
	}

	totalAmountCents := model.EnterpriseQuotaToCents(totalQuota, common.QuotaPerUnit)
	items := make([]*model.BillingStatementItem, 0, len(usageRows))
	for _, row := range usageRows {
		lineQuota := row.Quota + row.AdjustQuota
		tokens := tokenUsage[row.ModelName]
		items = append(items, &model.BillingStatementItem{
			ModelName:        row.ModelName,
			RequestCount:     row.RequestCount,
			PromptTokens:     tokens.PromptTokens,
			CompletionTokens: tokens.CompletionTokens,
			Quota:            lineQuota,
			BaseQuota:        row.BaseQuota,
			AdjustQuota:      row.AdjustQuota,
			BaseAmountCents:  model.EnterpriseQuotaToCents(row.BaseQuota, common.QuotaPerUnit),
		})
	}
	// 明细金额合计必须等于账单金额，尾差按最大余数法分摊到明细行。
	model.AllocateBillingStatementItemAmounts(items, totalAmountCents, common.QuotaPerUnit)

	currency := enterprise.Currency
	if currency == "" {
		currency = operation_setting.GetBaseCurrency()
	}
	exchangeRate := operation_setting.GetUsdToBaseRate()
	if exchangeRate <= 0 {
		exchangeRate = 1
	}
	statement := &model.BillingStatement{
		EnterpriseId:     enterpriseId,
		StatementNo:      fmt.Sprintf("ES-%s-%d-%d", enterprise.Code, startDay, endDay),
		PeriodStart:      periodStart.Unix(),
		PeriodEnd:        periodEnd.Unix(),
		PeriodStartDay:   startDay,
		PeriodEndDay:     endDay,
		TotalQuota:       totalQuota,
		TotalAmountCents: totalAmountCents,
		Currency:         currency,
		ExchangeRate:     exchangeRate,
		QuotaPerUnit:     common.QuotaPerUnit,
		Status:           model.BillingStatementStatusDraft,
		RequestCount:     requestCount,
	}
	if err := model.CreateBillingStatement(statement, items); err != nil {
		return nil, err
	}
	model.AttachBillingStatementAmounts([]*model.BillingStatement{statement})
	return statement, nil
}

// IssueEnterpriseStatement 冻结桶 → 等待在途收敛与日汇总 flush → 桶级核对 → 发出。
// 事务内只做确定性搬迁，聚合与核对都在事务之外。
func IssueEnterpriseStatement(statementId int) error {
	statement, err := model.GetBillingStatementById(statementId)
	if err != nil {
		return err
	}
	switch statement.Status {
	case model.BillingStatementStatusIssued, model.BillingStatementStatusPartiallyPaid, model.BillingStatementStatusPaid, model.BillingStatementStatusOverdue:
		return nil
	case model.BillingStatementStatusDraft:
	default:
		return model.ErrBillingStatementStatus
	}
	enterprise, err := model.GetEnterpriseById(statement.EnterpriseId)
	if err != nil {
		return err
	}

	if err := model.SetEnterpriseBucketStatus(enterprise.Id, model.EnterpriseStatusBillingFrozen); err != nil {
		return err
	}
	defer func() {
		fresh, getErr := model.GetEnterpriseById(enterprise.Id)
		if getErr != nil {
			_ = model.SetEnterpriseBucketStatus(enterprise.Id, model.EnterpriseStatusEnabled)
			return
		}
		_ = model.SetEnterpriseBucketStatus(enterprise.Id, fresh.Status)
		model.InvalidateEnterpriseRuntime(fresh.UserId)
	}()

	FlushEnterpriseDaily()
	if wait := enterpriseFreezeWait(); wait > 0 {
		time.Sleep(wait)
	}
	if _, _, diff, err := CheckEnterpriseCreditIdentity(enterprise.Id); err != nil {
		return err
	} else if diff != 0 {
		return fmt.Errorf("%w: credit bucket differs from the ledger by %d quota", ErrEnterpriseReconcileFailed, diff)
	}

	now := common.GetTimestamp()
	dueAt := model.EnterpriseDueAt(now, enterprise.PaymentTermsMonths, enterprise.TimeZone)
	if err := model.IssueBillingStatement(statementId, now, dueAt); err != nil {
		return err
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	return nil
}

type OfflinePaymentInput struct {
	AmountCents int64  `json:"amount_cents"`
	PaidAt      int64  `json:"paid_at"`
	Method      string `json:"method"`
	ReferenceNo string `json:"reference_no"`
	VoucherUrl  string `json:"voucher_url"`
	Remark      string `json:"remark"`
}

func RegisterEnterpriseStatementPayment(statementId int, input OfflinePaymentInput, operator int) (*model.OfflinePayment, error) {
	if input.AmountCents <= 0 {
		return nil, ErrEnterprisePaymentInput
	}
	if input.PaidAt == 0 {
		input.PaidAt = common.GetTimestamp()
	}
	if input.Method == "" {
		input.Method = "bank_transfer"
	}
	payment := &model.OfflinePayment{
		StatementId: statementId,
		AmountCents: input.AmountCents,
		PaidAt:      input.PaidAt,
		Method:      input.Method,
		ReferenceNo: input.ReferenceNo,
		VoucherUrl:  input.VoucherUrl,
		Operator:    operator,
		Remark:      input.Remark,
	}
	if err := model.RegisterOfflinePayment(payment); err != nil {
		return nil, err
	}
	statement, err := model.GetBillingStatementById(statementId)
	if err == nil {
		if enterprise, entErr := model.GetEnterpriseById(statement.EnterpriseId); entErr == nil {
			model.InvalidateEnterpriseRuntime(enterprise.UserId)
		}
	}
	return payment, nil
}

func VoidEnterpriseStatement(statementId int, reason string) error {
	if reason == "" {
		return errors.New("void reason is required")
	}
	statement, err := model.GetBillingStatementById(statementId)
	if err != nil {
		return err
	}
	if err := model.VoidBillingStatement(statementId, reason); err != nil {
		return err
	}
	if enterprise, entErr := model.GetEnterpriseById(statement.EnterpriseId); entErr == nil {
		model.InvalidateEnterpriseRuntime(enterprise.UserId)
	}
	return nil
}

// DeleteEnterpriseStatement 只允许删除草稿账单；已有回款的账单拒绝删除。
func DeleteEnterpriseStatement(statementId int) (*model.BillingStatement, error) {
	statement, err := model.GetBillingStatementById(statementId)
	if err != nil {
		return nil, err
	}
	if statement.Status != model.BillingStatementStatusDraft {
		return nil, model.ErrBillingStatementStatus
	}
	payments, err := model.ListOfflinePayments(statementId)
	if err != nil {
		return nil, err
	}
	if len(payments) > 0 {
		return nil, model.ErrBillingStatementHasPayments
	}
	if err := model.DeleteDraftBillingStatement(statementId); err != nil {
		return nil, err
	}
	return statement, nil
}

type EnterpriseStatementDetail struct {
	Statement *model.BillingStatement       `json:"statement"`
	Items     []*model.BillingStatementItem `json:"items"`
	Payments  []*model.OfflinePayment       `json:"payments"`
}

func GetEnterpriseStatementDetail(statementId int) (*EnterpriseStatementDetail, error) {
	statement, err := model.GetBillingStatementById(statementId)
	if err != nil {
		return nil, err
	}
	if err := model.AttachBillingStatementEnterprises([]*model.BillingStatement{statement}); err != nil {
		return nil, err
	}
	model.AttachBillingStatementAmounts([]*model.BillingStatement{statement})
	items, err := model.ListBillingStatementItems(statementId)
	if err != nil {
		return nil, err
	}
	payments, err := model.ListOfflinePayments(statementId)
	if err != nil {
		return nil, err
	}
	return &EnterpriseStatementDetail{Statement: statement, Items: items, Payments: payments}, nil
}

// MarkEnterpriseStatementsOverdue 由定时任务调用，只标记不自动停服。
func MarkEnterpriseStatementsOverdue() (int64, error) {
	return model.MarkOverdueBillingStatements(common.GetTimestamp())
}

// GetEnterpriseDashboardStats 是企业列表页的四张指标卡。
func GetEnterpriseDashboardStats() (*model.EnterpriseDashboardStats, error) {
	return model.SumEnterpriseDashboardStats()
}
