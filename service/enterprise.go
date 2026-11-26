package service

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// ---------------------------------------------------------------------------
// 企业管理
// ---------------------------------------------------------------------------

var (
	ErrEnterpriseModeSwitchBlocked = errors.New("enterprise still has outstanding credit usage or unpaid bills")
	ErrEnterpriseUserMissing       = errors.New("enterprise owner user does not exist")
)

type EnterpriseInput struct {
	UserId             int
	Name               string
	Code               string
	DiscountPermille   int
	SettlementDay      int
	PaymentTermsMonths int
	TimeZone           string
	InvoiceTitle       string
	TaxNo              string
	MaxRequestQuota    int64
	HardStopQuota      int64
}

func (input EnterpriseInput) normalize() (EnterpriseInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return input, errors.New("enterprise name is required")
	}
	input.Code = model.NormalizeEnterpriseCode(input.Code)
	if input.Code == "" {
		return input, errors.New("enterprise code is required")
	}
	if len(input.Code) > 64 {
		return input, errors.New("enterprise code is too long")
	}
	if input.SettlementDay == 0 {
		input.SettlementDay = 1
	}
	if err := model.ValidateEnterpriseSettlementDay(input.SettlementDay); err != nil {
		return input, err
	}
	if input.PaymentTermsMonths == 0 {
		input.PaymentTermsMonths = model.DefaultEnterprisePaymentTermsMonths
	}
	if err := model.ValidateEnterprisePaymentTermsMonths(input.PaymentTermsMonths); err != nil {
		return input, err
	}
	if err := model.ValidateEnterpriseTimeZone(input.TimeZone); err != nil {
		return input, err
	}
	input.DiscountPermille = model.NormalizeEnterpriseDiscountPermille(input.DiscountPermille)
	if input.MaxRequestQuota < 0 || input.HardStopQuota < 0 {
		return input, errors.New("quota limits cannot be negative")
	}
	return input, nil
}

func CreateEnterprise(input EnterpriseInput) (*model.Enterprise, error) {
	input, err := input.normalize()
	if err != nil {
		return nil, err
	}
	user, err := model.GetUserById(input.UserId, false)
	if err != nil || user == nil {
		return nil, ErrEnterpriseUserMissing
	}
	if _, err := model.GetEnterpriseByUserId(input.UserId); err == nil {
		return nil, model.ErrEnterpriseUserBound
	} else if err != model.ErrEnterpriseNotFound {
		return nil, err
	}
	if _, err := model.GetEnterpriseByCode(input.Code); err == nil {
		return nil, fmt.Errorf("enterprise code %s already exists", input.Code)
	} else if err != model.ErrEnterpriseNotFound {
		return nil, err
	}

	enterprise := &model.Enterprise{
		UserId:             input.UserId,
		Name:               input.Name,
		Code:               input.Code,
		Status:             model.EnterpriseStatusEnabled,
		BillingMode:        model.EnterpriseBillingModePrepaid,
		Currency:           operation_setting.GetBaseCurrency(),
		DiscountPermille:   input.DiscountPermille,
		SettlementDay:      input.SettlementDay,
		PaymentTermsMonths: input.PaymentTermsMonths,
		TimeZone:           input.TimeZone,
		InvoiceTitle:       input.InvoiceTitle,
		TaxNo:              input.TaxNo,
		MaxRequestQuota:    input.MaxRequestQuota,
		HardStopQuota:      input.HardStopQuota,
	}
	if err := model.CreateEnterprise(enterprise); err != nil {
		return nil, err
	}
	model.InvalidateEnterpriseRuntime(input.UserId)
	return enterprise, nil
}

func UpdateEnterprise(id int, input EnterpriseInput) (*model.Enterprise, error) {
	input, err := input.normalize()
	if err != nil {
		return nil, err
	}
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		return nil, err
	}
	if input.Code != enterprise.Code {
		if _, err := model.GetEnterpriseByCode(input.Code); err == nil {
			return nil, fmt.Errorf("enterprise code %s already exists", input.Code)
		} else if err != model.ErrEnterpriseNotFound {
			return nil, err
		}
	}
	fields := map[string]any{
		"name":                 input.Name,
		"code":                 input.Code,
		"discount_permille":    input.DiscountPermille,
		"settlement_day":       input.SettlementDay,
		"payment_terms_months": input.PaymentTermsMonths,
		"time_zone":            input.TimeZone,
		"invoice_title":        input.InvoiceTitle,
		"tax_no":               input.TaxNo,
		"max_request_quota":    input.MaxRequestQuota,
		"hard_stop_quota":      input.HardStopQuota,
	}
	if err := model.UpdateEnterprise(id, fields); err != nil {
		return nil, err
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	return model.GetEnterpriseById(id)
}

func SetEnterpriseCreditLimit(id int, creditLimit int64) (*model.Enterprise, error) {
	if creditLimit < 0 {
		return nil, errors.New("credit limit cannot be negative")
	}
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		return nil, err
	}
	if err := model.UpdateEnterprise(id, map[string]any{"credit_limit": creditLimit}); err != nil {
		return nil, err
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	return model.GetEnterpriseById(id)
}

func SetEnterpriseStatus(id int, status int) (*model.Enterprise, error) {
	switch status {
	case model.EnterpriseStatusEnabled, model.EnterpriseStatusSuspended, model.EnterpriseStatusClosed:
	default:
		return nil, errors.New("invalid enterprise status")
	}
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		return nil, err
	}
	if err := model.UpdateEnterpriseStatus(id, status); err != nil {
		return nil, err
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	return model.GetEnterpriseById(id)
}

// SwitchEnterpriseBillingMode 切换预付/后付。要求授信占用与已出账未回款都为 0，
// 切到后付时把主账号名下所有令牌置为无限额度。
func SwitchEnterpriseBillingMode(id int, mode string) (*model.Enterprise, error) {
	if mode != model.EnterpriseBillingModePrepaid && mode != model.EnterpriseBillingModePostpaid {
		return nil, errors.New("invalid billing mode")
	}
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		return nil, err
	}
	if enterprise.BillingMode == mode {
		return enterprise, nil
	}
	used, err := model.SumEnterpriseCreditUsed(id)
	if err != nil {
		return nil, err
	}
	if used != 0 || enterprise.BilledUnpaid != 0 {
		return nil, ErrEnterpriseModeSwitchBlocked
	}
	if mode == model.EnterpriseBillingModePostpaid {
		if err := model.SetUserTokensUnlimitedQuota(enterprise.UserId, true); err != nil {
			return nil, err
		}
	}
	if err := model.UpdateEnterprise(id, map[string]any{"billing_mode": mode}); err != nil {
		return nil, err
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	return model.GetEnterpriseById(id)
}

// ---------------------------------------------------------------------------
// 自助视图
// ---------------------------------------------------------------------------

type EnterpriseSelfSummary struct {
	Enterprise        *model.Enterprise `json:"enterprise"`
	CreditUsed        int64             `json:"credit_used"`
	BilledUnpaid      int64             `json:"billed_unpaid"`
	PrepaidCredit     int64             `json:"prepaid_credit"`
	AvailableQuota    int64             `json:"available_quota"`
	IsPostpaid        bool              `json:"is_postpaid"`
	CurrentPeriodFrom int64             `json:"current_period_from"`
	CurrentPeriodTo   int64             `json:"current_period_to"`
}

func GetEnterpriseSelfSummary(userId int) (*EnterpriseSelfSummary, error) {
	enterprise, err := model.GetEnterpriseByUserId(userId)
	if err != nil {
		return nil, err
	}
	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	if err != nil {
		return nil, err
	}
	available := enterprise.CreditLimit + enterprise.PrepaidCredit - used - enterprise.BilledUnpaid
	periodStart, periodEnd := model.EnterprisePeriodStart(time.Now(), enterprise.SettlementDay, enterprise.TimeZone)
	return &EnterpriseSelfSummary{
		Enterprise:        enterprise,
		CreditUsed:        used,
		BilledUnpaid:      enterprise.BilledUnpaid,
		PrepaidCredit:     enterprise.PrepaidCredit,
		AvailableQuota:    available,
		IsPostpaid:        enterprise.IsPostpaid(),
		CurrentPeriodFrom: periodStart.Unix(),
		CurrentPeriodTo:   periodEnd.Unix(),
	}, nil
}

// EnsurePostpaidTokensUnlimited 把后付用户名下令牌置为无限额度。
func EnsurePostpaidTokensUnlimited(userId int) error {
	return model.SetUserTokensUnlimitedQuota(userId, true)
}

// IsPostpaidUser 返回用户是否绑定了后付企业（含挂起/关闭状态）。
func IsPostpaidUser(userId int) (bool, error) {
	runtime, err := model.GetEnterpriseRuntime(userId)
	if err != nil {
		return false, err
	}
	return runtime != nil && runtime.IsPostpaid(), nil
}

// PostpaidEnterpriseBlocksPrepaidPurchase 判断用户的充值/购买套餐入口是否应被拒绝。
// 只有启用的后付企业才拦截；挂起企业同样拒绝，避免资金进错账户。
func PostpaidEnterpriseBlocksPrepaidPurchase(userId int) (bool, error) {
	runtime, err := model.GetEnterpriseRuntime(userId)
	if err != nil {
		return false, err
	}
	return runtime != nil && runtime.IsPostpaid(), nil
}

// SuspendEnterpriseForDisabledUser 主账号被封禁时自动挂起企业，
// 桶行状态同步后新请求立即被拒绝；解封后需管理员手工恢复企业。
func SuspendEnterpriseForDisabledUser(userId int) error {
	enterprise, err := model.GetEnterpriseByUserId(userId)
	if err == model.ErrEnterpriseNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if enterprise.Status != model.EnterpriseStatusEnabled {
		return nil
	}
	if err := model.UpdateEnterpriseStatus(enterprise.Id, model.EnterpriseStatusSuspended); err != nil {
		return err
	}
	model.InvalidateEnterpriseRuntime(userId)
	return nil
}

// EnsureEnterpriseAllowsUserDeletion 删除主账号前的 fail-closed 校验：
// 企业必须已关闭、已出账未回款为零、无未出账占用、无未结账单。
func EnsureEnterpriseAllowsUserDeletion(userId int) error {
	enterprise, err := model.GetEnterpriseByUserId(userId)
	if err == model.ErrEnterpriseNotFound {
		return nil
	}
	if err != nil {
		// 零回归：企业表不可用（例如尚未迁移的自定义部署）时按未绑定处理，
		// 保持原有的用户删除行为。
		common.SysError(common.LogText("failed to load enterprise before user deletion, skipping enterprise checks (user=%d): %s", userId, err.Error()))
		return nil
	}
	if enterprise.Status != model.EnterpriseStatusClosed {
		return errors.New("enterprise must be closed before deleting its owner account")
	}
	if enterprise.BilledUnpaid != 0 {
		return errors.New("enterprise still has unpaid bills")
	}
	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	if err != nil {
		return err
	}
	if used != 0 {
		return errors.New("enterprise still has unsettled credit usage")
	}
	open, err := model.CountOpenBillingStatements(enterprise.Id)
	if err != nil {
		return err
	}
	if open > 0 {
		return errors.New("enterprise still has open billing statements")
	}
	return nil
}

// EnterpriseUsageRate 返回占用率（0-1），授信额度为 0 时返回 0。
func EnterpriseUsageRate(used int64, unpaid int64, creditLimit int64) float64 {
	if creditLimit <= 0 {
		return 0
	}
	rate := float64(used+unpaid) / float64(creditLimit)
	if math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0
	}
	return rate
}

// EnterpriseAvailableQuota 是自助页与列表页的可用额度口径。
func EnterpriseAvailableQuota(enterprise *model.Enterprise, used int64) int64 {
	if enterprise == nil {
		return 0
	}
	return enterprise.CreditLimit + enterprise.PrepaidCredit - used - enterprise.BilledUnpaid
}

// CurrentEnterpriseDay 返回当前时刻在企业时区的 YYYYMMDD。
func CurrentEnterpriseDay(enterprise *model.Enterprise) int {
	tz := ""
	if enterprise != nil {
		tz = enterprise.TimeZone
	}
	return model.EnterpriseDay(common.GetTimestamp(), tz)
}
