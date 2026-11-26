package model

import "github.com/QuantumNous/new-api/common"

// SetUserTokensUnlimitedQuota 把用户名下所有令牌置为无限额度（或恢复为可限额）。
// 后付企业名下令牌必须无限额度，否则令牌余量归零后请求到不了计费层。
// 逐条失效缓存，避免其它节点继续使用旧快照。
func SetUserTokensUnlimitedQuota(userId int, unlimited bool) error {
	if userId <= 0 {
		return nil
	}
	var tokens []Token
	if err := DB.Select("id", "key").Where("user_id = ?", userId).Find(&tokens).Error; err != nil {
		return err
	}
	for _, token := range tokens {
		if err := invalidateTokenCacheForMutation(token.Key); err != nil {
			common.SysLog(common.LogText("failed to invalidate token cache before unlimited-quota update (tokenId=%d): %s", token.Id, err.Error()))
		}
		if err := DB.Model(&Token{}).Where("id = ?", token.Id).
			Update("unlimited_quota", unlimited).Error; err != nil {
			return err
		}
	}
	return nil
}
