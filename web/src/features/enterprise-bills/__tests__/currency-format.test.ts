import { afterEach, describe, expect, it } from 'vitest'

import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
  type CurrencyConfig,
} from '@/stores/system-config-store'

import {
  billingInputToCents,
  centsToBillingInput,
  formatCents,
  formatRoundingAmount,
} from '../lib'

function useDisplayMode(currency: Partial<CurrencyConfig>) {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, ...currency },
  })
}

// 账单金额以美元分记账，展示必须跟随「货币与展示」的显示模式。
describe('enterprise bill amount display', () => {
  afterEach(() => {
    useSystemConfigStore
      .getState()
      .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  })

  it('converts USD cents with the configured CNY exchange rate', () => {
    useDisplayMode({ quotaDisplayType: 'CNY', usdExchangeRate: 7 })

    expect(formatCents(10_000)).toContain('700')
  })

  it('shows the USD amount unchanged in USD display mode', () => {
    useDisplayMode({ quotaDisplayType: 'USD' })

    expect(formatCents(10_000)).toContain('100')
    expect(formatCents(10_000)).toContain('$')
  })

  it('applies the custom currency rate and symbol', () => {
    useDisplayMode({
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: '€',
      customCurrencyExchangeRate: 0.5,
    })

    expect(formatCents(10_000)).toContain('50')
    expect(formatCents(10_000)).toContain('€')
  })

  it('falls back to USD in tokens only mode so bill amounts never show tokens', () => {
    useDisplayMode({ quotaDisplayType: 'TOKENS', quotaPerUnit: 500_000 })

    expect(formatCents(10_000)).toContain('$')
    expect(formatCents(10_000)).toContain('100')
  })

  it('round-trips display currency amounts back to USD cents', () => {
    useDisplayMode({ quotaDisplayType: 'CNY', usdExchangeRate: 7 })

    expect(centsToBillingInput(10_000)).toBe(700)
    expect(billingInputToCents(700)).toBe(10_000)
  })

  it('rounds the converted payment amount to whole cents', () => {
    useDisplayMode({ quotaDisplayType: 'CNY', usdExchangeRate: 7 })

    expect(billingInputToCents(333.33)).toBe(4762)
  })

  it('formats sub-cent rounding differences with four decimals', () => {
    useDisplayMode({ baseCurrency: 'CNY' })

    expect(formatRoundingAmount(1750, 500_000)).toContain('0.0035')
    expect(formatRoundingAmount(-1, 150)).toContain('-')
  })

  it('returns an empty string when there is no rounding difference', () => {
    expect(formatRoundingAmount(0, 500_000)).toBe('')
    expect(formatRoundingAmount(1750, 0)).toBe('')
  })
})
