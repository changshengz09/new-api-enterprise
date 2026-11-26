import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import type * as React from 'react'
import { describe, expect, test, vi } from 'vitest'

import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'

import type { EnterpriseOption } from '../../types'
import { EnterpriseSelect } from '../enterprise-select'

const { getEnterpriseOptions } = vi.hoisted(() => ({
  getEnterpriseOptions: vi.fn(),
}))

vi.mock('../../api', () => ({ getEnterpriseOptions }))

const acme: EnterpriseOption = {
  id: 12,
  name: 'Acme Cloud',
  code: 'ACME',
  status: 1,
  billing_mode: 'postpaid',
}

const beta: EnterpriseOption = {
  id: 13,
  name: 'Beta Media',
  code: 'BETA',
  status: 1,
  billing_mode: 'prepaid',
}

function renderSelect(
  props: Partial<React.ComponentProps<typeof EnterpriseSelect>> = {}
) {
  const onValueChange = vi.fn()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <EnterpriseSelect
        value={props.value ?? null}
        onValueChange={props.onValueChange ?? onValueChange}
        allowClear={props.allowClear}
      />
    </QueryClientProvider>
  )
  return {
    onValueChange: props.onValueChange ?? onValueChange,
  }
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

describe('EnterpriseSelect', () => {
  test('shows the selected enterprise without querying', () => {
    renderSelect({ value: acme })

    expect(getEnterpriseOptions).not.toHaveBeenCalled()
    const trigger = screen.getByRole('combobox')
    expect(trigger).toHaveTextContent('Acme Cloud')
    expect(trigger).toHaveTextContent('ACME · #12')
  })

  test('loads options on open and reports the selected enterprise', async () => {
    getEnterpriseOptions.mockResolvedValue({
      success: true,
      data: { items: [acme, beta] },
    })
    const { onValueChange } = renderSelect()

    expect(getEnterpriseOptions).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('combobox'))
    expect(await screen.findByText('Acme Cloud')).toBeInTheDocument()
    expect(screen.getByText('Beta Media')).toBeInTheDocument()

    fireEvent.click(commandItem('Beta Media'))
    expect(onValueChange).toHaveBeenCalledWith(beta)
  })

  test('clears the filter when all enterprises is selected', async () => {
    getEnterpriseOptions.mockResolvedValue({
      success: true,
      data: { items: [acme] },
    })
    const { onValueChange } = renderSelect({ value: acme, allowClear: true })

    fireEvent.click(screen.getByRole('combobox'))
    expect(await screen.findByText('All enterprises')).toBeInTheDocument()

    fireEvent.click(commandItem('All enterprises'))
    expect(onValueChange).toHaveBeenCalledWith(null)
  })

  test('shows the empty state when no enterprise matches', async () => {
    getEnterpriseOptions.mockResolvedValue({
      success: true,
      data: { items: [] },
    })
    renderSelect()

    fireEvent.click(screen.getByRole('combobox'))
    expect(
      await screen.findByText('No matching enterprises')
    ).toBeInTheDocument()
  })

  test('selects an enterprise inside a modal dialog', async () => {
    getEnterpriseOptions.mockResolvedValue({
      success: true,
      data: { items: [acme] },
    })
    const onValueChange = vi.fn()
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    render(
      <QueryClientProvider client={client}>
        <Dialog open>
          <DialogContent>
            <DialogTitle>Generate billing draft</DialogTitle>
            <EnterpriseSelect value={null} onValueChange={onValueChange} />
          </DialogContent>
        </Dialog>
      </QueryClientProvider>
    )

    fireEvent.click(screen.getByRole('combobox'))
    expect(await screen.findByText('Acme Cloud')).toBeInTheDocument()

    fireEvent.click(commandItem('Acme Cloud'))
    expect(onValueChange).toHaveBeenCalledWith(acme)
  })
})
