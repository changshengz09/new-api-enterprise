import { api } from '@/lib/api'

import type {
  Enterprise,
  EnterpriseDetail,
  EnterpriseListPage,
  EnterpriseOption,
  EnterpriseOwnerCandidate,
  EnterprisePayload,
  EnterpriseUsage,
} from './types'

export interface EnterpriseListQuery {
  p?: number
  page_size?: number
  keyword?: string
  billing_mode?: string
  status?: number
  min_usage?: number
  max_usage?: number
}

export async function getEnterprises(
  params: EnterpriseListQuery
): Promise<{ success: boolean; message?: string; data?: EnterpriseListPage }> {
  const res = await api.get('/api/enterprises', { params })
  return res.data
}

export async function getEnterpriseOptions(params: {
  keyword?: string
  limit?: number
}): Promise<{
  success: boolean
  message?: string
  data?: { items: EnterpriseOption[] }
}> {
  const res = await api.get('/api/enterprises/options', { params })
  return res.data
}

export async function getEnterpriseOwnerCandidates(params: {
  keyword?: string
  limit?: number
}): Promise<{
  success: boolean
  message?: string
  data?: { items: EnterpriseOwnerCandidate[] }
}> {
  const res = await api.get('/api/enterprises/owner-candidates', { params })
  return res.data
}

export async function getEnterprise(
  id: number
): Promise<{ success: boolean; message?: string; data?: EnterpriseDetail }> {
  const res = await api.get(`/api/enterprises/${id}`)
  return res.data
}

export async function createEnterprise(
  payload: EnterprisePayload
): Promise<{ success: boolean; message?: string; data?: Enterprise }> {
  const res = await api.post('/api/enterprises', payload)
  return res.data
}

export async function updateEnterprise(
  id: number,
  payload: EnterprisePayload
): Promise<{ success: boolean; message?: string; data?: Enterprise }> {
  const res = await api.put(`/api/enterprises/${id}`, payload)
  return res.data
}

export async function updateEnterpriseCredit(
  id: number,
  creditLimit: number
): Promise<{ success: boolean; message?: string; data?: Enterprise }> {
  const res = await api.post(`/api/enterprises/${id}/credit`, {
    credit_limit: creditLimit,
  })
  return res.data
}

export async function updateEnterpriseMode(
  id: number,
  mode: string
): Promise<{ success: boolean; message?: string; data?: Enterprise }> {
  const res = await api.post(`/api/enterprises/${id}/mode`, { mode })
  return res.data
}

export async function updateEnterpriseStatus(
  id: number,
  status: number
): Promise<{ success: boolean; message?: string; data?: Enterprise }> {
  const res = await api.post(`/api/enterprises/${id}/status`, { status })
  return res.data
}

export async function getEnterpriseUsage(
  id: number,
  params: { start_day?: number; end_day?: number } = {}
): Promise<{ success: boolean; message?: string; data?: EnterpriseUsage }> {
  const res = await api.get(`/api/enterprises/${id}/usage`, { params })
  return res.data
}
