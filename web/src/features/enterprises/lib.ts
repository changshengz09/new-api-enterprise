import i18n from 'i18next'

import { formatQuota } from '@/lib/format'

import type { Enterprise } from './types'

export const ENTERPRISE_STATUS_ENABLED = 1
export const ENTERPRISE_STATUS_SUSPENDED = 2
export const ENTERPRISE_STATUS_CLOSED = 3
export const ENTERPRISE_STATUS_FROZEN = 4

export const ENTERPRISE_STATUS_OPTIONS = [
  { value: ENTERPRISE_STATUS_ENABLED, label: 'Enabled' },
  { value: ENTERPRISE_STATUS_SUSPENDED, label: 'Suspended' },
  { value: ENTERPRISE_STATUS_CLOSED, label: 'Closed' },
] as const

export const ENTERPRISE_MODE_OPTIONS = [
  { value: 'prepaid', label: 'Prepaid' },
  { value: 'postpaid', label: 'Postpaid' },
] as const

export function enterpriseStatusMeta(status: number) {
  switch (status) {
    case ENTERPRISE_STATUS_ENABLED:
      return {
        label: i18n.t('Enabled'),
        className:
          'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
      }
    case ENTERPRISE_STATUS_SUSPENDED:
      return {
        label: i18n.t('Suspended'),
        className:
          'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
      }
    case ENTERPRISE_STATUS_CLOSED:
      return {
        label: i18n.t('Closed'),
        className: 'border-border text-muted-foreground',
      }
    case ENTERPRISE_STATUS_FROZEN:
      return {
        label: i18n.t('Billing frozen'),
        className: 'border-sky-500/30 bg-sky-500/10 text-sky-600',
      }
    default:
      return { label: i18n.t('Unknown'), className: 'border-border' }
  }
}

export function billingModeLabel(mode: string) {
  return mode === 'postpaid' ? i18n.t('Postpaid') : i18n.t('Prepaid')
}

export function formatDiscount(permille: number) {
  if (!permille || permille === 1000) return '-'
  return `${(permille / 10).toFixed(permille % 10 === 0 ? 0 : 1)}%`
}

export function formatDay(day: number) {
  if (!day) return '-'
  const text = String(day)
  return `${text.slice(0, 4)}-${text.slice(4, 6)}-${text.slice(6, 8)}`
}

export function enterpriseOccupied(enterprise: Enterprise) {
  return (
    (enterprise.credit_used_snapshot || 0) + (enterprise.billed_unpaid || 0)
  )
}

export function usagePercent(used: number, unpaid: number, limit: number) {
  if (!limit || limit <= 0) return 0
  return Math.min(999, ((used + unpaid) / limit) * 100)
}

export function usageTone(percent: number) {
  if (percent >= 100) return 'bg-red-500'
  if (percent >= 80) return 'bg-amber-500'
  return 'bg-emerald-500'
}

export function formatQuotaValue(quota: number) {
  return formatQuota(quota || 0)
}

// 主账号统一展示为「显示名 (@用户名)」，两者都为空时回退为空串。
export function enterpriseOwnerLabel(owner: {
  username: string
  display_name: string
}) {
  if (owner.display_name) {
    return `${owner.display_name} (@${owner.username})`
  }
  return owner.username ? `@${owner.username}` : ''
}
