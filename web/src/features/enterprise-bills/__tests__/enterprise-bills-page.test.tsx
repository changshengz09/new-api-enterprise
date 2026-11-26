import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { EnterpriseBills } from '../index'

const {
  getBills,
  getBill,
  getEnterpriseOptions,
  createBillDraft,
  issueBill,
  deleteBill,
  toastError,
} = vi.hoisted(() => ({
  getBills: vi.fn(),
  getBill: vi.fn(),
  getEnterpriseOptions: vi.fn(),
  createBillDraft: vi.fn(),
  issueBill: vi.fn(),
  deleteBill: vi.fn(),
  toastError: vi.fn(),
}))

vi.mock('../api', () => ({
  getBills,
  getBill,
  createBillDraft,
  deleteBill,
  issueBill,
  voidBill: vi.fn(),
  registerBillPayment: vi.fn(),
  downloadBillExport: vi.fn(),
}))

vi.mock('@/features/enterprises/api', () => ({ getEnterpriseOptions }))

vi.mock('sonner', () => ({
  toast: { error: toastError, success: vi.fn() },
}))

interface PageFixture {
  total?: number
  items?: Array<Record<string, unknown>>
  summary?: Record<string, number>
}

function renderPage(fixture: PageFixture = {}) {
  getBills.mockResolvedValue({
    success: true,
    data: {
      page: {
        page: 1,
        page_size: 20,
        total: fixture.total ?? 0,
        items: fixture.items ?? [],
      },
      summary: {
        total_statements: 0,
        total_cents: 0,
        paid_cents: 0,
        unpaid_cents: 0,
        ...fixture.summary,
      },
    },
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EnterpriseBills />
    </QueryClientProvider>
  )
}

async function openDraftDialog() {
  getEnterpriseOptions.mockResolvedValue({
    success: true,
    data: { items: [{ id: 3, name: 'Acme', code: 'AC' }] },
  })
  renderPage()
  await waitFor(() => expect(getBills).toHaveBeenCalled())
  fireEvent.click(screen.getAllByRole('button', { name: 'Generate draft' })[0])
  const dialog = await screen.findByRole('dialog')
  fireEvent.click(within(dialog).getByRole('combobox'))
  fireEvent.click(await screen.findByRole('option', { name: /Acme/ }))
  return dialog
}

async function openBillDetail(periodEnd: number) {
  const statement = {
    id: 7,
    statement_no: 'ST-ISSUE',
    enterprise_id: 3,
    period_start: periodEnd - 30 * 86400,
    period_end: periodEnd,
    period_start_day: 20261101,
    period_end_day: 20261201,
    status: 'draft',
    total_quota: 100,
    total_amount_cents: 1000,
    paid_amount_cents: 0,
    prepaid_applied_cents: 0,
    request_count: 1,
    issued_at: 0,
    due_at: 0,
    void_reason: '',
  }
  getBill.mockResolvedValue({
    success: true,
    data: { statement, items: [], payments: [] },
  })
  renderPage({ items: [statement] })
  await waitFor(() => expect(screen.getByText('ST-ISSUE')).toBeInTheDocument())
  fireEvent.click(screen.getByRole('button', { name: 'View details' }))
  const sheet = await screen.findByRole('dialog')
  await within(sheet).findByText('ST-ISSUE')
  return sheet
}

describe('EnterpriseBills page', () => {
  beforeEach(() => {
    createBillDraft.mockReset()
    getBill.mockReset()
    issueBill.mockReset()
    getEnterpriseOptions.mockReset()
    toastError.mockClear()
  })

  afterEach(() => {
    useSystemConfigStore
      .getState()
      .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  })

  test('filters by a selected enterprise instead of a manual ID', async () => {
    renderPage()

    await waitFor(() => expect(getBills).toHaveBeenCalled())
    expect(screen.getByText('All enterprises')).toBeInTheDocument()
    expect(
      screen.queryByPlaceholderText('Enterprise ID')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Filter' })
    ).not.toBeInTheDocument()
  })

  test('requires an enterprise selection before generating a draft', async () => {
    renderPage()

    fireEvent.click(
      screen.getAllByRole('button', { name: 'Generate draft' })[0]
    )
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Generate draft' })
    )

    expect(toastError).toHaveBeenCalledWith('Select an enterprise first')
  })

  test('submits the selected billing month as period_month', async () => {
    createBillDraft.mockResolvedValue({ success: true })
    const dialog = await openDraftDialog()

    fireEvent.change(within(dialog).getByLabelText('Billing period'), {
      target: { value: '2026-10' },
    })
    expect(
      within(dialog).getByText('2026-10-01 00:00:00 → 2026-10-31 23:59:59')
    ).toBeInTheDocument()

    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Generate draft' })
    )
    await waitFor(() =>
      expect(createBillDraft).toHaveBeenCalledWith({
        enterprise_id: 3,
        period_month: '2026-10',
      })
    )
  })

  test('falls back to the current billing cycle when no month is selected', async () => {
    createBillDraft.mockResolvedValue({ success: true })
    const dialog = await openDraftDialog()

    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Generate draft' })
    )
    await waitFor(() =>
      expect(createBillDraft).toHaveBeenCalledWith({ enterprise_id: 3 })
    )
  })

  test('renders summary and statement amounts in the same display currency', async () => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    })
    renderPage({
      total: 1,
      summary: {
        total_statements: 1,
        total_cents: 10_000,
        paid_cents: 0,
        unpaid_cents: 0,
      },
      items: [
        {
          id: 1,
          statement_no: 'ST-2026-0001',
          enterprise_id: 3,
          enterprise_name: 'Acme',
          period_start_day: 20260101,
          period_end_day: 20260131,
          status: 'issued',
          total_amount_cents: 10_000,
          paid_amount_cents: 0,
          exchange_rate: 1,
          due_at: 0,
        },
      ],
    })

    await waitFor(() => expect(getBills).toHaveBeenCalled())

    // 统计卡「Total billed」与列表行「Total amount」必须同为换算后的 ¥700，
    // 不能出现一边 ¥700（已换算）另一边 ¥100（未换算）的混用。
    expect(await screen.findAllByText('¥700')).toHaveLength(2)
  })

  test('only draft statements offer deletion and it requires confirmation', async () => {
    deleteBill.mockResolvedValue({ success: true })
    renderPage({
      total: 2,
      items: [
        {
          id: 1,
          statement_no: 'ST-DRAFT',
          enterprise_id: 3,
          status: 'draft',
          period_start_day: 20260101,
          period_end_day: 20260131,
          total_amount_cents: 1000,
          paid_amount_cents: 0,
          due_at: 0,
        },
        {
          id: 2,
          statement_no: 'ST-ISSUED',
          enterprise_id: 3,
          status: 'issued',
          period_start_day: 20260201,
          period_end_day: 20260228,
          total_amount_cents: 2000,
          paid_amount_cents: 0,
          due_at: 0,
        },
      ],
    })

    await waitFor(() =>
      expect(screen.getByText('ST-DRAFT')).toBeInTheDocument()
    )
    const deleteButtons = screen.getAllByRole('button', {
      name: 'Delete draft',
    })
    expect(deleteButtons).toHaveLength(1)

    fireEvent.click(deleteButtons[0])
    const dialog = await screen.findByRole('alertdialog')
    expect(within(dialog).getByText('Delete draft')).toBeInTheDocument()
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))

    await waitFor(() => expect(deleteBill).toHaveBeenCalledWith(1))
  })

  test('disables issuing a draft until its billing period ends', async () => {
    const now = Math.floor(Date.now() / 1000)
    const sheet = await openBillDetail(now + 86400)
    const issueButton = within(sheet).getByRole('button', {
      name: 'Issue statement',
    })

    expect(issueButton).toBeDisabled()
    expect(
      within(sheet).getByText(
        'Only statements for past billing periods can be issued'
      )
    ).toBeInTheDocument()
    fireEvent.click(issueButton)
    expect(issueBill).not.toHaveBeenCalled()
  })

  test('allows issuing a draft once its billing period has ended', async () => {
    issueBill.mockResolvedValue({ success: true })
    const now = Math.floor(Date.now() / 1000)
    const sheet = await openBillDetail(now - 86400)
    const issueButton = within(sheet).getByRole('button', {
      name: 'Issue statement',
    })

    expect(issueButton).toBeEnabled()
    fireEvent.click(issueButton)
    await waitFor(() => expect(issueBill).toHaveBeenCalledWith(7))
  })
})
