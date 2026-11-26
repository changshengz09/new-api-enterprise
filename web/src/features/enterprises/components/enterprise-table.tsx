import {
  ArrowLeftRight,
  Ban,
  CheckCircle2,
  Landmark,
  ReceiptText,
  Pencil,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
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
import { formatQuota } from '@/lib/format'

import {
  billingModeLabel,
  ENTERPRISE_STATUS_ENABLED,
  enterpriseOccupied,
  enterpriseOwnerLabel,
  enterpriseStatusMeta,
  formatDiscount,
  usagePercent,
  usageTone,
} from '../lib'
import type { Enterprise, EnterpriseListItem, EnterpriseOwner } from '../types'

interface Props {
  items: EnterpriseListItem[]
  loading: boolean
  page: number
  pageSize: number
  total: number
  isRoot: boolean
  onPageChange: (page: number) => void
  onDetail: (enterprise: Enterprise) => void
  onEdit: (enterprise: Enterprise, owner?: EnterpriseOwner | null) => void
  onCredit: (enterprise: Enterprise) => void
  onMode: (enterprise: Enterprise) => void
  onStatus: (enterprise: Enterprise) => void
}

export function EnterpriseTable({
  items,
  loading,
  page,
  pageSize,
  total,
  isRoot,
  onPageChange,
  onDetail,
  onEdit,
  onCredit,
  onMode,
  onStatus,
}: Props) {
  const { t } = useTranslation()
  const totalPages = Math.max(1, Math.ceil(total / Math.max(pageSize, 1)))

  return (
    <div className='flex min-h-0 flex-1 flex-col gap-3'>
      <div className='border-border/60 bg-card overflow-hidden rounded-xl border'>
        <div className='overflow-x-auto'>
          <Table>
            <TableHeader>
              <TableRow className='hover:bg-transparent'>
                <TableHead className='min-w-[220px]'>
                  {t('Enterprise')}
                </TableHead>
                <TableHead className='hidden md:table-cell'>
                  {t('Owner')}
                </TableHead>
                <TableHead>{t('Billing mode')}</TableHead>
                <TableHead className='text-right'>
                  {t('Credit limit')}
                </TableHead>
                <TableHead className='min-w-[180px]'>
                  {t('Occupancy')}
                </TableHead>
                <TableHead className='hidden text-right lg:table-cell'>
                  {t('Available')}
                </TableHead>
                <TableHead className='hidden text-right xl:table-cell'>
                  {t('Discount')}
                </TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead className='text-right'>{t('Actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {loading && (
                <TableRow>
                  <TableCell
                    colSpan={9}
                    className='text-muted-foreground h-32 text-center text-sm'
                  >
                    {t('Loading...')}
                  </TableCell>
                </TableRow>
              )}
              {!loading && items.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={9}
                    className='text-muted-foreground h-32 text-center text-sm'
                  >
                    {t(
                      'No enterprises yet. Create one to start postpaid billing.'
                    )}
                  </TableCell>
                </TableRow>
              )}
              {!loading &&
                items.length > 0 &&
                items.map(({ enterprise, available_quota, owner }) => {
                  const status = enterpriseStatusMeta(enterprise.status)
                  const enabled =
                    enterprise.status === ENTERPRISE_STATUS_ENABLED
                  const statusActionLabel = enabled ? t('Suspend') : t('Resume')
                  const used = enterpriseOccupied(enterprise)
                  const percent = usagePercent(
                    enterprise.credit_used_snapshot || 0,
                    enterprise.billed_unpaid || 0,
                    enterprise.credit_limit
                  )
                  return (
                    <TableRow key={enterprise.id}>
                      <TableCell>
                        <div className='min-w-0'>
                          <div className='truncate font-medium'>
                            {enterprise.name}
                          </div>
                          <div className='text-muted-foreground truncate font-mono text-xs'>
                            {enterprise.code}
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className='hidden md:table-cell'>
                        {owner ? (
                          <div className='max-w-[200px] min-w-0'>
                            <div className='truncate text-sm'>
                              {enterpriseOwnerLabel(owner)}
                            </div>
                            <div className='text-muted-foreground truncate font-mono text-xs'>
                              #{enterprise.user_id}
                            </div>
                          </div>
                        ) : (
                          <span className='text-muted-foreground text-sm tabular-nums'>
                            #{enterprise.user_id}
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge
                          variant='outline'
                          className={
                            enterprise.billing_mode === 'postpaid'
                              ? 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-400'
                              : ''
                          }
                        >
                          {billingModeLabel(enterprise.billing_mode)}
                        </Badge>
                      </TableCell>
                      <TableCell className='text-right text-sm tabular-nums'>
                        {formatQuota(enterprise.credit_limit || 0)}
                      </TableCell>
                      <TableCell>
                        <div className='space-y-1.5'>
                          <div className='flex items-center justify-between gap-2 text-xs'>
                            <span className='font-medium tabular-nums'>
                              {formatQuota(used)}
                            </span>
                            <span className='text-muted-foreground tabular-nums'>
                              {enterprise.credit_limit > 0
                                ? `${percent.toFixed(0)}%`
                                : '—'}
                            </span>
                          </div>
                          <div className='bg-muted h-1.5 w-full overflow-hidden rounded-full'>
                            <div
                              className={`h-full rounded-full transition-all ${usageTone(percent)}`}
                              style={{ width: `${Math.min(percent, 100)}%` }}
                            />
                          </div>
                        </div>
                      </TableCell>
                      <TableCell
                        className={`hidden text-right text-sm tabular-nums lg:table-cell ${
                          available_quota < 0 ? 'text-red-600' : ''
                        }`}
                      >
                        {formatQuota(available_quota || 0)}
                      </TableCell>
                      <TableCell className='text-muted-foreground hidden text-right text-sm tabular-nums xl:table-cell'>
                        {formatDiscount(enterprise.discount_permille)}
                      </TableCell>
                      <TableCell>
                        <span
                          className={`inline-flex h-5 items-center rounded-full border px-2 text-xs font-medium ${status.className}`}
                        >
                          {status.label}
                        </span>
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
                                  onClick={() => onDetail(enterprise)}
                                />
                              }
                            >
                              <ReceiptText className='size-4' />
                            </TooltipTrigger>
                            <TooltipContent>{t('View details')}</TooltipContent>
                          </Tooltip>
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  variant='ghost'
                                  size='icon-sm'
                                  aria-label={t('Edit')}
                                  onClick={() => onEdit(enterprise, owner)}
                                />
                              }
                            >
                              <Pencil className='size-4' />
                            </TooltipTrigger>
                            <TooltipContent>{t('Edit')}</TooltipContent>
                          </Tooltip>
                          {isRoot ? (
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <Button
                                    variant='ghost'
                                    size='icon-sm'
                                    aria-label={t('Adjust credit')}
                                    onClick={() => onCredit(enterprise)}
                                  />
                                }
                              >
                                <Landmark className='size-4' />
                              </TooltipTrigger>
                              <TooltipContent>
                                {t('Adjust credit')}
                              </TooltipContent>
                            </Tooltip>
                          ) : null}
                          {isRoot ? (
                            <Tooltip>
                              <TooltipTrigger
                                render={
                                  <Button
                                    variant='ghost'
                                    size='icon-sm'
                                    aria-label={t('Switch billing mode')}
                                    onClick={() => onMode(enterprise)}
                                  />
                                }
                              >
                                <ArrowLeftRight className='size-4' />
                              </TooltipTrigger>
                              <TooltipContent>
                                {t('Switch billing mode')}
                              </TooltipContent>
                            </Tooltip>
                          ) : null}
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <Button
                                  variant='ghost'
                                  size='icon-sm'
                                  aria-label={statusActionLabel}
                                  onClick={() => onStatus(enterprise)}
                                />
                              }
                            >
                              {enabled ? (
                                <Ban className='size-4 text-amber-600' />
                              ) : (
                                <CheckCircle2 className='size-4 text-emerald-600' />
                              )}
                            </TooltipTrigger>
                            <TooltipContent>{statusActionLabel}</TooltipContent>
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
          {t('{{count}} enterprises', { count: total })}
        </span>
        <div className='flex items-center gap-2'>
          <Button
            variant='outline'
            size='sm'
            disabled={page <= 1 || loading}
            onClick={() => onPageChange(page - 1)}
          >
            {t('Previous page')}
          </Button>
          <span className='text-muted-foreground text-xs tabular-nums'>
            {page} / {totalPages}
          </span>
          <Button
            variant='outline'
            size='sm'
            disabled={page >= totalPages || loading}
            onClick={() => onPageChange(page + 1)}
          >
            {t('Next page')}
          </Button>
        </div>
      </div>
    </div>
  )
}
