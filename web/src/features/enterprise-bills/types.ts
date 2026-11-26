export interface BillingStatement {
  id: number
  enterprise_id: number
  /** 列表/详情接口回填，未回填时为空。 */
  enterprise_name?: string
  /** 列表/详情接口回填，未回填时为空。 */
  enterprise_code?: string
  statement_no: string
  period_start: number
  period_end: number
  period_start_day: number
  period_end_day: number
  total_quota: number
  total_amount_cents: number
  /** 接口回填：账单金额折算的应收额度，未回填时为 0。 */
  billable_quota?: number
  /** 接口回填：用量额度与应收额度的差额，>0 抹零让利，<0 进位多收。 */
  rounding_quota?: number
  paid_amount_cents: number
  prepaid_applied_quota: number
  prepaid_applied_cents: number
  currency: string
  exchange_rate: number
  quota_per_unit: number
  status: string
  request_count: number
  issued_at: number
  due_at: number
  void_reason: string
  created_at: number
  updated_at: number
}

export interface BillingStatementItem {
  id: number
  statement_id: number
  model_name: string
  request_count: number
  prompt_tokens: number
  completion_tokens: number
  quota: number
  base_quota: number
  adjust_quota: number
  amount_cents: number
  base_amount_cents: number
}

export interface OfflinePayment {
  id: number
  enterprise_id: number
  statement_id: number
  amount_cents: number
  quota_amount: number
  currency: string
  paid_at: number
  method: string
  reference_no: string
  voucher_url: string
  operator: number
  remark: string
  created_at: number
}

export interface BillingStatementDetail {
  statement: BillingStatement
  items: BillingStatementItem[]
  payments: OfflinePayment[]
}

export interface BillingStatementSummary {
  total_statements: number
  total_cents: number
  paid_cents: number
  unpaid_cents: number
}
