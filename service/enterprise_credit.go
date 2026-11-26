package service

import (
	"errors"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// ErrEnterpriseRequestQuotaExceeded 单请求额度超过企业上限。
// 仅拦截首次预扣，发送前补扣与结算差额不复核（软约束）。
var ErrEnterpriseRequestQuotaExceeded = errors.New("enterprise request quota exceeded")

// CreditFunding 从企业授信账户扣费。
//
// 预扣：单桶条件更新 + hold 覆盖写（同一事务）。
// 结算：删除 hold（RowsAffected=0 即已收敛）+ 单桶差额；实际额度投递日汇总。
// 退款：行锁读 hold、删除、回补桶。
type CreditFunding struct {
	enterpriseId     int
	userId           int
	requestId        string
	bucketNo         int
	modelName        string
	timeZone         string
	discountPermille int
	maxRequestQuota  int64
	consumed         int
	settled          bool
	refunded         bool
	mu               sync.Mutex
}

func NewCreditFunding(relayInfo *relaycommon.RelayInfo, runtime *model.EnterpriseRuntime, modelName string) *CreditFunding {
	bucketNo := model.BucketNoForRequest(relayInfo.RequestId)
	return &CreditFunding{
		enterpriseId:     runtime.EnterpriseId,
		userId:           relayInfo.UserId,
		requestId:        relayInfo.RequestId,
		bucketNo:         bucketNo,
		modelName:        modelName,
		timeZone:         runtime.TimeZone,
		discountPermille: runtime.DiscountPermille,
		maxRequestQuota:  runtime.MaxRequestQuota,
	}
}

func (c *CreditFunding) Source() string { return BillingSourceCredit }

func (c *CreditFunding) PreConsume(amount int) error {
	if amount <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.settled || c.refunded {
		return nil
	}
	if c.consumed == 0 && c.maxRequestQuota > 0 && int64(amount) > c.maxRequestQuota {
		return ErrEnterpriseRequestQuotaExceeded
	}
	next := c.consumed + amount
	if err := model.ReserveEnterpriseCredit(c.enterpriseId, c.bucketNo, c.requestId, int64(amount), int64(next)); err != nil {
		return err
	}
	c.consumed = next
	return nil
}

func (c *CreditFunding) Settle(delta int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.settled || c.refunded {
		return nil
	}
	if err := model.SettleEnterpriseCredit(c.enterpriseId, c.bucketNo, c.requestId, int64(delta)); err != nil {
		return err
	}
	c.settled = true

	actual := int64(c.consumed + delta)
	if actual > 0 {
		base := actual
		if c.discountPermille > 0 && c.discountPermille != 1000 {
			base = actual * 1000 / int64(c.discountPermille)
		}
		enqueueEnterpriseDaily(c.enterpriseId, model.EnterpriseDay(common.GetTimestamp(), c.timeZone), c.modelName, actual, base, 1)
	}
	return nil
}

func (c *CreditFunding) Refund() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.settled || c.refunded {
		return nil
	}
	c.refunded = true
	return model.RefundEnterpriseCredit(c.requestId)
}

// RollbackReserve 部分回滚一次补扣，供 BillingSession.rollbackFundingReserve 使用。
func (c *CreditFunding) RollbackReserve(delta int) error {
	if delta <= 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.settled || c.refunded {
		return nil
	}
	if err := model.RollbackEnterpriseCreditReserve(c.enterpriseId, c.bucketNo, c.requestId, int64(delta)); err != nil {
		return err
	}
	c.consumed -= delta
	if c.consumed < 0 {
		c.consumed = 0
	}
	return nil
}

func (c *CreditFunding) Consumed() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.consumed
}

// ApplyEnterpriseDiscount 把企业统一折扣作用到分组倍率上。
// 返回命中的企业运行态（可能为 nil），调用方用它填充日志与准入信息。
func ApplyEnterpriseDiscount(userId int, ratio float64) (float64, *model.EnterpriseRuntime, error) {
	runtime, err := model.GetEnterpriseRuntime(userId)
	if err != nil || runtime == nil || !runtime.IsPostpaid() {
		return ratio, runtime, err
	}
	permille := runtime.DiscountPermille
	if permille <= 0 || permille > 1000 {
		permille = 1000
	}
	if permille != 1000 {
		ratio *= float64(permille) / 1000
	}
	return ratio, runtime, nil
}

// ---------------------------------------------------------------------------
// 旁路调整
// ---------------------------------------------------------------------------

// ResolvePostpaidEnterprise 返回用户的启用的后付企业；未绑定或预付返回 nil。
func ResolvePostpaidEnterprise(userId int) (*model.EnterpriseRuntime, error) {
	runtime, err := model.GetEnterpriseRuntime(userId)
	if err != nil {
		return nil, err
	}
	if runtime == nil || !runtime.IsPostpaid() {
		return nil, nil
	}
	return runtime, nil
}

// ApplyEnterpriseCreditAdjustment 写入一笔旁路/人工调整。返回 applied=false
// 表示业务键已存在（重复投递），调用方应视为成功。
func ApplyEnterpriseCreditAdjustment(runtime *model.EnterpriseRuntime, amount int64, reason string, businessKey string, modelName string) (bool, error) {
	if runtime == nil || amount == 0 || businessKey == "" {
		return false, nil
	}
	adjustment := &model.EnterpriseCreditAdjustment{
		BusinessKey:  businessKey,
		EnterpriseId: runtime.EnterpriseId,
		BucketNo:     model.BucketNoForRequest(businessKey),
		Day:          model.EnterpriseDay(common.GetTimestamp(), runtime.TimeZone),
		ModelName:    modelName,
		Amount:       amount,
		Reason:       reason,
	}
	return model.AdjustEnterpriseCredit(adjustment, reason != model.EnterpriseAdjustReasonCrashRepair)
}

// AdjustEnterpriseCreditForRelay 在无 BillingSession 的结算点把额度记入授信。
// 返回 handled=false 表示该用户不是后付企业，调用方继续走钱包分支。
//
// 会话已经确定资金来源（relayInfo.EnterpriseId > 0）时优先用它，避免请求中途
// 切换模式把同一笔用量记到另一个账户；运行态只用来补时区与挂起判定。
func AdjustEnterpriseCreditForRelay(relayInfo *relaycommon.RelayInfo, quota int, reason string, businessKey string) (handled bool, err error) {
	if relayInfo == nil || quota == 0 {
		return false, nil
	}
	runtime, runtimeErr := ResolvePostpaidEnterprise(relayInfo.UserId)
	enterpriseId := relayInfo.EnterpriseId
	timeZone := ""
	if runtimeErr == nil && runtime != nil {
		enterpriseId = runtime.EnterpriseId
		timeZone = runtime.TimeZone
		// 已挂起企业的在途用量仍必须收敛：结算只改余额，不参与准入。
	} else if runtimeErr != nil {
		common.SysError(common.LogText("failed to resolve enterprise runtime for user %d: %s", relayInfo.UserId, runtimeErr.Error()))
	}
	if enterpriseId <= 0 {
		return false, runtimeErr
	}

	adjustment := &model.EnterpriseCreditAdjustment{
		BusinessKey:  businessKey,
		EnterpriseId: enterpriseId,
		BucketNo:     model.BucketNoForRequest(businessKey),
		Day:          model.EnterpriseDay(common.GetTimestamp(), timeZone),
		ModelName:    relayInfo.GetBillingModelName(),
		Amount:       int64(quota),
		Reason:       reason,
	}
	_, err = model.AdjustEnterpriseCredit(adjustment, reason != model.EnterpriseAdjustReasonCrashRepair)
	return true, err
}
