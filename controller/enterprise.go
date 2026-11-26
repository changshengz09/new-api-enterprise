package controller

import (
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------------------
// 企业管理（AdminAuth）
// ---------------------------------------------------------------------------

type enterpriseRequest struct {
	UserId             int    `json:"user_id"`
	Name               string `json:"name"`
	Code               string `json:"code"`
	DiscountPermille   int    `json:"discount_permille"`
	SettlementDay      int    `json:"settlement_day"`
	PaymentTermsMonths int    `json:"payment_terms_months"`
	TimeZone           string `json:"time_zone"`
	InvoiceTitle       string `json:"invoice_title"`
	TaxNo              string `json:"tax_no"`
	MaxRequestQuota    int64  `json:"max_request_quota"`
	HardStopQuota      int64  `json:"hard_stop_quota"`
	CreditLimit        int64  `json:"credit_limit"`
	Status             int    `json:"status"`
	Mode               string `json:"mode"`
}

func (req enterpriseRequest) toInput() service.EnterpriseInput {
	return service.EnterpriseInput{
		UserId:             req.UserId,
		Name:               req.Name,
		Code:               req.Code,
		DiscountPermille:   req.DiscountPermille,
		SettlementDay:      req.SettlementDay,
		PaymentTermsMonths: req.PaymentTermsMonths,
		TimeZone:           req.TimeZone,
		InvoiceTitle:       req.InvoiceTitle,
		TaxNo:              req.TaxNo,
		MaxRequestQuota:    req.MaxRequestQuota,
		HardStopQuota:      req.HardStopQuota,
	}
}

// rejectPostpaidPrepaidPurchase 在服务端拒绝后付企业主账号的充值/套餐入口，
// 避免资金进错账户（前端隐藏不能替代服务端校验）。
func rejectPostpaidPrepaidPurchase(c *gin.Context) bool {
	blocked, err := service.PostpaidEnterpriseBlocksPrepaidPurchase(c.GetInt("id"))
	if err != nil {
		return false
	}
	if blocked {
		common.ApiErrorT(c, "Postpaid enterprise accounts cannot top up the wallet or purchase subscription plans")
		return true
	}
	return false
}

func recordEnterpriseOperateLog(c *gin.Context, action string, params map[string]any) {
	model.RecordOperationAuditLog(c.GetInt("id"), c.GetInt("role"), action, c.ClientIP(), action, params, auditOperatorInfo(c), nil, c)
}

// enterpriseOwnerBrief 是企业列表/详情展示用的主账号摘要，仅用于展示。
type enterpriseOwnerBrief struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

func enterpriseOwnerBriefOf(users map[int]*model.User, userId int) *enterpriseOwnerBrief {
	user, ok := users[userId]
	if !ok || user == nil {
		return nil
	}
	return &enterpriseOwnerBrief{Id: user.Id, Username: user.Username, DisplayName: user.DisplayName}
}

func enterpriseListDTO(enterprise *model.Enterprise, used int64, owner *enterpriseOwnerBrief) gin.H {
	return gin.H{
		"enterprise":         enterprise,
		"owner":              owner,
		"credit_used":        used,
		"available_quota":    service.EnterpriseAvailableQuota(enterprise, used),
		"usage_rate":         service.EnterpriseUsageRate(used, enterprise.BilledUnpaid, enterprise.CreditLimit),
		"current_period_day": service.CurrentEnterpriseDay(enterprise),
	}
}

// GetEnterpriseOwnerCandidates 返回可作为企业主账号的用户，已绑定企业的用户
// 由前端标注并禁用，服务端创建时仍会再次校验归属唯一性。
func GetEnterpriseOwnerCandidates(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	candidates, err := model.SearchEnterpriseOwnerCandidates(c.Query("keyword"), limit)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, gin.H{"items": candidates})
}

// GetEnterpriseOptions 返回企业选择器的候选项，只查单表，不做额度聚合。
func GetEnterpriseOptions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	options, err := model.SearchEnterpriseOptions(c.Query("keyword"), limit)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, gin.H{"items": options})
}

func GetEnterprises(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	minUsage, _ := strconv.Atoi(c.Query("min_usage"))
	maxUsage, _ := strconv.Atoi(c.Query("max_usage"))
	status, _ := strconv.Atoi(c.Query("status"))
	filter := model.EnterpriseFilter{
		Keyword:         c.Query("keyword"),
		BillingMode:     c.Query("billing_mode"),
		Status:          status,
		MinUsagePercent: minUsage,
		MaxUsagePercent: maxUsage,
		Offset:          pageInfo.GetStartIdx(),
		Limit:           pageInfo.GetPageSize(),
	}
	enterprises, total, err := model.ListEnterprises(filter)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	ownerIds := make([]int, 0, len(enterprises))
	for _, enterprise := range enterprises {
		ownerIds = append(ownerIds, enterprise.UserId)
	}
	owners, err := model.GetUsersByIds(ownerIds)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	items := make([]gin.H, 0, len(enterprises))
	for _, enterprise := range enterprises {
		// 列表页读快照，避免逐行聚合 32 个桶；详情页才用权威值。
		items = append(items, enterpriseListDTO(enterprise, enterprise.CreditUsedSnapshot, enterpriseOwnerBriefOf(owners, enterprise.UserId)))
	}
	stats, err := service.GetEnterpriseDashboardStats()
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, gin.H{"page": pageInfo, "stats": stats})
}

func CreateEnterprise(c *gin.Context) {
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := service.CreateEnterprise(req.toInput())
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	if req.CreditLimit > 0 {
		enterprise, err = service.SetEnterpriseCreditLimit(enterprise.Id, req.CreditLimit)
		if err != nil {
			common.ApiErrorT(c, err.Error())
			return
		}
	}
	recordEnterpriseOperateLog(c, "enterprise.create", map[string]any{
		"id": enterprise.Id, "name": enterprise.Name, "code": enterprise.Code, "user_id": enterprise.UserId,
	})
	common.ApiSuccess(c, enterprise)
}

func GetEnterprise(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	used, err := model.SumEnterpriseCreditUsed(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	holds, err := model.SumEnterpriseHolds(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	owners, err := model.GetUsersByIds([]int{enterprise.UserId})
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	common.ApiSuccess(c, gin.H{
		"enterprise":      enterprise,
		"owner":           enterpriseOwnerBriefOf(owners, enterprise.UserId),
		"credit_used":     used,
		"credit_holds":    holds,
		"available_quota": service.EnterpriseAvailableQuota(enterprise, used),
		"usage_rate":      service.EnterpriseUsageRate(used, enterprise.BilledUnpaid, enterprise.CreditLimit),
	})
}

func UpdateEnterprise(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := service.UpdateEnterprise(id, req.toInput())
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.update", map[string]any{
		"id": enterprise.Id, "name": enterprise.Name, "code": enterprise.Code,
		"discount_permille": enterprise.DiscountPermille, "settlement_day": enterprise.SettlementDay,
	})
	common.ApiSuccess(c, enterprise)
}

func UpdateEnterpriseCredit(c *gin.Context) {
	if c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root can perform this operation")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.CreditLimit < 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := service.SetEnterpriseCreditLimit(id, req.CreditLimit)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.credit_update", map[string]any{
		"id": enterprise.Id, "credit_limit": enterprise.CreditLimit,
	})
	common.ApiSuccess(c, enterprise)
}

func UpdateEnterpriseMode(c *gin.Context) {
	if c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root can perform this operation")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := service.SwitchEnterpriseBillingMode(id, req.Mode)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.mode_switch", map[string]any{
		"id": enterprise.Id, "billing_mode": enterprise.BillingMode,
	})
	common.ApiSuccess(c, enterprise)
}

func UpdateEnterpriseStatus(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := service.SetEnterpriseStatus(id, req.Status)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.status_update", map[string]any{
		"id": enterprise.Id, "status": enterprise.Status,
	})
	common.ApiSuccess(c, enterprise)
}

func GetEnterpriseUsage(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	startDay, endDay := enterpriseUsageRange(c, enterprise)
	byModel, err := model.ListEnterpriseUsageByModel(id, startDay, endDay)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	byDay, err := model.ListEnterpriseUsageByDay(id, startDay, endDay)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, gin.H{
		"start_day": startDay,
		"end_day":   endDay,
		"by_model":  byModel,
		"by_day":    byDay,
	})
}

func GetEnterpriseReconcile(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	enterprise, err := model.GetEnterpriseById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	startDay, endDay := enterpriseUsageRange(c, enterprise)
	report, err := service.BuildEnterpriseReconcileReport(id, startDay, endDay)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, report)
}

func RepairEnterpriseCredit(c *gin.Context) {
	if c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root can perform this operation")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	repaired, err := service.RepairEnterpriseCreditCrash(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.credit_repair", map[string]any{"id": id, "quota": repaired})
	common.ApiSuccess(c, gin.H{"repaired_quota": repaired})
}

// enterpriseUsageRange 解析 start_day/end_day，缺省为当前账期。
func enterpriseUsageRange(c *gin.Context, enterprise *model.Enterprise) (int, int) {
	if start, err := strconv.Atoi(c.Query("start_day")); err == nil && start > 0 {
		if end, err := strconv.Atoi(c.Query("end_day")); err == nil && end > start {
			return start, end
		}
	}
	periodStart, periodEnd := model.EnterprisePeriodStart(time.Now(), enterprise.SettlementDay, enterprise.TimeZone)
	return model.EnterpriseDay(periodStart.Unix(), enterprise.TimeZone), model.EnterpriseDay(periodEnd.Unix(), enterprise.TimeZone)
}
