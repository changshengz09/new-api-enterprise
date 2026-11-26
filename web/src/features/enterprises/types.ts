export type EnterpriseBillingMode = 'prepaid' | 'postpaid'

export interface Enterprise {
  id: number
  user_id: number
  name: string
  code: string
  status: number
  billing_mode: EnterpriseBillingMode
  credit_limit: number
  credit_used_snapshot: number
  billed_unpaid: number
  prepaid_credit: number
  discount_permille: number
  settlement_day: number
  payment_terms_months: number
  currency: string
  time_zone: string
  invoice_title: string
  tax_no: string
  max_request_quota: number
  hard_stop_quota: number
  alert_level: number
  created_at: number
  updated_at: number
}

/** 企业选择器候选项：只含展示与筛选所需字段。 */
export interface EnterpriseOption {
  id: number
  name: string
  code: string
  status: number
  billing_mode: EnterpriseBillingMode
}

export interface EnterpriseOwner {
  id: number
  username: string
  display_name: string
  email?: string
}

export interface EnterpriseOwnerCandidate extends EnterpriseOwner {
  status: number
  /** > 0 表示该用户已绑定其他企业，不可作为新企业的主账号。 */
  enterprise_id: number
  enterprise_name: string
}

export interface EnterpriseListItem {
  enterprise: Enterprise
  owner?: EnterpriseOwner | null
  credit_used: number
  available_quota: number
  usage_rate: number
}

export interface EnterpriseDetail {
  enterprise: Enterprise
  owner?: EnterpriseOwner | null
  credit_used: number
  credit_holds: number
  available_quota: number
  usage_rate: number
}

export interface EnterpriseStats {
  enterprise_count: number
  total_credit: number
  current_used: number
  billed_unpaid: number
}

export interface EnterpriseListPage {
  page: {
    page: number
    page_size: number
    total: number
    items: EnterpriseListItem[]
  }
  stats: EnterpriseStats
}

export interface EnterpriseUsageModelRow {
  model_name: string
  quota: number
  base_quota: number
  adjust_quota: number
  request_count: number
}

export interface EnterpriseUsageDayRow {
  day: number
  quota: number
  base_quota: number
  adjust_quota: number
  request_count: number
}

export interface EnterpriseUsage {
  start_day: number
  end_day: number
  by_model: EnterpriseUsageModelRow[]
  by_day: EnterpriseUsageDayRow[]
}

export interface EnterprisePayload {
  user_id?: number
  name: string
  code: string
  discount_permille: number
  settlement_day: number
  payment_terms_months: number
  time_zone: string
  invoice_title: string
  tax_no: string
  max_request_quota: number
  hard_stop_quota: number
  credit_limit?: number
  status?: number
  mode?: string
}
