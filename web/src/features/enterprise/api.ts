import type {
  BillingStatement,
  BillingStatementDetail,
  BillingStatementItem,
} from '@/features/enterprise-bills/types'
import type { Enterprise } from '@/features/enterprises/types'
import { api } from '@/lib/api'

export interface EnterpriseSelfSummary {
  enterprise: Enterprise
  credit_used: number
  billed_unpaid: number
  prepaid_credit: number
  available_quota: number
  is_postpaid: boolean
  current_period_from: number
  current_period_to: number
}

export interface SelfUsageRow {
  model_name: string
  quota: number
  base_quota: number
  adjust_quota: number
  request_count: number
}

export interface SelfUsageDayRow {
  day: number
  quota: number
  base_quota: number
  adjust_quota: number
  request_count: number
}

export async function getEnterpriseSelf(): Promise<{
  success: boolean
  message?: string
  data?: EnterpriseSelfSummary
}> {
  const res = await api.get('/api/enterprise/self')
  return res.data
}

export async function getEnterpriseSelfUsage(): Promise<{
  success: boolean
  message?: string
  data?: {
    start_day: number
    end_day: number
    by_model: SelfUsageRow[]
    by_day: SelfUsageDayRow[]
  }
}> {
  const res = await api.get('/api/enterprise/usage')
  return res.data
}

export async function getEnterpriseSelfBills(params: {
  p?: number
  page_size?: number
}): Promise<{
  success: boolean
  message?: string
  data?: {
    page: number
    page_size: number
    total: number
    items: BillingStatement[]
  }
}> {
  const res = await api.get('/api/enterprise/bills', { params })
  return res.data
}

export async function getEnterpriseSelfBill(id: number): Promise<{
  success: boolean
  message?: string
  data?: BillingStatementDetail
}> {
  const res = await api.get(`/api/enterprise/bills/${id}`)
  return res.data
}

export async function downloadEnterpriseSelfBillExport(
  id: number,
  statementNo: string
) {
  const res = await api.get(`/api/enterprise/bills/${id}/export`, {
    responseType: 'blob',
  })
  const url = URL.createObjectURL(new Blob([res.data]))
  const link = document.createElement('a')
  link.href = url
  link.download = `${statementNo || `statement-${id}`}.xlsx`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

export type { BillingStatement, BillingStatementDetail, BillingStatementItem }
