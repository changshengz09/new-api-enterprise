import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, test, vi } from 'vitest'

import type { EnterpriseOwnerCandidate } from '../../types'
import { EnterpriseOwnerSelect } from '../enterprise-owner-select'

const { getEnterpriseOwnerCandidates } = vi.hoisted(() => ({
  getEnterpriseOwnerCandidates: vi.fn(),
}))

vi.mock('../../api', () => ({ getEnterpriseOwnerCandidates }))

const alice: EnterpriseOwnerCandidate = {
  id: 7,
  username: 'alice',
  display_name: 'Alice Zhang',
  email: 'alice@example.com',
  status: 1,
  enterprise_id: 0,
  enterprise_name: '',
}

const bob: EnterpriseOwnerCandidate = {
  id: 8,
  username: 'bob',
  display_name: 'Bob Li',
  email: 'bob@example.com',
  status: 1,
  enterprise_id: 3,
  enterprise_name: 'Acme',
}

function renderSelect(value: EnterpriseOwnerCandidate | null = null) {
  const onValueChange = vi.fn()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EnterpriseOwnerSelect value={value} onValueChange={onValueChange} />
    </QueryClientProvider>
  )
  return { onValueChange }
}

function commandItem(label: string): HTMLElement {
  const item = screen
    .getByText(label)
    .closest<HTMLElement>('[data-slot="command-item"]')
  if (!item) {
    throw new Error(`Expected command item for "${label}"`)
  }
  return item
}

describe('EnterpriseOwnerSelect', () => {
  test('shows the selected owner and id without querying', () => {
    renderSelect(alice)

    expect(getEnterpriseOwnerCandidates).not.toHaveBeenCalled()
    const trigger = screen.getByRole('combobox')
    expect(trigger).toHaveTextContent('Alice Zhang (@alice)')
    expect(trigger).toHaveTextContent('#7')
  })

  test('disables users already bound to another enterprise', async () => {
    getEnterpriseOwnerCandidates.mockResolvedValue({
      success: true,
      data: { items: [alice, bob] },
    })
    const { onValueChange } = renderSelect()

    fireEvent.click(screen.getByRole('combobox'))
    expect(await screen.findByText('Alice Zhang (@alice)')).toBeInTheDocument()
    expect(
      screen.getByText('Already bound to enterprise Acme')
    ).toBeInTheDocument()

    const bobItem = commandItem('Bob Li (@bob)')
    expect(bobItem).toHaveAttribute('data-disabled', 'true')
    fireEvent.click(bobItem)
    expect(onValueChange).not.toHaveBeenCalled()

    fireEvent.click(commandItem('Alice Zhang (@alice)'))
    expect(onValueChange).toHaveBeenCalledWith(alice)
  })

  test('shows the empty state when no user matches', async () => {
    getEnterpriseOwnerCandidates.mockResolvedValue({
      success: true,
      data: { items: [] },
    })
    renderSelect()

    fireEvent.click(screen.getByRole('combobox'))
    expect(await screen.findByText('No matching users')).toBeInTheDocument()
  })
})
