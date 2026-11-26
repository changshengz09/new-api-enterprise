import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Plus, RefreshCw, Search } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getEnterprises } from './api'
import {
  EnterpriseCreditDialog,
  EnterpriseModeDialog,
  EnterpriseStatusDialog,
} from './components/enterprise-actions'
import { EnterpriseFormSheet } from './components/enterprise-form-sheet'
import { EnterpriseStatCards } from './components/enterprise-stat-cards'
import { EnterpriseTable } from './components/enterprise-table'
import { ENTERPRISE_STATUS_OPTIONS } from './lib'
import type { Enterprise, EnterpriseOwner } from './types'

const usageRanges = [
  { value: 'all', label: 'All usage', min: 0, max: 0 },
  { value: 'healthy', label: 'Below 80%', min: 0, max: 80 },
  { value: 'warning', label: '80% - 100%', min: 80, max: 100 },
  { value: 'over', label: 'Over 100%', min: 100, max: 0 },
]

export function Enterprises() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const user = useAuthStore((state) => state.auth.user)
  const isRoot = (user?.role ?? 0) >= ROLE.SUPER_ADMIN

  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const [mode, setMode] = useState('all')
  const [status, setStatus] = useState('all')
  const [usage, setUsage] = useState('all')

  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Enterprise | null>(null)
  const [editingOwner, setEditingOwner] = useState<EnterpriseOwner | null>(null)
  const [creditTarget, setCreditTarget] = useState<Enterprise | null>(null)
  const [modeTarget, setModeTarget] = useState<Enterprise | null>(null)
  const [statusTarget, setStatusTarget] = useState<Enterprise | null>(null)

  const range =
    usageRanges.find((item) => item.value === usage) || usageRanges[0]

  const query = useQuery({
    queryKey: ['enterprises', page, pageSize, keyword, mode, status, usage],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterprises({
          p: page,
          page_size: pageSize,
          keyword: keyword || undefined,
          billing_mode: mode === 'all' ? undefined : mode,
          status: status === 'all' ? undefined : Number(status),
          min_usage: range.min || undefined,
          max_usage: range.max || undefined,
        })
      )
      return result.data
    },
    placeholderData: (prev) => prev,
  })

  const items = query.data?.page.items || []
  const total = query.data?.page.total || 0

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Enterprises')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              onClick={() => query.refetch()}
              disabled={query.isFetching}
            >
              <RefreshCw
                className={`size-4 ${query.isFetching ? 'animate-spin' : ''}`}
              />
              {t('Refresh')}
            </Button>
            <Button
              size='sm'
              onClick={() => {
                setEditing(null)
                setEditingOwner(null)
                setFormOpen(true)
              }}
            >
              <Plus className='size-4' />
              {t('Create enterprise')}
            </Button>
          </div>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='flex h-full min-h-0 flex-col gap-4'>
            <EnterpriseStatCards
              stats={query.data?.stats}
              loading={query.isLoading}
            />

            <div className='flex flex-wrap items-center gap-2'>
              <div className='relative min-w-[220px] flex-1'>
                <Search className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2' />
                <Input
                  value={keywordInput}
                  placeholder={t('Search by name or code')}
                  className='pl-8'
                  onChange={(event) => setKeywordInput(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      setPage(1)
                      setKeyword(keywordInput.trim())
                    }
                  }}
                />
              </div>
              <Select
                items={[
                  { value: 'all', label: t('All modes') },
                  { value: 'prepaid', label: t('Prepaid') },
                  { value: 'postpaid', label: t('Postpaid') },
                ]}
                value={mode}
                onValueChange={(value) => {
                  setPage(1)
                  setMode(String(value))
                }}
              >
                <SelectTrigger className='w-36'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('All modes')}</SelectItem>
                  <SelectItem value='prepaid'>{t('Prepaid')}</SelectItem>
                  <SelectItem value='postpaid'>{t('Postpaid')}</SelectItem>
                </SelectContent>
              </Select>
              <Select
                items={[
                  { value: 'all', label: t('All statuses') },
                  ...ENTERPRISE_STATUS_OPTIONS.map((option) => ({
                    value: String(option.value),
                    label: t(option.label),
                  })),
                ]}
                value={status}
                onValueChange={(value) => {
                  setPage(1)
                  setStatus(String(value))
                }}
              >
                <SelectTrigger className='w-36'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('All statuses')}</SelectItem>
                  {ENTERPRISE_STATUS_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={String(option.value)}>
                      {t(option.label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                items={usageRanges.map((item) => ({
                  value: item.value,
                  label: t(item.label),
                }))}
                value={usage}
                onValueChange={(value) => {
                  setPage(1)
                  setUsage(String(value))
                }}
              >
                <SelectTrigger className='w-40'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {usageRanges.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {t(item.label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                variant='secondary'
                size='sm'
                onClick={() => {
                  setPage(1)
                  setKeyword(keywordInput.trim())
                }}
              >
                {t('Search')}
              </Button>
            </div>

            <EnterpriseTable
              items={items}
              loading={query.isLoading}
              page={page}
              pageSize={pageSize}
              total={total}
              isRoot={isRoot}
              onPageChange={setPage}
              onDetail={(enterprise) =>
                navigate({
                  to: '/enterprises/$enterpriseId',
                  params: { enterpriseId: String(enterprise.id) },
                })
              }
              onEdit={(enterprise, owner) => {
                setEditing(enterprise)
                setEditingOwner(owner ?? null)
                setFormOpen(true)
              }}
              onCredit={setCreditTarget}
              onMode={setModeTarget}
              onStatus={setStatusTarget}
            />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <EnterpriseFormSheet
        open={formOpen}
        onOpenChange={setFormOpen}
        enterprise={editing}
        owner={editingOwner}
        onSaved={() => query.refetch()}
      />
      <EnterpriseCreditDialog
        enterprise={creditTarget}
        onOpenChange={(open) => !open && setCreditTarget(null)}
        onDone={() => query.refetch()}
      />
      <EnterpriseModeDialog
        enterprise={modeTarget}
        onOpenChange={(open) => !open && setModeTarget(null)}
        onDone={() => query.refetch()}
      />
      <EnterpriseStatusDialog
        enterprise={statusTarget}
        onOpenChange={(open) => !open && setStatusTarget(null)}
        onDone={() => query.refetch()}
      />
    </>
  )
}
