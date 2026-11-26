import i18n from 'i18next'

import {
  baseAmountToDisplayAmount,
  displayAmountToBaseAmount,
  formatBaseMoneyAmount,
} from '@/lib/currency'
import { formatQuota, formatTimestamp } from '@/lib/format'

export const BILL_STATUS = {
  DRAFT: 'draft',
  ISSUED: 'issued',
  PARTIALLY_PAID: 'partially_paid',
  PAID: 'paid',
  OVERDUE: 'overdue',
  VOID: 'void',
} as const

export const BILL_STATUS_OPTIONS = [
  { value: 'draft', label: 'Draft' },
  { value: 'issued', label: 'Issued' },
  { value: 'partially_paid', label: 'Partially paid' },
  { value: 'paid', label: 'Paid' },
  { value: 'overdue', label: 'Overdue' },
  { value: 'void', label: 'Void' },
] as const

export function billStatusMeta(status: string) {
  switch (status) {
    case 'draft':
      return {
        label: i18n.t('Draft'),
        className: 'border-border text-muted-foreground',
      }
    case 'issued':
      return {
        label: i18n.t('Issued'),
        className:
          'border-sky-500/30 bg-sky-500/10 text-sky-600 dark:text-sky-400',
      }
    case 'partially_paid':
      return {
        label: i18n.t('Partially paid'),
        className:
          'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
      }
    case 'paid':
      return {
        label: i18n.t('Paid'),
        className:
          'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
      }
    case 'overdue':
      return {
        label: i18n.t('Overdue'),
        className:
          'border-red-500/30 bg-red-500/10 text-red-600 dark:text-red-400',
      }
    case 'void':
      return {
        label: i18n.t('Void'),
        className: 'border-border text-muted-foreground line-through',
      }
    default:
      return { label: status, className: 'border-border' }
  }
}

// 账单金额以基准币分记账，展示直接按基准币口径格式化，不再乘展示汇率。
export function formatCents(cents: number | null | undefined) {
  return formatBaseMoneyAmount((cents || 0) / 100, {
    digitsLarge: 2,
    digitsSmall: 2,
    abbreviate: false,
  })
}

/**
 * 尾差金额（基准币，四位小数）：正数为抹零让利，负数为进位多收。
 * 无尾差或 quota 单价异常时返回空串，由调用方决定是否渲染。
 */
export function formatRoundingAmount(
  roundingQuota: number | null | undefined,
  quotaPerUnit: number | null | undefined
) {
  const quota = roundingQuota || 0
  const unit = quotaPerUnit || 0
  if (quota === 0 || unit <= 0) return ''
  return formatBaseMoneyAmount(quota / unit, {
    digitsLarge: 4,
    digitsSmall: 4,
    abbreviate: false,
  })
}

/** 基准币分 → 展示币种下的可编辑金额（两位小数），用于回款表单回填。 */
export function centsToBillingInput(cents: number | null | undefined) {
  return Number(baseAmountToDisplayAmount((cents || 0) / 100).toFixed(2))
}

/** 展示币种金额 → 基准币分，用于提交线下回款。 */
export function billingInputToCents(amount: number) {
  return Math.round(displayAmountToBaseAmount(amount) * 100)
}

export function formatPeriod(startDay: number, endDay: number) {
  return `${formatDay(startDay)} - ${formatDay(endDay)}`
}

export function formatDay(day: number) {
  if (!day) return '-'
  const text = String(day)
  return `${text.slice(0, 4)}-${text.slice(4, 6)}-${text.slice(6, 8)}`
}

export function formatDateTime(timestamp: number) {
  return timestamp ? formatTimestamp(timestamp) : '-'
}

export function formatQuotaText(quota: number) {
  return formatQuota(quota || 0)
}

export function isPayable(status: string) {
  return (
    status === 'issued' || status === 'partially_paid' || status === 'overdue'
  )
}
