package service

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createWalletUser(t *testing.T, userId int, quota int) {
	t.Helper()
	require.NoError(t, model.DB.Create(&model.User{
		Id:       userId,
		Username: "enterprise-wallet-" + time.Now().Format("150405.000000"),
		Password: "placeholder",
		Quota:    quota,
		AffCode:  "wallet" + time.Now().Format("150405.000000"),
	}).Error)
}

func readWalletQuota(t *testing.T, userId int) int {
	t.Helper()
	var quota int
	require.NoError(t, model.DB.Model(&model.User{}).Where("id = ?", userId).
		Select("quota").Scan(&quota).Error)
	return quota
}

func TestRelayBypassSettlementIsIdempotentAndKeepsWallet(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9201, model.EnterpriseBillingModePostpaid, 1000)
	createWalletUser(t, 9201, 5000)
	runtime := requireEnterpriseRuntime(t, 9201)

	relayInfo := &relaycommon.RelayInfo{
		UserId:          9201,
		RequestId:       "req-bypass",
		BillingSource:   BillingSourceCredit,
		EnterpriseId:    enterprise.Id,
		IsPlayground:    true, // 跳过令牌额度，专注资金来源
		OriginModelName: "gpt-test",
	}
	result, err := postConsumeQuotaWithResult(relayInfo, 100, 0, false)
	require.NoError(t, err)
	assert.True(t, result.FundingApplied)

	// 同一业务键重复投递（重试/重放）只生效一次。
	_, err = postConsumeQuotaWithResult(relayInfo, 100, 0, false)
	require.NoError(t, err)

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 100, used)
	assert.Equal(t, 5000, readWalletQuota(t, 9201), "postpaid settlement must not touch the wallet")
	_ = runtime
}

func TestTaskAdjustFundingUsesCreditAndKeepsWallet(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9202, model.EnterpriseBillingModePostpaid, 1000)
	createWalletUser(t, 9202, 5000)
	require.NotNil(t, requireEnterpriseRuntime(t, 9202))

	task := &model.Task{
		TaskID: "task-bypass",
		UserId: 9202,
		PrivateData: model.TaskPrivateData{
			BillingSource: BillingSourceCredit,
			EnterpriseId:  enterprise.Id,
		},
		Properties: model.Properties{OriginModelName: "gpt-test"},
	}
	require.NoError(t, taskAdjustFunding(task, 100))
	// 同一差额重放只生效一次。
	require.NoError(t, taskAdjustFunding(task, 100))
	require.NoError(t, taskAdjustFunding(task, -40))

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 60, used)
	assert.Equal(t, 5000, readWalletQuota(t, 9202))
}

func TestRealtimeBusinessKeysAreDistinct(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9203, model.EnterpriseBillingModePostpaid, 1000)
	require.NotNil(t, requireEnterpriseRuntime(t, 9203))

	relayInfo := &relaycommon.RelayInfo{UserId: 9203, RequestId: "req-realtime", EnterpriseId: enterprise.Id}
	// 每个 Realtime 响应一个业务键：序号不同即两笔，相同则幂等。
	for _, key := range []string{"realtime:req-realtime:1", "realtime:req-realtime:2", "realtime:req-realtime:2"} {
		handled, err := AdjustEnterpriseCreditForRelay(relayInfo, 30, model.EnterpriseAdjustReasonRealtime, key)
		require.NoError(t, err)
		require.True(t, handled)
	}
	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 60, used)
}

func TestDailyReconcileReportDetectsMissingLog(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9204, model.EnterpriseBillingModePostpaid, 1000)
	runtime := requireEnterpriseRuntime(t, 9204)

	relayInfo := &relaycommon.RelayInfo{UserId: 9204, RequestId: "req-reconcile"}
	funding := NewCreditFunding(relayInfo, runtime, "gpt-test")
	require.NoError(t, funding.PreConsume(100))
	require.NoError(t, funding.Settle(0))
	FlushEnterpriseDaily()

	now := common.GetTimestamp()
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		UserId:    9204,
		CreatedAt: now,
		Type:      model.LogTypeConsume,
		ModelName: "gpt-test",
		Quota:     60,
	}).Error)

	day := model.EnterpriseDay(now, enterprise.TimeZone)
	report, err := BuildEnterpriseReconcileReport(enterprise.Id, day, day+1)
	require.NoError(t, err)
	require.True(t, report.LogAvailable)
	assert.EqualValues(t, 100, report.TotalDaily)
	assert.EqualValues(t, 60, report.TotalLog)
	assert.EqualValues(t, 40, report.TotalDiff)
	assert.True(t, report.BucketOK, "daily-level differences must not block issuing")
}

func TestPatrolEnterpriseHoldsRepairsFromLog(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9205, model.EnterpriseBillingModePostpaid, 1000)
	require.NotNil(t, requireEnterpriseRuntime(t, 9205))

	relayInfo := &relaycommon.RelayInfo{UserId: 9205, RequestId: "req-patrol"}
	funding := NewCreditFunding(relayInfo, requireEnterpriseRuntime(t, 9205), "gpt-test")
	require.NoError(t, funding.PreConsume(100))

	now := common.GetTimestamp()
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		UserId:    9205,
		CreatedAt: now,
		Type:      model.LogTypeConsume,
		ModelName: "gpt-test",
		Quota:     80,
		RequestId: "req-patrol",
	}).Error)

	patched, err := PatrolEnterpriseHolds(-time.Hour)
	require.NoError(t, err)
	assert.Equal(t, 1, patched)

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 80, used, "bucket is corrected to the logged quota")
	holds, err := model.SumEnterpriseHolds(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 0, holds)
	quota, _, _, _, err := model.SumEnterpriseDaily(enterprise.Id, 0, 99999999)
	require.NoError(t, err)
	assert.EqualValues(t, 80, quota)
}

func TestEnterpriseCreditMaxRequestQuota(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9206, model.EnterpriseBillingModePostpaid, 1000)
	require.NoError(t, model.UpdateEnterprise(enterprise.Id, map[string]any{"max_request_quota": 50}))
	model.InvalidateEnterpriseRuntime(9206)
	runtime := requireEnterpriseRuntime(t, 9206)

	funding := NewCreditFunding(&relaycommon.RelayInfo{UserId: 9206, RequestId: "req-limit"}, runtime, "gpt-test")
	err := funding.PreConsume(60)
	require.ErrorIs(t, err, ErrEnterpriseRequestQuotaExceeded)

	// 补扣不再复核对上限（软约束）。
	require.NoError(t, funding.PreConsume(30))
}

func TestPreWssConsumeQuotaUsesCreditForPostpaidUser(t *testing.T) {
	resetEnterpriseTables(t)
	enterprise := createTestEnterprise(t, 9207, model.EnterpriseBillingModePostpaid, 1000)
	require.NotNil(t, requireEnterpriseRuntime(t, 9207))
	createWalletUser(t, 9207, 0)

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	relayInfo := &relaycommon.RelayInfo{
		UserId:          9207,
		RequestId:       "req-wss",
		UsingGroup:      "default",
		UserGroup:       "default",
		OriginModelName: "gpt-test",
		EnterpriseId:    enterprise.Id,
	}
	charged, err := PreWssConsumeQuota(ctx, relayInfo, &dto.RealtimeUsage{})
	require.NoError(t, err)
	// 现有计价规则对非零倍率的零用量响应保底收 1 quota。
	assert.EqualValues(t, 1, charged)
	assert.Equal(t, BillingSourceCredit, relayInfo.BillingSource)

	used, err := model.SumEnterpriseCreditUsed(enterprise.Id)
	require.NoError(t, err)
	assert.EqualValues(t, 1, used)
	assert.Equal(t, 0, readWalletQuota(t, 9207), "realtime postpaid usage must not touch the wallet")
}
