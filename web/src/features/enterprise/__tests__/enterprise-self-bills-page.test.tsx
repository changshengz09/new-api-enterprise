import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import { EnterpriseSelfBills } from '../bills'

const {
  getEnterpriseSelf,
  getEnterpriseSelfBills,
  getEnterpriseSelfBill,
  downloadEnterpriseSelfBillExport,
} = vi.hoisted(() => ({
  getEnterpriseSelf: vi.fn(),
  getEnterpriseSelfBills: vi.fn(),
  getEnterpriseSelfBill: vi.fn(),
  downloadEnterpriseSelfBillExport: vi.fn(),
}))

vi.mock('../api', () => ({
  getEnterpriseSelf,
  getEnterpriseSelfBills,
  getEnterpriseSelfBill,
  downloadEnterpriseSelfBillExport,
}))

const statement = {
  id: 42,
  enterprise_id: 3,
  statement_no: 'ST-2026-0001',
  status: 'issued',
  period_start: 0,
  period_end: 0,
  period_start_day: 20260101,
  period_end_day: 20260131,
  total_quota: 100,
  total_amount_cents: 10000,
  paid_amount_cents: 0,
  prepaid_applied_quota: 0,
  prepaid_applied_cents: 0,
  currency: 'USD',
  exchange_rate: 1,
  quota_per_unit: 1,
  request_count: 5,
  issued_at: 0,
  due_at: 0,
  void_reason: '',
  created_at: 0,
  updated_at: 0,
}

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EnterpriseSelfBills />
    </QueryClientProvider>
  )
}

function mockEnterprise() {
  getEnterpriseSelf.mockResolvedValue({
    success: true,
    data: {
      enterprise: { id: 3, name: 'Acme' },
      credit_used: 0,
      billed_unpaid: 0,
      prepaid_credit: 0,
      available_quota: 0,
      is_postpaid: true,
      current_period_from: 0,
      current_period_to: 0,
    },
  })
}

describe('EnterpriseSelfBills page', () => {
  test('lists statements and opens a read-only detail sheet', async () => {
    mockEnterprise()
    getEnterpriseSelfBills.mockResolvedValue({
      success: true,
      data: { page: 1, page_size: 20, total: 1, items: [statement] },
    })
    getEnterpriseSelfBill.mockResolvedValue({
      success: true,
      data: {
        statement,
        items: [
          {
            id: 1,
            statement_id: 42,
            model_name: 'gpt-4o',
            request_count: 5,
            prompt_tokens: 10,
            completion_tokens: 5,
            quota: 100,
            base_quota: 120,
            adjust_quota: 0,
            amount_cents: 10000,
            base_amount_cents: 12000,
          },
        ],
        payments: [],
      },
    })

    renderPage()

    expect(await screen.findByText('ST-2026-0001')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'View details' }))

    const sheet = await screen.findByRole('dialog')
    expect(getEnterpriseSelfBill).toHaveBeenCalledWith(42)
    expect(await within(sheet).findByText('gpt-4o')).toBeInTheDocument()
    expect(
      within(sheet).queryByRole('button', { name: 'Export xlsx' })
    ).not.toBeInTheDocument()
    expect(
      within(sheet).queryByRole('button', { name: 'Register payment' })
    ).not.toBeInTheDocument()
  })

  test('downloads the statement export from the row action', async () => {
    mockEnterprise()
    getEnterpriseSelfBills.mockResolvedValue({
      success: true,
      data: { page: 1, page_size: 20, total: 1, items: [statement] },
    })
    downloadEnterpriseSelfBillExport.mockResolvedValue(undefined)

    renderPage()

    fireEvent.click(await screen.findByRole('button', { name: 'Export' }))

    await waitFor(() =>
      expect(downloadEnterpriseSelfBillExport).toHaveBeenLastCalledWith(
        42,
        'ST-2026-0001'
      )
    )
  })

  test('requests the next page and updates the page indicator', async () => {
    mockEnterprise()
    getEnterpriseSelfBills.mockImplementation(async ({ p }: { p: number }) => ({
      success: true,
      data: { page: p, page_size: 20, total: 25, items: [statement] },
    }))

    renderPage()
    expect(await screen.findByText('1 / 2')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Next' }))

    await waitFor(() =>
      expect(getEnterpriseSelfBills).toHaveBeenLastCalledWith({
        p: 2,
        page_size: 20,
      })
    )
    expect(await screen.findByText('2 / 2')).toBeInTheDocument()
  })

  test('shows the no-enterprise empty state and skips the bills request', async () => {
    getEnterpriseSelf.mockResolvedValue({ success: true, data: undefined })

    renderPage()

    expect(
      await screen.findByText('No enterprise credit account')
    ).toBeInTheDocument()
    expect(getEnterpriseSelfBills).not.toHaveBeenCalled()
  })

  test('shows the no-statements empty state', async () => {
    mockEnterprise()
    getEnterpriseSelfBills.mockResolvedValue({
      success: true,
      data: { page: 1, page_size: 20, total: 0, items: [] },
    })

    renderPage()

    expect(await screen.findByText('No statements yet')).toBeInTheDocument()
  })
})
