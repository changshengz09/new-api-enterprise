package model

// ---------------------------------------------------------------------------
// 企业用量核对：日志侧聚合
//
// 主库不保存逐请求流水，日级核对与账单 token 维度都从日志库取数。
// 日志可能外置 ClickHouse，也可能被 LogConsumeEnabled 关闭，因此所有查询
// 只使用跨库通用的聚合函数，并把「无数据」与「查询失败」区分开。
// ---------------------------------------------------------------------------

type EnterpriseLogUsageRow struct {
	ModelName        string `json:"model_name"`
	Quota            int64  `json:"quota"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	RequestCount     int64  `json:"request_count"`
}

// SumEnterpriseLogUsage 按模型聚合某个用户在 [startAt, endAt) 的消费日志。
// 时间窗口由调用方按企业时区切成整天，避免依赖各数据库的日期函数。
func SumEnterpriseLogUsage(userId int, startAt int64, endAt int64) ([]EnterpriseLogUsageRow, error) {
	var rows []EnterpriseLogUsageRow
	err := LOG_DB.Table("logs").
		Select("model_name, COALESCE(SUM(quota), 0) AS quota, COALESCE(SUM(prompt_tokens), 0) AS prompt_tokens, COALESCE(SUM(completion_tokens), 0) AS completion_tokens, COUNT(*) AS request_count").
		Where("user_id = ? AND type = ? AND created_at >= ? AND created_at < ?", userId, LogTypeConsume, startAt, endAt).
		Group("model_name").
		Scan(&rows).Error
	return rows, err
}

// SumEnterpriseLogQuota 返回某个用户在窗口内的消费额度合计。
func SumEnterpriseLogQuota(userId int, startAt int64, endAt int64) (int64, error) {
	var quota int64
	err := LOG_DB.Table("logs").
		Select("COALESCE(SUM(quota), 0)").
		Where("user_id = ? AND type = ? AND created_at >= ? AND created_at < ?", userId, LogTypeConsume, startAt, endAt).
		Scan(&quota).Error
	return quota, err
}

// GetEnterpriseRequestLogQuota 取单个请求的结算额度，供残留 hold 巡检修正桶。
func GetEnterpriseRequestLogQuota(requestId string) (int64, error) {
	var quota int64
	err := LOG_DB.Table("logs").
		Select("COALESCE(SUM(quota), 0)").
		Where("request_id = ? AND type = ?", requestId, LogTypeConsume).
		Scan(&quota).Error
	return quota, err
}

// GetEnterpriseRequestLogUsage 返回单个请求的日志信息，供残留 hold 巡检判定。
func GetEnterpriseRequestLogUsage(requestId string) (quota int64, modelName string, createdAt int64, found bool, err error) {
	if requestId == "" {
		return 0, "", 0, false, nil
	}
	var row struct {
		Quota     int64
		ModelName string
		CreatedAt int64
	}
	err = LOG_DB.Table("logs").
		Select("COALESCE(SUM(quota), 0) AS quota, MAX(model_name) AS model_name, MAX(created_at) AS created_at").
		Where("request_id = ? AND type = ?", requestId, LogTypeConsume).
		Scan(&row).Error
	if err != nil {
		return 0, "", 0, false, err
	}
	found = row.CreatedAt > 0
	return row.Quota, row.ModelName, row.CreatedAt, found, nil
}
