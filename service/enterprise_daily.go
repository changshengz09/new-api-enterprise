package service

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/bytedance/gopkg/util/gopool"
)

// ---------------------------------------------------------------------------
// 日汇总 writer
//
// 结算时只把增量放进内存，每 5 秒按 (enterprise, day, model) 原子累加到
// enterprise_credit_daily。请求路径上不写这张表。进程崩溃最多丢失一个窗口的
// 增量（方向是少计），由出账前的桶级恒等式发现并以 crash_repair 补齐。
// ---------------------------------------------------------------------------

const enterpriseDailyFlushInterval = 5 * time.Second

type enterpriseDailyKey struct {
	EnterpriseId int
	Day          int
	ModelName    string
}

type enterpriseDailyDelta struct {
	Quota        int64
	BaseQuota    int64
	RequestCount int64
}

var (
	enterpriseDailyMu      sync.Mutex
	enterpriseDailyPending = map[enterpriseDailyKey]*enterpriseDailyDelta{}
	enterpriseDailyFlushMu sync.Mutex
	enterpriseDailyStop    chan struct{}
	enterpriseDailyOnce    sync.Once
	enterpriseDailyRunning atomic.Bool
)

func StartEnterpriseDailyWriter() {
	enterpriseDailyOnce.Do(func() {
		enterpriseDailyStop = make(chan struct{})
		enterpriseDailyRunning.Store(true)
		gopool.Go(func() {
			ticker := time.NewTicker(enterpriseDailyFlushInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					FlushEnterpriseDaily()
				case <-enterpriseDailyStop:
					FlushEnterpriseDaily()
					enterpriseDailyRunning.Store(false)
					return
				}
			}
		})
	})
}

func StopEnterpriseDailyWriter() {
	if enterpriseDailyStop == nil {
		return
	}
	select {
	case <-enterpriseDailyStop:
		return
	default:
		close(enterpriseDailyStop)
	}
}

func enqueueEnterpriseDaily(enterpriseId int, day int, modelName string, quota int64, baseQuota int64, requestCount int64) {
	if enterpriseId <= 0 || day <= 0 {
		return
	}
	enterpriseDailyMu.Lock()
	key := enterpriseDailyKey{EnterpriseId: enterpriseId, Day: day, ModelName: modelName}
	delta, ok := enterpriseDailyPending[key]
	if !ok {
		delta = &enterpriseDailyDelta{}
		enterpriseDailyPending[key] = delta
	}
	delta.Quota += quota
	delta.BaseQuota += baseQuota
	delta.RequestCount += requestCount
	enterpriseDailyMu.Unlock()
}

// FlushEnterpriseDaily 把内存增量写入数据库。写失败时把增量放回队列，
// 避免一次数据库抖动就永久少计。
func FlushEnterpriseDaily() {
	enterpriseDailyFlushMu.Lock()
	defer enterpriseDailyFlushMu.Unlock()

	enterpriseDailyMu.Lock()
	if len(enterpriseDailyPending) == 0 {
		enterpriseDailyMu.Unlock()
		return
	}
	batch := enterpriseDailyPending
	enterpriseDailyPending = map[enterpriseDailyKey]*enterpriseDailyDelta{}
	enterpriseDailyMu.Unlock()

	touched := make(map[int]struct{}, len(batch))
	for key, delta := range batch {
		err := model.ApplyEnterpriseDailyDelta(model.EnterpriseCreditDailyDelta{
			EnterpriseId: key.EnterpriseId,
			Day:          key.Day,
			ModelName:    key.ModelName,
			Quota:        delta.Quota,
			BaseQuota:    delta.BaseQuota,
			RequestCount: delta.RequestCount,
		})
		if err != nil {
			common.SysError(common.LogText("failed to flush enterprise daily usage (enterprise=%d, day=%d, model=%s): %s",
				key.EnterpriseId, key.Day, key.ModelName, err.Error()))
			requeueEnterpriseDaily(key, delta)
			continue
		}
		touched[key.EnterpriseId] = struct{}{}
	}
	// 快照与告警档位跟着 flush 节奏刷新，列表页无需聚合 32 个桶。
	for enterpriseId := range touched {
		RefreshEnterpriseCreditAlert(enterpriseId)
	}
}

func requeueEnterpriseDaily(key enterpriseDailyKey, delta *enterpriseDailyDelta) {
	enterpriseDailyMu.Lock()
	defer enterpriseDailyMu.Unlock()
	existing, ok := enterpriseDailyPending[key]
	if !ok {
		existing = &enterpriseDailyDelta{}
		enterpriseDailyPending[key] = existing
	}
	existing.Quota += delta.Quota
	existing.BaseQuota += delta.BaseQuota
	existing.RequestCount += delta.RequestCount
}

// PendingEnterpriseDailyQuota 返回尚未落库的额度增量，供出账核对使用。
func PendingEnterpriseDailyQuota(enterpriseId int) int64 {
	enterpriseDailyMu.Lock()
	defer enterpriseDailyMu.Unlock()
	var total int64
	for key, delta := range enterpriseDailyPending {
		if key.EnterpriseId == enterpriseId {
			total += delta.Quota
		}
	}
	return total
}

// ResetEnterpriseDailyForTest 清空内存队列，仅测试使用。
func ResetEnterpriseDailyForTest() {
	enterpriseDailyMu.Lock()
	enterpriseDailyPending = map[enterpriseDailyKey]*enterpriseDailyDelta{}
	enterpriseDailyMu.Unlock()
}
