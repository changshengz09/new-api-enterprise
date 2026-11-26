import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, test, vi } from 'vitest'

import type { EnterpriseDetail, EnterpriseUsage } from '../../types'
import { EnterpriseDetail as EnterpriseDetailPage } from '../enterprise-detail'

const { getEnterprise, getEnterpriseUsage } = vi.hoisted(() => ({
  getEnterprise: vi.fn(),
  getEnterpriseUsage: vi.fn(),
}))

vi.mock('../../api', () => ({ getEnterprise, getEnterpriseUsage }))

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { children?: ReactNode; ['aria-label']?: string }) => (
    <a aria-label={props['aria-label']}>{props.children}</a>
  ),
}))

vi.mock('@/stores/auth-store', () => ({
  useAuthStore: (selector: (state: unknown) => unknown) =>
    selector({ auth: { user: { role: 10 } } }),
}))

vi.mock('../enterprise-usage-charts', () => ({
  EnterpriseUsageCharts: () => <div data-testid='usage-charts' />,
}))

vi.mock('../enterprise-actions', () => ({
  EnterpriseCreditDialog: () => null,
  EnterpriseModeDialog: () => null,
  EnterpriseStatusDialog: () => null,
}))

vi.mock('../enterprise-form-sheet', () => ({
  EnterpriseFormSheet: () => null,
}))

const enterprise: EnterpriseDetail['enterprise'] = {
  id: 7,
  user_id: 12,
  name: 'Acme',
  code: 'ACME',
  status: 1,
  billing_mode: 'prepaid',
  credit_limit: 1_000_000,
  credit_used_snapshot: 0,
  billed_unpaid: 100_000,
  prepaid_credit: 200_000,
  discount_permille: 900,
  settlement_day: 1,
  payment_terms_months: 1,
  currency: 'USD',
  time_zone: '',
  invoice_title: '',
  tax_no: '',
  max_request_quota: 0,
  hard_stop_quota: 0,
  alert_level: 0,
  created_at: 1_760_000_000,
  updated_at: 1_760_000_000,
}

const detail: EnterpriseDetail = {
  enterprise,
  owner: null,
  credit_used: 300_000,
  credit_holds: 0,
  available_quota: 700_000,
  usage_rate: 0.4,
}

const usage: EnterpriseUsage = {
  start_day: 20261101,
  end_day: 20261130,
  by_day: [],
  by_model: [],
}

function renderDetail() {
  getEnterprise.mockResolvedValue({ success: true, data: detail })
  getEnterpriseUsage.mockResolvedValue({ success: true, data: usage })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })

  return render(
    <QueryClientProvider client={client}>
      <EnterpriseDetailPage enterpriseId={enterprise.id} />
    </QueryClientProvider>
  )
}

describe('EnterpriseDetail layout', () => {
  test('shows all detail sections inside a vertically scrollable container', async () => {
    renderDetail()

    const title = await screen.findByRole('heading', { name: enterprise.name })
    const scrollContainer = title.closest<HTMLElement>('.overflow-y-auto')

    expect(scrollContainer).not.toBeNull()
    expect(scrollContainer).toHaveClass('min-h-0', 'flex-1')
    expect(scrollContainer).toContainElement(screen.getByTestId('usage-charts'))
  })
})
