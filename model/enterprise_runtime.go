package model

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// ---------------------------------------------------------------------------
// 企业运行态缓存
//
// 运行态只服务折扣、告警档位与硬停软判定，不用于授权判定：挂起/关闭/冻结
// 由桶行的 status 条件更新兜底，缓存过期不会放行已挂起的企业。
// ---------------------------------------------------------------------------

const enterpriseRuntimeTTL = 30 * time.Second

type EnterpriseRuntime struct {
	EnterpriseId     int
	UserId           int
	Status           int
	BillingMode      string
	DiscountPermille int
	CreditLimit      int64
	CreditUsed       int64 // 列表快照，仅供硬停软判定
	BilledUnpaid     int64
	MaxRequestQuota  int64
	HardStopQuota    int64
	TimeZone         string
	SettlementDay    int
	Currency         string
}

func (r *EnterpriseRuntime) IsPostpaid() bool {
	return r != nil && r.BillingMode == EnterpriseBillingModePostpaid
}

func (r *EnterpriseRuntime) OccupiedQuota() int64 {
	if r == nil {
		return 0
	}
	return r.CreditUsed + r.BilledUnpaid
}

type enterpriseRuntimeEntry struct {
	runtime *EnterpriseRuntime
	expires time.Time
}

var (
	enterpriseRuntimeMu    sync.RWMutex
	enterpriseRuntimeCache = map[int]enterpriseRuntimeEntry{}
	enterpriseRuntimeNow   = time.Now
)

// GetEnterpriseRuntime 返回用户绑定的企业运行态；未绑定返回 (nil, nil)。
// 结果按 user_id 缓存 30 秒，写操作后由调用方失效。
func GetEnterpriseRuntime(userId int) (*EnterpriseRuntime, error) {
	if userId <= 0 {
		return nil, nil
	}
	// DB 未初始化（部分单元测试）时按无企业处理，保持计价路径可用。
	if DB == nil {
		return nil, nil
	}
	now := enterpriseRuntimeNow()
	enterpriseRuntimeMu.RLock()
	entry, ok := enterpriseRuntimeCache[userId]
	enterpriseRuntimeMu.RUnlock()
	if ok && now.Before(entry.expires) {
		return entry.runtime, nil
	}

	enterprise, err := GetEnterpriseByUserId(userId)
	if err != nil && err != ErrEnterpriseNotFound {
		// 零回归优先：查询失败时按「未绑定企业」处理，继续走原有钱包/订阅逻辑，
		// 不缓存结果，避免一次抖动把企业计费冻结 30 秒。真正的企业结算路径
		// 使用 relayInfo.EnterpriseId，不依赖这次查询。
		common.SysError(common.LogText("failed to load enterprise for user %d, falling back to wallet billing: %s", userId, err.Error()))
		return nil, nil
	}
	var runtime *EnterpriseRuntime
	if enterprise != nil {
		runtime = &EnterpriseRuntime{
			EnterpriseId:     enterprise.Id,
			UserId:           enterprise.UserId,
			Status:           enterprise.Status,
			BillingMode:      enterprise.BillingMode,
			DiscountPermille: enterprise.DiscountPermille,
			CreditLimit:      enterprise.CreditLimit,
			CreditUsed:       enterprise.CreditUsedSnapshot,
			BilledUnpaid:     enterprise.BilledUnpaid,
			MaxRequestQuota:  enterprise.MaxRequestQuota,
			HardStopQuota:    enterprise.HardStopQuota,
			TimeZone:         enterprise.TimeZone,
			SettlementDay:    enterprise.SettlementDay,
			Currency:         enterprise.Currency,
		}
	}

	enterpriseRuntimeMu.Lock()
	if len(enterpriseRuntimeCache) > 20000 {
		enterpriseRuntimeCache = map[int]enterpriseRuntimeEntry{}
	}
	enterpriseRuntimeCache[userId] = enterpriseRuntimeEntry{runtime: runtime, expires: now.Add(enterpriseRuntimeTTL)}
	enterpriseRuntimeMu.Unlock()
	return runtime, nil
}

func InvalidateEnterpriseRuntime(userId int) {
	if userId <= 0 {
		return
	}
	enterpriseRuntimeMu.Lock()
	delete(enterpriseRuntimeCache, userId)
	enterpriseRuntimeMu.Unlock()
}

// InvalidateEnterpriseRuntimeCache 清空缓存，供测试与批量变更使用。
func InvalidateEnterpriseRuntimeCache() {
	enterpriseRuntimeMu.Lock()
	enterpriseRuntimeCache = map[int]enterpriseRuntimeEntry{}
	enterpriseRuntimeMu.Unlock()
}

// EnterpriseDay 把时间戳按企业时区折算成 YYYYMMDD。
func EnterpriseDay(timestamp int64, timeZone string) int {
	loc := time.Local
	if timeZone != "" {
		if parsed, err := time.LoadLocation(timeZone); err == nil {
			loc = parsed
		}
	}
	t := time.Unix(timestamp, 0).In(loc)
	return t.Year()*10000 + int(t.Month())*100 + t.Day()
}

// EnterpriseDayRange 返回某天在企业时区的 [start, end) Unix 秒。
func EnterpriseDayRange(day int, timeZone string) (int64, int64) {
	loc := time.Local
	if timeZone != "" {
		if parsed, err := time.LoadLocation(timeZone); err == nil {
			loc = parsed
		}
	}
	year := day / 10000
	month := time.Month((day / 100) % 100)
	date := day % 100
	start := time.Date(year, month, date, 0, 0, 0, 0, loc)
	return start.Unix(), start.AddDate(0, 0, 1).Unix()
}

// EnterpriseCalendarMonthRange 返回某自然月在企业时区的 [start, end) 区间：
// 起始为当月 1 日 00:00:00，结束为次月 1 日 00:00:00（不含）。
func EnterpriseCalendarMonthRange(year int, month time.Month, timeZone string) (time.Time, time.Time) {
	loc := time.Local
	if timeZone != "" {
		if parsed, err := time.LoadLocation(timeZone); err == nil {
			loc = parsed
		}
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 1, 0)
}

// EnterprisePeriodStart 返回按结算日切分的账期起点（本地时间零点）。
// settlementDay=1 表示自然月；settlementDay=25 表示上月 25 日至本月 24 日。
func EnterprisePeriodStart(now time.Time, settlementDay int, timeZone string) (time.Time, time.Time) {
	loc := time.Local
	if timeZone != "" {
		if parsed, err := time.LoadLocation(timeZone); err == nil {
			loc = parsed
		}
	}
	local := now.In(loc)
	if settlementDay < 1 || settlementDay > 28 {
		settlementDay = 1
	}
	startThisMonth := time.Date(local.Year(), local.Month(), settlementDay, 0, 0, 0, 0, loc)
	if !local.Before(startThisMonth) {
		end := startThisMonth.AddDate(0, 1, 0)
		return startThisMonth, end
	}
	start := startThisMonth.AddDate(0, -1, 0)
	return start, startThisMonth
}

// EnterpriseDueAt 返回出账后 N 个自然月的到期时刻（企业时区，目标日 23:59:59）。
// 到期日取与出账日相同的日号；出账日为月末、或目标月没有该日号时取目标月最后一天。
func EnterpriseDueAt(issuedAt int64, months int, timeZone string) int64 {
	loc := time.Local
	if timeZone != "" {
		if parsed, err := time.LoadLocation(timeZone); err == nil {
			loc = parsed
		}
	}
	if months <= 0 {
		months = 1
	}
	issued := time.Unix(issuedAt, 0).In(loc)
	// 先归一到目标月首，避免出账日为 31 号时被月份加法溢出到下下个月。
	target := time.Date(issued.Year(), issued.Month()+time.Month(months), 1, 0, 0, 0, 0, loc)
	targetLastDay := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, loc).Day()
	day := min(issued.Day(), targetLastDay)
	if issued.Day() == time.Date(issued.Year(), issued.Month()+1, 0, 0, 0, 0, 0, loc).Day() {
		day = targetLastDay
	}
	return time.Date(target.Year(), target.Month(), day, 23, 59, 59, 0, loc).Unix()
}
