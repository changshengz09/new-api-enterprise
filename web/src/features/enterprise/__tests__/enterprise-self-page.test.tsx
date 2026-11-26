import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import { EnterpriseSelf } from '../index'

const { getEnterpriseSelf, getEnterpriseSelfUsage } = vi.hoisted(() => ({
  getEnterpriseSelf: vi.fn(),
  getEnterpriseSelfUsage: vi.fn(),
}))

vi.mock('../api', () => ({
  getEnterpriseSelf,
  getEnterpriseSelfUsage,
}))

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EnterpriseSelf />
    </QueryClientProvider>
  )
}

describe('EnterpriseSelf page', () => {
  test('renders the credit overview and usage without a bills tab', async () => {
    getEnterpriseSelf.mockResolvedValue({
      success: true,
      data: {
        enterprise: {
          id: 3,
          name: 'Acme',
          credit_limit: 10000,
          time_zone: 'UTC',
          payment_terms_months: 1,
        },
        credit_used: 0,
        billed_unpaid: 0,
        prepaid_credit: 0,
        available_quota: 10000,
        is_postpaid: true,
        current_period_from: 0,
        current_period_to: 0,
      },
    })
    getEnterpriseSelfUsage.mockResolvedValue({
      success: true,
      data: { start_day: 0, end_day: 0, by_model: [], by_day: [] },
    })

    renderPage()

    expect(await screen.findByText('Daily usage')).toBeInTheDocument()
    expect(screen.getByText('Usage by model')).toBeInTheDocument()
    expect(screen.queryByRole('tab', { name: 'Bills' })).not.toBeInTheDocument()
  })

  test('shows the no-enterprise empty state without an enterprise credit account', async () => {
    getEnterpriseSelf.mockResolvedValue({ success: true, data: undefined })

    renderPage()

    expect(
      await screen.findByText('No enterprise credit account')
    ).toBeInTheDocument()
    expect(screen.queryByText('Daily usage')).not.toBeInTheDocument()
  })
})
