import { afterEach, describe, expect, test } from 'vitest'

import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import {
  formatBaseMoneyAmount,
  formatPaymentAmount,
  formatQuotaWithCurrency,
} from '../currency'
import {
  formatQuota,
  parseQuotaFromDollars,
  quotaUnitsToDollars,
} from '../format'

function useCurrency(overrides: Partial<typeof DEFAULT_CURRENCY_CONFIG> = {}) {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaPerUnit: 500_000,
      usdExchangeRate: 7,
      ...overrides,
    },
  })
}

afterEach(() => {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG },
  })
})

describe('base-currency formatting', () => {
  test('USD ledger with CNY display converts quota at the exchange rate', () => {
    useCurrency({ baseCurrency: 'USD', quotaDisplayType: 'CNY' })

    expect(formatQuotaWithCurrency(500_000)).toBe('¥7')
    expect(formatQuota(500_000)).toBe('¥7')
    expect(quotaUnitsToDollars(500_000)).toBe(7)
    expect(parseQuotaFromDollars(7)).toBe(500_000)
  })

  test('CNY ledger displays quota 1:1 and never applies the rate twice', () => {
    useCurrency({ baseCurrency: 'CNY', quotaDisplayType: 'CNY' })

    expect(formatQuotaWithCurrency(500_000)).toBe('¥1')
    expect(quotaUnitsToDollars(500_000)).toBe(1)
    expect(parseQuotaFromDollars(1)).toBe(500_000)
    expect(formatBaseMoneyAmount(10)).toBe('¥10')
  })

  test('money formatters never fall back to tokens', () => {
    useCurrency({
      baseCurrency: 'USD',
      quotaDisplayType: 'TOKENS',
      quotaPerUnit: 500_000,
    })

    expect(formatBaseMoneyAmount(100)).toBe('$100')
    expect(formatPaymentAmount(100, 'CNY')).toBe('¥100')
    expect(formatPaymentAmount(100, 'USD')).toBe('$100')
  })
})
