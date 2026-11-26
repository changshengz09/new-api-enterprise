import { api } from '@/lib/api'

import type {
  BillingStatement,
  BillingStatementDetail,
  BillingStatementSummary,
} from './types'

export interface BillingListQuery {
  p?: number
  page_size?: number
  enterprise_id?: number
  status?: string
  keyword?: string
}

export interface BillingListResponse {
  success: boolean
  message?: string
  data?: {
    page: {
      page: number
      page_size: number
      total: number
      items: BillingStatement[]
    }
    summary: BillingStatementSummary
  }
}

export async function getBills(
  params: BillingListQuery
): Promise<BillingListResponse> {
  const res = await api.get('/api/enterprise-bills', { params })
  return res.data
}

export async function getBill(id: number): Promise<{
  success: boolean
  message?: string
  data?: BillingStatementDetail
}> {
  const res = await api.get(`/api/enterprise-bills/${id}`)
  return res.data
}

export async function createBillDraft(payload: {
  enterprise_id: number
  period_month?: string
  period_start?: number
  period_end?: number
}): Promise<{ success: boolean; message?: string; data?: BillingStatement }> {
  const res = await api.post('/api/enterprise-bills', payload)
  return res.data
}

export async function issueBill(
  id: number
): Promise<{ success: boolean; message?: string; data?: BillingStatement }> {
  const res = await api.post(`/api/enterprise-bills/${id}/issue`)
  return res.data
}

export async function voidBill(
  id: number,
  reason: string
): Promise<{ success: boolean; message?: string; data?: BillingStatement }> {
  const res = await api.post(`/api/enterprise-bills/${id}/void`, { reason })
  return res.data
}

export async function deleteBill(
  id: number
): Promise<{ success: boolean; message?: string }> {
  const res = await api.delete(`/api/enterprise-bills/${id}`)
  return res.data
}

export async function registerBillPayment(
  id: number,
  payload: {
    amount_cents: number
    paid_at?: number
    method?: string
    reference_no?: string
    voucher_url?: string
    remark?: string
  }
): Promise<{ success: boolean; message?: string; data?: unknown }> {
  const res = await api.post(`/api/enterprise-bills/${id}/payments`, payload)
  return res.data
}

export async function downloadBillExport(id: number, statementNo: string) {
  const res = await api.get(`/api/enterprise-bills/${id}/export`, {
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
