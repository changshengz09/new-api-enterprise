package setting

var StripeApiSecret = ""
var StripeWebhookSecret = ""
var StripePriceId = ""

// StripeUnitPrice 是每 1 基准货币额度的预览售价（基准货币）。Stripe 的
// 实际收款币种由 StripePriceId 对应的价格对象决定，因此人民币基准下
// 该通道会被拒绝。
var StripeUnitPrice = 1.0
var StripeMinTopUp = 1
var StripePromotionCodesEnabled = false
