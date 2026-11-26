package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// ---------------------------------------------------------------------------
// 企业账单（AdminAuth）
// ---------------------------------------------------------------------------

type enterpriseBillRequest struct {
	EnterpriseId int    `json:"enterprise_id"`
	PeriodMonth  string `json:"period_month"`
	PeriodStart  int64  `json:"period_start"`
	PeriodEnd    int64  `json:"period_end"`
}

func ListEnterpriseBills(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	enterpriseId, _ := strconv.Atoi(c.Query("enterprise_id"))
	filter := model.BillingStatementFilter{
		EnterpriseId: enterpriseId,
		Status:       c.Query("status"),
		Keyword:      c.Query("keyword"),
		Offset:       pageInfo.GetStartIdx(),
		Limit:        pageInfo.GetPageSize(),
	}
	statements, total, err := model.ListBillingStatements(filter)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	if err := model.AttachBillingStatementEnterprises(statements); err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	model.AttachBillingStatementAmounts(statements)
	summary, err := model.SumBillingStatements()
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(statements)
	common.ApiSuccess(c, gin.H{"page": pageInfo, "summary": summary})
}

func CreateEnterpriseBillDraft(c *gin.Context) {
	var req enterpriseBillRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.EnterpriseId <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	enterprise, err := model.GetEnterpriseById(req.EnterpriseId)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	now := time.Now()
	var periodStart, periodEnd time.Time
	switch {
	case req.PeriodMonth != "":
		month, parseErr := time.Parse("2006-01", req.PeriodMonth)
		if parseErr != nil {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		periodStart, periodEnd = model.EnterpriseCalendarMonthRange(month.Year(), month.Month(), enterprise.TimeZone)
		currentMonthStart, _ := model.EnterprisePeriodStart(now, 1, enterprise.TimeZone)
		if periodStart.After(currentMonthStart) {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
	case req.PeriodStart > 0 && req.PeriodEnd > 0:
		periodStart, periodEnd = time.Unix(req.PeriodStart, 0), time.Unix(req.PeriodEnd, 0)
	default:
		periodStart, periodEnd = model.EnterprisePeriodStart(now, enterprise.SettlementDay, enterprise.TimeZone)
	}
	statement, err := service.GenerateEnterpriseStatementDraft(req.EnterpriseId, periodStart, periodEnd)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.bill_draft", map[string]any{
		"id": statement.Id, "statement_no": statement.StatementNo, "enterprise_id": statement.EnterpriseId,
	})
	common.ApiSuccess(c, statement)
}

func GetEnterpriseBill(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	detail, err := service.GetEnterpriseStatementDetail(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, detail)
}

func IssueEnterpriseBill(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	if err := service.IssueEnterpriseStatement(id); err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.bill_issue", map[string]any{"id": id})
	detail, err := service.GetEnterpriseStatementDetail(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	common.ApiSuccess(c, detail.Statement)
}

func VoidEnterpriseBill(c *gin.Context) {
	if c.GetInt("role") < common.RoleRootUser {
		common.ApiErrorT(c, "Only root can perform this operation")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Reason == "" {
		common.ApiErrorT(c, "Void reason is required")
		return
	}
	if err := service.VoidEnterpriseStatement(id, req.Reason); err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.bill_void", map[string]any{"id": id, "reason": req.Reason})
	statement, err := model.GetBillingStatementById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	model.AttachBillingStatementAmounts([]*model.BillingStatement{statement})
	common.ApiSuccess(c, statement)
}

func DeleteEnterpriseBill(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	statement, err := service.DeleteEnterpriseStatement(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.bill_delete", map[string]any{
		"id": statement.Id, "statement_no": statement.StatementNo, "enterprise_id": statement.EnterpriseId,
	})
	common.ApiSuccess(c, statement)
}

func RegisterEnterpriseBillPayment(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var req service.OfflinePaymentInput
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	payment, err := service.RegisterEnterpriseStatementPayment(id, req, c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	recordEnterpriseOperateLog(c, "enterprise.bill_payment", map[string]any{
		"id": id, "payment_id": payment.Id, "amount_cents": payment.AmountCents, "method": payment.Method,
	})
	common.ApiSuccess(c, payment)
}

func ExportEnterpriseBill(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	statement, err := model.GetBillingStatementById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	writeEnterpriseStatementXLSX(c, statement)
}

func writeEnterpriseStatementXLSX(c *gin.Context, statement *model.BillingStatement) {
	data, err := service.ExportEnterpriseStatementXLSX(statement.Id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s.xlsx", statement.StatementNo))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

// ---------------------------------------------------------------------------
// 自助端（UserAuth）
// ---------------------------------------------------------------------------

func GetEnterpriseSelf(c *gin.Context) {
	summary, err := service.GetEnterpriseSelfSummary(c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	used := summary.CreditUsed
	summary.Enterprise.CreditUsedSnapshot = used
	common.ApiSuccess(c, summary)
}

func GetEnterpriseSelfUsage(c *gin.Context) {
	enterprise, err := model.GetEnterpriseByUserId(c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	startDay, endDay := enterpriseUsageRange(c, enterprise)
	byModel, err := model.ListEnterpriseUsageByModel(enterprise.Id, startDay, endDay)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	byDay, err := model.ListEnterpriseUsageByDay(enterprise.Id, startDay, endDay)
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

func ListEnterpriseSelfBills(c *gin.Context) {
	enterprise, err := model.GetEnterpriseByUserId(c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	pageInfo := common.GetPageQuery(c)
	statements, total, err := model.ListBillingStatements(model.BillingStatementFilter{
		EnterpriseId: enterprise.Id,
		Offset:       pageInfo.GetStartIdx(),
		Limit:        pageInfo.GetPageSize(),
	})
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	model.AttachBillingStatementAmounts(statements)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(statements)
	common.ApiSuccess(c, pageInfo)
}

func GetEnterpriseSelfBill(c *gin.Context) {
	enterprise, err := model.GetEnterpriseByUserId(c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	detail, err := service.GetEnterpriseStatementDetail(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	// 服务端强制归属校验，不接受客户端传企业 id。
	if detail.Statement.EnterpriseId != enterprise.Id {
		common.ApiErrorT(c, "Billing statement not found")
		return
	}
	common.ApiSuccess(c, detail)
}

func ExportEnterpriseSelfBill(c *gin.Context) {
	enterprise, err := model.GetEnterpriseByUserId(c.GetInt("id"))
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	statement, err := model.GetBillingStatementById(id)
	if err != nil {
		common.ApiErrorT(c, err.Error())
		return
	}
	// 服务端强制归属校验，不接受客户端传企业 id。
	if statement.EnterpriseId != enterprise.Id {
		common.ApiErrorT(c, "Billing statement not found")
		return
	}
	writeEnterpriseStatementXLSX(c, statement)
}
