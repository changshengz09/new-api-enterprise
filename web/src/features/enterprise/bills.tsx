import { useQuery } from '@tanstack/react-query'
import { Download, ReceiptText } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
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
import {
  billStatusMeta,
  formatCents,
  formatDateTime,
  formatPeriod,
} from '@/features/enterprise-bills/lib'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  downloadEnterpriseSelfBillExport,
  getEnterpriseSelf,
  getEnterpriseSelfBills,
} from './api'
import { NoEnterpriseCard } from './components/no-enterprise-card'
import { SelfBillDetailSheet } from './components/self-bill-detail-sheet'

const PAGE_SIZE = 20

export function EnterpriseSelfBills() {
  const { t } = useTranslation()
  // 订阅展示配置：切换「货币与展示」后账单金额需要立即按新口径重渲染。
  useSystemConfigStore((state) => state.config.currency)
  const [page, setPage] = useState(1)
  const [detailId, setDetailId] = useState<number | null>(null)

  const summaryQuery = useQuery({
    queryKey: ['enterprise-self'],
    queryFn: async () => {
      const result = requireServerSuccess(await getEnterpriseSelf())
      return result.data ?? null
    },
    retry: false,
  })

  const billsQuery = useQuery({
    queryKey: ['enterprise-self-bills', page, PAGE_SIZE],
    enabled: !!summaryQuery.data,
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterpriseSelfBills({ p: page, page_size: PAGE_SIZE })
      )
      return result.data ?? null
    },
    // 翻页时保留上一页数据，避免表格闪烁。
    placeholderData: (prev) => prev,
  })

  if (summaryQuery.isLoading) {
    return (
      <div className='text-muted-foreground p-6 text-sm'>{t('Loading...')}</div>
    )
  }
  if (!summaryQuery.data) {
    return <NoEnterpriseCard />
  }

  const items = billsQuery.data?.items || []
  const total = billsQuery.data?.total || 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Enterprise bills')}</SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex h-full min-h-0 flex-col gap-4'>
          <div className='border-border/60 bg-card overflow-hidden rounded-xl border'>
            <div className='overflow-x-auto'>
              <Table>
                <TableHeader>
                  <TableRow className='hover:bg-transparent'>
                    <TableHead>{t('Statement')}</TableHead>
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
                    <TableHead className='text-right'>{t('Actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {billsQuery.isLoading && (
                    <TableRow>
                      <TableCell
                        colSpan={7}
                        className='text-muted-foreground h-32 text-center text-sm'
                      >
                        {t('Loading...')}
                      </TableCell>
                    </TableRow>
                  )}
                  {!billsQuery.isLoading && items.length === 0 && (
                    <TableRow>
                      <TableCell
                        colSpan={7}
                        className='text-muted-foreground h-32 text-center text-sm'
                      >
                        {t('No statements yet')}
                      </TableCell>
                    </TableRow>
                  )}
                  {!billsQuery.isLoading &&
                    items.map((statement) => {
                      const meta = billStatusMeta(statement.status)
                      return (
                        <TableRow key={statement.id}>
                          <TableCell className='font-mono text-xs'>
                            {statement.statement_no}
                          </TableCell>
                          <TableCell className='text-muted-foreground hidden text-sm md:table-cell'>
                            {formatPeriod(
                              statement.period_start_day,
                              statement.period_end_day
                            )}
                          </TableCell>
                          <TableCell>
                            <span
                              className={cn(
                                'inline-flex h-5 items-center rounded-full border px-2 text-xs font-medium',
                                meta.className
                              )}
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
                                      onClick={() => setDetailId(statement.id)}
                                    />
                                  }
                                >
                                  <ReceiptText className='size-4' />
                                </TooltipTrigger>
                                <TooltipContent>
                                  {t('View details')}
                                </TooltipContent>
                              </Tooltip>
                              <Tooltip>
                                <TooltipTrigger
                                  render={
                                    <Button
                                      variant='ghost'
                                      size='icon-sm'
                                      aria-label={t('Export')}
                                      onClick={() =>
                                        downloadEnterpriseSelfBillExport(
                                          statement.id,
                                          statement.statement_no
                                        ).catch(handleServerError)
                                      }
                                    />
                                  }
                                >
                                  <Download className='size-4' />
                                </TooltipTrigger>
                                <TooltipContent>{t('Export')}</TooltipContent>
                              </Tooltip>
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

        <SelfBillDetailSheet
          billId={detailId}
          onOpenChange={(open) => !open && setDetailId(null)}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
