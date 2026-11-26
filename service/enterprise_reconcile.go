package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// ---------------------------------------------------------------------------
// 企业授信核对
//
// 日级：daily 对 logs，只出差异报告，不自动补账、不阻断出账。
// 桶级：全生命周期恒等式，只有它阻断 issue。
//   SUM(buckets) = SUM(daily.quota + daily.adjust_quota) + SUM(holds) + 未 flush
//                  - SUM(未作废账单.total_quota)
// 作废会把 total_quota 回补到桶，因此已作废账单不参与扣减；多加一次会把作废用量重复计入。
// ---------------------------------------------------------------------------

type EnterpriseReconcileDay struct {
	Day        int   `json:"day"`
	DailyQuota int64 `json:"daily_quota"`
	LogQuota   int64 `json:"log_quota"`
	Diff       int64 `json:"diff"`
}

type EnterpriseReconcileReport struct {
	EnterpriseId   int                      `json:"enterprise_id"`
	PeriodStartDay int                      `json:"period_start_day"`
	PeriodEndDay   int                      `json:"period_end_day"`
	LogAvailable   bool                     `json:"log_available"`
	Days           []EnterpriseReconcileDay `json:"days"`
	TotalDaily     int64                    `json:"total_daily"`
	TotalLog       int64                    `json:"total_log"`
	TotalDiff      int64                    `json:"total_diff"`
	BucketActual   int64                    `json:"bucket_actual"`
	BucketExpected int64                    `json:"bucket_expected"`
	BucketDiff     int64                    `json:"bucket_diff"`
	BucketOK       bool                     `json:"bucket_ok"`
}

func BuildEnterpriseReconcileReport(enterpriseId int, startDay int, endDay int) (*EnterpriseReconcileReport, error) {
	enterprise, err := model.GetEnterpriseById(enterpriseId)
	if err != nil {
		return nil, err
	}
	report := &EnterpriseReconcileReport{
		EnterpriseId:   enterpriseId,
		PeriodStartDay: startDay,
		PeriodEndDay:   endDay,
		LogAvailable:   common.LogConsumeEnabled,
	}

	dailyRows, err := model.ListEnterpriseDailyRows(enterpriseId, startDay, endDay)
	if err != nil {
		return nil, err
	}
	dailyByDay := make(map[int]int64, len(dailyRows))
	for _, row := range dailyRows {
		dailyByDay[row.Day] += row.Quota + row.AdjustQuota
	}

	for day := startDay; day > 0 && day < endDay; {
		startAt, endAt := model.EnterpriseDayRange(day, enterprise.TimeZone)
		nextDay := model.EnterpriseDay(endAt, enterprise.TimeZone)
		item := EnterpriseReconcileDay{Day: day, DailyQuota: dailyByDay[day]}
		if report.LogAvailable {
			logQuota, logErr := model.SumEnterpriseLogQuota(enterprise.UserId, startAt, endAt)
			if logErr != nil {
				// 日志查询失败不阻断账单，但要在报告里明确标注。
				report.LogAvailable = false
				common.SysError(common.LogText("failed to query enterprise log usage (enterprise=%d, day=%d): %s", enterpriseId, day, logErr.Error()))
			} else {
				item.LogQuota = logQuota
				item.Diff = item.DailyQuota - logQuota
			}
		}
		report.Days = append(report.Days, item)
		report.TotalDaily += item.DailyQuota
		report.TotalLog += item.LogQuota
		report.TotalDiff += item.Diff
		if nextDay <= day {
			break
		}
		day = nextDay
	}

	actual, expected, diff, err := CheckEnterpriseCreditIdentity(enterpriseId)
	if err != nil {
		return nil, err
	}
	report.BucketActual = actual
	report.BucketExpected = expected
	report.BucketDiff = diff
	report.BucketOK = diff == 0
	return report, nil
}

// CheckEnterpriseCreditIdentity 在写入静止的边界上校验桶级恒等式。
// 事务内做 SUM 只能看到 MVCC 快照，因此必须在事务之外调用。
func CheckEnterpriseCreditIdentity(enterpriseId int) (actual int64, expected int64, diff int64, err error) {
	actual, err = model.SumEnterpriseCreditUsed(enterpriseId)
	if err != nil {
		return 0, 0, 0, err
	}
	quota, _, adjust, _, err := model.SumEnterpriseDaily(enterpriseId, 0, 99999999)
	if err != nil {
		return 0, 0, 0, err
	}
	holds, err := model.SumEnterpriseHolds(enterpriseId)
	if err != nil {
		return 0, 0, 0, err
	}
	issued, err := model.SumIssuedStatementQuota(enterpriseId)
	if err != nil {
		return 0, 0, 0, err
	}
	expected = quota + adjust + holds + PendingEnterpriseDailyQuota(enterpriseId) - issued
	return actual, expected, actual - expected, nil
}

// RepairEnterpriseCreditCrash 把「桶已扣、daily 少记」的差额补进日汇总。
// 只处理桶大于账面的方向；桶小于账面说明有其它写路径，需要人工核查。
func RepairEnterpriseCreditCrash(enterpriseId int) (int64, error) {
	actual, expected, diff, err := CheckEnterpriseCreditIdentity(enterpriseId)
	if err != nil {
		return 0, err
	}
	if diff == 0 {
		return 0, nil
	}
	if diff < 0 {
		return 0, fmt.Errorf("enterprise credit bucket is lower than the ledger by %d quota, manual review required", -diff)
	}
	_ = actual
	_ = expected
	enterprise, err := model.GetEnterpriseById(enterpriseId)
	if err != nil {
		return 0, err
	}
	adjustment := &model.EnterpriseCreditAdjustment{
		BusinessKey:  fmt.Sprintf("crash_repair:%d:%d", enterpriseId, common.GetTimestamp()),
		EnterpriseId: enterpriseId,
		BucketNo:     model.BucketNoForRequest(fmt.Sprintf("crash_repair:%d", enterpriseId)),
		Day:          model.EnterpriseDay(common.GetTimestamp(), enterprise.TimeZone),
		Amount:       diff,
		Reason:       model.EnterpriseAdjustReasonCrashRepair,
		Remark:       "bucket exceeds ledger; daily increment was lost",
	}
	if _, err := model.AdjustEnterpriseCredit(adjustment, false); err != nil {
		return 0, err
	}
	return diff, nil
}

// PatrolEnterpriseHolds 处理超期未收敛的在途预扣。
// 有日志：按日志额度修正桶并补记日汇总；无日志：整笔回补。
func PatrolEnterpriseHolds(olderThan time.Duration) (int, error) {
	before := common.GetTimestamp() - int64(olderThan.Seconds())
	holds, err := model.ListStaleEnterpriseHolds(before, 500)
	if err != nil {
		return 0, err
	}
	handled := 0
	for i := range holds {
		hold := &holds[i]
		quota, modelName, createdAt, found, logErr := model.GetEnterpriseRequestLogUsage(hold.RequestId)
		if logErr != nil {
			common.SysError(common.LogText("failed to inspect enterprise hold log (request=%s): %s", hold.RequestId, logErr.Error()))
			continue
		}
		if found {
			enterprise, entErr := model.GetEnterpriseById(hold.EnterpriseId)
			if entErr != nil {
				continue
			}
			day := model.EnterpriseDay(createdAt, enterprise.TimeZone)
			if err := model.SettleEnterpriseCreditFromLog(hold, quota, day, modelName); err != nil {
				common.SysError(common.LogText("failed to repair enterprise hold (request=%s): %s", hold.RequestId, err.Error()))
				continue
			}
		} else if err := model.RefundEnterpriseCredit(hold.RequestId); err != nil {
			common.SysError(common.LogText("failed to refund stale enterprise hold (request=%s): %s", hold.RequestId, err.Error()))
			continue
		}
		handled++
	}
	return handled, nil
}

// RefreshEnterpriseCreditAlert 刷新列表快照并推进告警档位。
// 档位条件更新保证多节点只有一个节点发出通知。
func RefreshEnterpriseCreditAlert(enterpriseId int) {
	enterprise, err := model.GetEnterpriseById(enterpriseId)
	if err != nil {
		return
	}
	used, err := model.SumEnterpriseCreditUsed(enterpriseId)
	if err != nil {
		return
	}
	if err := model.SyncEnterpriseCreditSnapshot(enterpriseId, used); err != nil {
		common.SysError(common.LogText("failed to refresh enterprise credit snapshot (enterprise=%d): %s", enterpriseId, err.Error()))
	}

	level := 0
	if enterprise.CreditLimit > 0 {
		occupied := used + enterprise.BilledUnpaid
		switch {
		case occupied*100 >= enterprise.CreditLimit*150:
			level = 3
		case occupied*100 >= enterprise.CreditLimit*100:
			level = 2
		case occupied*100 >= enterprise.CreditLimit*80:
			level = 1
		}
	}
	if level == enterprise.AlertLevel {
		return
	}
	if level < enterprise.AlertLevel {
		// 回款或调额导致占用下降，允许降档后再次升档告警。
		_ = model.UpdateEnterprise(enterpriseId, map[string]any{"alert_level": level})
		model.InvalidateEnterpriseRuntime(enterprise.UserId)
		return
	}
	advanced, err := model.AdvanceEnterpriseAlertLevel(enterpriseId, level)
	if err != nil || !advanced {
		return
	}
	model.InvalidateEnterpriseRuntime(enterprise.UserId)
	notifyEnterpriseCreditAlert(enterprise, used, level)
}

func notifyEnterpriseCreditAlert(enterprise *model.Enterprise, used int64, level int) {
	user, err := model.GetUserById(enterprise.UserId, false)
	if err != nil || user == nil {
		return
	}
	userSetting, err := model.GetUserSetting(enterprise.UserId, false)
	if err != nil {
		return
	}
	percent := 0
	if enterprise.CreditLimit > 0 {
		percent = int(float64(used+enterprise.BilledUnpaid) / float64(enterprise.CreditLimit) * 100)
	}
	title := fmt.Sprintf("Enterprise credit usage reached %d%%", percent)
	content := fmt.Sprintf(
		"Enterprise %s has used %d quota of its %d credit limit (billed unpaid %d). This is an alert only; requests are still accepted.",
		enterprise.Name, used, enterprise.CreditLimit, enterprise.BilledUnpaid,
	)
	notify := dto.NewNotify(dto.NotifyTypeQuotaExceed, title, content, []any{percent})
	if err := NotifyUser(user.Id, user.Email, userSetting, notify); err != nil {
		common.SysError(common.LogText("failed to send enterprise credit alert (enterprise=%d): %s", enterprise.Id, err.Error()))
	}
}

var ErrEnterpriseReconcileFailed = errors.New("enterprise credit reconciliation failed")
