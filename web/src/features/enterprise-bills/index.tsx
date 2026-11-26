import { useQuery } from '@tanstack/react-query'
import {
  Download,
  FilePlus2,
  ReceiptText,
  RefreshCw,
  Trash2,
  X,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { EnterpriseSelect } from '@/features/enterprises/components/enterprise-select'
import type { EnterpriseOption } from '@/features/enterprises/types'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  createBillDraft,
  deleteBill,
  downloadBillExport,
  getBills,
} from './api'
import { BillDetailSheet } from './components/bill-detail-sheet'
import {
  BILL_STATUS,
  BILL_STATUS_OPTIONS,
  billStatusMeta,
  formatCents,
  formatDateTime,
  formatPeriod,
} from './lib'
import type { BillingStatement } from './types'

export function EnterpriseBills() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const isRoot = (user?.role ?? 0) >= ROLE.SUPER_ADMIN
  // 订阅展示配置：切换「货币与展示」后金额需要立即按新口径重渲染。
  useSystemConfigStore((state) => state.config.currency)

  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [enterpriseFilter, setEnterpriseFilter] =
    useState<EnterpriseOption | null>(null)
  const [status, setStatus] = useState('all')
  const [detailId, setDetailId] = useState<number | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [draftEnterprise, setDraftEnterprise] =
    useState<EnterpriseOption | null>(null)
  const [draftEnterpriseMissing, setDraftEnterpriseMissing] = useState(false)
  const [draftMonth, setDraftMonth] = useState('')
  const [creating, setCreating] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<BillingStatement | null>(
    null
  )
  const [deleting, setDeleting] = useState(false)

  const query = useQuery({
    queryKey: [
      'enterprise-bills',
      page,
      pageSize,
      enterpriseFilter?.id,
      status,
    ],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getBills({
          p: page,
          page_size: pageSize,
          enterprise_id: enterpriseFilter?.id,
          status: status === 'all' ? undefined : status,
        })
      )
      return result.data
    },
    placeholderData: (prev) => prev,
  })

  const items = query.data?.page.items || []
  const total = query.data?.page.total || 0
  const summary = query.data?.summary
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  const now = new Date()
  const currentMonth = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  const [draftYear, draftMonthNumber] = draftMonth.split('-')
  const draftMonthDays = draftMonth
    ? new Date(
        Date.UTC(Number(draftYear), Number(draftMonthNumber), 0)
      ).getUTCDate()
    : 0
  const draftMonthRange = draftMonthDays
    ? `${draftMonth}-01 00:00:00 → ${draftMonth}-${String(draftMonthDays).padStart(2, '0')} 23:59:59`
    : ''

  const submitDraft = async () => {
    if (!draftEnterprise) {
      setDraftEnterpriseMissing(true)
      toast.error(t('Select an enterprise first'))
      return
    }
    setCreating(true)
    try {
      const res = await createBillDraft({
        enterprise_id: draftEnterprise.id,
        ...(draftMonth ? { period_month: draftMonth } : {}),
      })
      if (res.success) {
        toast.success(t('Draft generated'))
        setCreateOpen(false)
        setDraftEnterprise(null)
        setDraftEnterpriseMissing(false)
        setDraftMonth('')
        query.refetch()
      } else {
        handleServerError(res)
      }
    } catch (error) {
      handleServerError(error)
    } finally {
      setCreating(false)
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      const res = await deleteBill(deleteTarget.id)
      if (res.success) {
        toast.success(t('Operation succeeded'))
        setDeleteTarget(null)
        setDetailId(null)
        query.refetch()
      } else {
        handleServerError(res)
      }
    } catch (error) {
      handleServerError(error)
    } finally {
      setDeleting(false)
    }
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('Enterprise bills')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={query.isFetching}
              onClick={() => query.refetch()}
            >
              <RefreshCw
                className={`size-4 ${query.isFetching ? 'animate-spin' : ''}`}
              />
              {t('Refresh')}
            </Button>
            <Button size='sm' onClick={() => setCreateOpen(true)}>
              <FilePlus2 className='size-4' />
              {t('Generate draft')}
            </Button>
          </div>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='flex h-full min-h-0 flex-col gap-4'>
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4'>
              <MiniStat
                label={t('Statements')}
                value={String(summary?.total_statements || 0)}
              />
              <MiniStat
                label={t('Total billed')}
                value={formatCents(summary?.total_cents)}
              />
              <MiniStat
                label={t('Collected')}
                value={formatCents(summary?.paid_cents)}
                tone='text-emerald-600'
              />
              <MiniStat
                label={t('Outstanding')}
                value={formatCents(summary?.unpaid_cents)}
                tone='text-amber-600'
              />
            </div>

            <div className='flex flex-wrap items-center gap-2'>
              <EnterpriseSelect
                value={enterpriseFilter}
                onValueChange={(option) => {
                  setPage(1)
                  setEnterpriseFilter(option)
                }}
                placeholder={t('All enterprises')}
                allowClear
                className='w-64'
              />
              <Select
                items={[
                  { value: 'all', label: t('All statuses') },
                  ...BILL_STATUS_OPTIONS.map((option) => ({
                    value: option.value,
                    label: t(option.label),
                  })),
                ]}
                value={status}
                onValueChange={(value) => {
                  setPage(1)
                  setStatus(String(value))
                }}
              >
                <SelectTrigger className='w-40'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('All statuses')}</SelectItem>
                  {BILL_STATUS_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {t(option.label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            <div className='border-border/60 bg-card overflow-hidden rounded-xl border'>
              <div className='overflow-x-auto'>
                <Table>
                  <TableHeader>
                    <TableRow className='hover:bg-transparent'>
                      <TableHead>{t('Statement')}</TableHead>
                      <TableHead>{t('Enterprise')}</TableHead>
                      <TableHead className='hidden md:table-cell'>
                        {t('Billing period')}
                      </TableHead>
                      <TableHead>{t('Status')}</TableHead>
                      <TableHead className='text-right'>
                        {t('Total amount')}
                      </TableHead>
                      <TableHead className='hidden text-right lg:table-cell'>
                        {t('Paid amount')}
                      </TableHead>
                      <TableHead className='hidden lg:table-cell'>
                        {t('Due at')}
                      </TableHead>
                      <TableHead className='text-right'>
                        {t('Actions')}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {query.isLoading && (
                      <TableRow>
                        <TableCell
                          colSpan={8}
                          className='text-muted-foreground h-32 text-center text-sm'
                        >
                          {t('Loading...')}
                        </TableCell>
                      </TableRow>
                    )}
                    {!query.isLoading && items.length === 0 && (
                      <TableRow>
                        <TableCell
                          colSpan={8}
                          className='text-muted-foreground h-32 text-center text-sm'
                        >
                          {t('No statements yet')}
                        </TableCell>
                      </TableRow>
                    )}
                    {!query.isLoading &&
                      items.length > 0 &&
                      items.map((statement) => {
                        const meta = billStatusMeta(statement.status)
                        return (
                          <TableRow key={statement.id}>
                            <TableCell className='font-mono text-xs'>
                              {statement.statement_no}
                            </TableCell>
                            <TableCell>
                              {statement.enterprise_name ? (
                                <div className='min-w-0'>
                                  <div className='truncate font-medium'>
                                    {statement.enterprise_name}
                                  </div>
                                  <div className='text-muted-foreground text-xs tabular-nums'>
                                    {statement.enterprise_code
                                      ? `${statement.enterprise_code} · `
                                      : ''}
                                    #{statement.enterprise_id}
                                  </div>
                                </div>
                              ) : (
                                <span className='tabular-nums'>
                                  #{statement.enterprise_id}
                                </span>
                              )}
                            </TableCell>
                            <TableCell className='text-muted-foreground hidden text-sm md:table-cell'>
                              {formatPeriod(
                                statement.period_start_day,
                                statement.period_end_day
                              )}
                            </TableCell>
                            <TableCell>
                              <span
                                className={`inline-flex h-5 items-center rounded-full border px-2 text-xs font-medium ${meta.className}`}
                              >
                                {meta.label}
                              </span>
                            </TableCell>
                            <TableCell className='text-right text-sm font-medium tabular-nums'>
                              {formatCents(statement.total_amount_cents)}
                            </TableCell>
                            <TableCell className='text-muted-foreground hidden text-right text-sm tabular-nums lg:table-cell'>
                              {formatCents(statement.paid_amount_cents)}
                            </TableCell>
                            <TableCell className='text-muted-foreground hidden text-sm lg:table-cell'>
                              {formatDateTime(statement.due_at)}
                            </TableCell>
                            <TableCell>
                              <div className='flex items-center justify-end gap-1'>
                                <Tooltip>
                                  <TooltipTrigger
                                    render={
                                      <Button
                                        variant='ghost'
                                        size='icon-sm'
                                        aria-label={t('View details')}
                                        onClick={() =>
                                          setDetailId(statement.id)
                                        }
                                      />
                                    }
                                  >
                                    <ReceiptText className='size-4' />
                                  </TooltipTrigger>
                                  <TooltipContent>
                                    {t('View details')}
                                  </TooltipContent>
                                </Tooltip>
                                <Button
                                  variant='ghost'
                                  size='icon-sm'
                                  aria-label={t('Export')}
                                  onClick={() =>
                                    downloadBillExport(
                                      statement.id,
                                      statement.statement_no
                                    ).catch(handleServerError)
                                  }
                                >
                                  <Download className='size-4' />
                                </Button>
                                {statement.status === BILL_STATUS.DRAFT ? (
                                  <Tooltip>
                                    <TooltipTrigger
                                      render={
                                        <Button
                                          variant='ghost'
                                          size='icon-sm'
                                          className='text-destructive hover:text-destructive'
                                          aria-label={t('Delete draft')}
                                          onClick={() =>
                                            setDeleteTarget(statement)
                                          }
                                        />
                                      }
                                    >
                                      <Trash2 className='size-4' />
                                    </TooltipTrigger>
                                    <TooltipContent>
                                      {t('Delete draft')}
                                    </TooltipContent>
                                  </Tooltip>
                                ) : null}
                              </div>
                            </TableCell>
                          </TableRow>
                        )
                      })}
                  </TableBody>
                </Table>
              </div>
            </div>

            <div className='flex items-center justify-between gap-2 px-1'>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {t('{{count}} statements', { count: total })}
              </span>
              <div className='flex items-center gap-2'>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={page <= 1}
                  onClick={() => setPage(page - 1)}
                >
                  {t('Previous page')}
                </Button>
                <span className='text-muted-foreground text-xs tabular-nums'>
                  {page} / {totalPages}
                </span>
                <Button
                  variant='outline'
                  size='sm'
                  disabled={page >= totalPages}
                  onClick={() => setPage(page + 1)}
                >
                  {t('Next page')}
                </Button>
              </div>
            </div>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <Dialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open)
          if (!open) setDraftEnterpriseMissing(false)
        }}
      >
        <DialogContent className='sm:max-w-md'>
          <DialogHeader>
            <DialogTitle>{t('Generate billing draft')}</DialogTitle>
            <DialogDescription>
              {t(
                'The draft aggregates the daily ledger of the selected period. Leave the period empty to use the current billing cycle.'
              )}
            </DialogDescription>
          </DialogHeader>
          <div className='space-y-3'>
            <label className='space-y-1.5'>
              <span className='text-sm font-medium'>{t('Enterprise')}</span>
              <EnterpriseSelect
                value={draftEnterprise}
                onValueChange={(option) => {
                  setDraftEnterprise(option)
                  setDraftEnterpriseMissing(false)
                }}
                invalid={draftEnterpriseMissing && !draftEnterprise}
              />
            </label>
            <div className='space-y-1.5'>
              <span className='text-sm font-medium'>{t('Billing period')}</span>
              <div className='flex items-center gap-2'>
                <Input
                  aria-label={t('Billing period')}
                  type='month'
                  value={draftMonth}
                  max={currentMonth}
                  onChange={(event) => setDraftMonth(event.target.value)}
                />
                {draftMonth ? (
                  <Button
                    type='button'
                    variant='outline'
                    size='icon-sm'
                    aria-label={t('Clear')}
                    onClick={() => setDraftMonth('')}
                  >
                    <X className='size-4' />
                  </Button>
                ) : null}
              </div>
              {draftMonthRange ? (
                <p className='text-muted-foreground text-xs tabular-nums'>
                  {draftMonthRange}
                </p>
              ) : null}
            </div>
          </div>
          <DialogFooter>
            <Button variant='outline' onClick={() => setCreateOpen(false)}>
              {t('Cancel')}
            </Button>
            <Button onClick={submitDraft} disabled={creating}>
              {t('Generate draft')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <BillDetailSheet
        billId={detailId}
        onOpenChange={(open) => !open && setDetailId(null)}
        onChanged={() => query.refetch()}
        onDelete={setDeleteTarget}
        isRoot={isRoot}
      />

      <ConfirmDialog
        open={!!deleteTarget}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
        title={t('Delete draft')}
        desc={t(
          'This draft will be permanently deleted. You can regenerate it from the same billing period.'
        )}
        confirmText={t('Delete')}
        destructive
        isLoading={deleting}
        handleConfirm={confirmDelete}
      />
    </>
  )
}

function MiniStat({
  label,
  value,
  tone = '',
}: {
  label: string
  value: string
  tone?: string
}) {
  return (
    <Card className='border-border/60'>
      <CardContent className='p-4'>
        <div className='text-muted-foreground text-xs'>{label}</div>
        <div className={`mt-1 text-xl font-semibold tabular-nums ${tone}`}>
          {value}
        </div>
      </CardContent>
    </Card>
  )
}
