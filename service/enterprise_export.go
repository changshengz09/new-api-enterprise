package service

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// ExportEnterpriseStatementXLSX 生成账单的 xlsx（概览 / 按模型明细 / 回款记录）。
func ExportEnterpriseStatementXLSX(statementId int) ([]byte, error) {
	detail, err := GetEnterpriseStatementDetail(statementId)
	if err != nil {
		return nil, err
	}
	statement := detail.Statement
	enterprise, err := model.GetEnterpriseById(statement.EnterpriseId)
	if err != nil {
		return nil, err
	}

	file := excelize.NewFile()
	defer file.Close()

	const overviewSheet = "账单概览"
	if err := file.SetSheetName("Sheet1", overviewSheet); err != nil {
		return nil, err
	}
	// 账单金额本身以基准币分记账，导出直接按账单币种输出；ExchangeRate 只作为
	// 美元价目表的参考汇率快照，不参与金额换算。
	currencyLabel := strings.TrimSpace(statement.Currency)
	if currencyLabel == "" {
		currencyLabel = operation_setting.GetBaseCurrency()
	}
	overview := [][2]any{
		{"账单号", statement.StatementNo},
		{"企业名称", enterprise.Name},
		{"企业编码", enterprise.Code},
		{"账期", fmt.Sprintf("%d - %d", statement.PeriodStartDay, statement.PeriodEndDay)},
		{"状态", statement.Status},
		{"账本币种", statement.Currency},
		{"展示币种", currencyLabel},
	}
	if statement.ExchangeRate > 0 && statement.ExchangeRate != 1 {
		overview = append(overview, [2]any{
			"参考汇率",
			fmt.Sprintf("1 USD = %s %s", decimal.NewFromFloat(statement.ExchangeRate).StringFixed(4), currencyLabel),
		})
	}
	if statement.RoundingQuota != 0 {
		overview = append(overview, [2]any{
			"尾差（抹零/进位）",
			billingRoundingAmount(statement.RoundingQuota, statement.QuotaPerUnit),
		})
	}
	overview = append(overview,
		[2]any{"账期额度", statement.TotalQuota},
		[2]any{"应付金额", billingDisplayAmount(statement.TotalAmountCents)},
		[2]any{"已付金额", billingDisplayAmount(statement.PaidAmountCents)},
		[2]any{"预收抵扣额度", statement.PrepaidAppliedQuota},
		[2]any{"请求数", statement.RequestCount},
		[2]any{"出账时间", statement.IssuedAt},
		[2]any{"到期时间", statement.DueAt},
	)
	for i, row := range overview {
		cellA, _ := excelize.CoordinatesToCellName(1, i+1)
		cellB, _ := excelize.CoordinatesToCellName(2, i+1)
		_ = file.SetCellValue(overviewSheet, cellA, row[0])
		_ = file.SetCellValue(overviewSheet, cellB, row[1])
	}
	_ = file.SetColWidth(overviewSheet, "A", "A", 18)
	_ = file.SetColWidth(overviewSheet, "B", "B", 32)

	const itemSheet = "按模型明细"
	if _, err := file.NewSheet(itemSheet); err != nil {
		return nil, err
	}
	itemHeader := []string{"模型", "请求数", "Prompt Tokens", "Completion Tokens", "折后额度", "折前额度", "调整额度", fmt.Sprintf("金额（%s）", currencyLabel), fmt.Sprintf("折前金额（%s）", currencyLabel)}
	for i, title := range itemHeader {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = file.SetCellValue(itemSheet, cell, title)
	}
	for rowIndex, item := range detail.Items {
		values := []any{
			item.ModelName, item.RequestCount, item.PromptTokens, item.CompletionTokens,
			item.Quota, item.BaseQuota, item.AdjustQuota,
			billingDisplayAmount(item.AmountCents), billingDisplayAmount(item.BaseAmountCents),
		}
		for columnIndex, value := range values {
			cell, _ := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+2)
			_ = file.SetCellValue(itemSheet, cell, value)
		}
	}

	const paymentSheet = "回款记录"
	if _, err := file.NewSheet(paymentSheet); err != nil {
		return nil, err
	}
	paymentHeader := []string{"时间", "方式", fmt.Sprintf("金额（%s）", currencyLabel), "折合额度", "流水号", "备注"}
	for i, title := range paymentHeader {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = file.SetCellValue(paymentSheet, cell, title)
	}
	for rowIndex, payment := range detail.Payments {
		values := []any{
			payment.PaidAt, payment.Method, billingDisplayAmount(payment.AmountCents),
			payment.QuotaAmount, payment.ReferenceNo, payment.Remark,
		}
		for columnIndex, value := range values {
			cell, _ := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+2)
			_ = file.SetCellValue(paymentSheet, cell, value)
		}
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// billingDisplayAmount 把账单的基准币分金额格式化为两位小数。账单金额已经是
// 基准币口径，不能再乘展示汇率。
func billingDisplayAmount(cents int64) string {
	return decimal.NewFromInt(cents).
		Div(decimal.NewFromInt(100)).
		StringFixed(2)
}

// billingRoundingAmount 把尾差额度格式化为四位小数：正数为抹零让利，负数为进位多收。
func billingRoundingAmount(quota int64, quotaPerUnit float64) string {
	if quota == 0 || quotaPerUnit <= 0 {
		return "0.0000"
	}
	return decimal.NewFromInt(quota).
		Div(decimal.NewFromFloat(quotaPerUnit)).
		StringFixed(4)
}
