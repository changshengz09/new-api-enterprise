import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  formatCents,
  formatDateTime,
  formatPeriod,
  formatQuotaText,
  formatRoundingAmount,
} from '../lib'
import type { BillingStatementDetail } from '../types'

interface Props {
  detail: BillingStatementDetail
  /** 自助端不需要展示企业归属信息。 */
  showEnterprise?: boolean
  /** 管理员操作区，渲染在指标与用量明细之间。 */
  actions?: ReactNode
}

/** 账单只读展示：指标、按模型明细与回款时间线，管理端与自助端共用。 */
export function BillDetailView(props: Props) {
  const { t } = useTranslation()
  // 订阅展示配置：切换「货币与展示」后金额需要立即重渲染。
  useSystemConfigStore((state) => state.config.currency)
  const statement = props.detail.statement
  const unpaidCents = Math.max(
    statement.total_amount_cents - statement.paid_amount_cents,
    0
  )
  const roundingAmount = formatRoundingAmount(
    statement.rounding_quota,
    statement.quota_per_unit
  )

  return (
    <div className='space-y-5'>
      <div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>
        {props.showEnterprise === false ? null : (
          <Summary
            label={t('Enterprise')}
            value={statement.enterprise_name || `#${statement.enterprise_id}`}
          />
        )}
        <Summary
          label={t('Billing period')}
          value={formatPeriod(
            statement.period_start_day,
            statement.period_end_day
          )}
        />
        <Summary
          label={t('Total amount')}
          value={formatCents(statement.total_amount_cents)}
        />
        <Summary
          label={t('Paid amount')}
          value={formatCents(statement.paid_amount_cents)}
        />
        <Summary
          label={t('Outstanding')}
          value={formatCents(unpaidCents)}
          tone={unpaidCents > 0 ? 'text-amber-600' : ''}
        />
        {roundingAmount ? (
          <Summary label={t('Rounding difference')} value={roundingAmount} />
        ) : null}
        <Summary
          label={t('Total quota')}
          value={formatQuotaText(statement.total_quota)}
        />
        <Summary
          label={t('Requests')}
          value={String(statement.request_count)}
        />
        <Summary
          label={t('Issued at')}
          value={formatDateTime(statement.issued_at)}
        />
        <Summary label={t('Due at')} value={formatDateTime(statement.due_at)} />
        <Summary
          label={t('Prepaid applied')}
          value={formatCents(statement.prepaid_applied_cents)}
        />
      </div>

      {statement.void_reason ? (
        <div className='rounded-lg border border-red-500/30 bg-red-500/5 p-3 text-xs text-red-600'>
          {t('Void reason')}: {statement.void_reason}
        </div>
      ) : null}

      {props.actions}

      <section className='space-y-2'>
        <h3 className='text-sm font-semibold'>{t('Usage by model')}</h3>
        <div className='border-border/60 overflow-hidden rounded-lg border'>
          <Table>
            <TableHeader>
              <TableRow className='hover:bg-transparent'>
                <TableHead>{t('Model')}</TableHead>
                <TableHead className='text-right'>{t('Requests')}</TableHead>
                <TableHead className='text-right'>{t('Tokens')}</TableHead>
                <TableHead className='text-right'>
                  {t('Quota (after discount)')}
                </TableHead>
                <TableHead className='text-right'>
                  {t('Quota (before discount)')}
                </TableHead>
                <TableHead className='text-right'>{t('Amount')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.detail.items.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className='text-muted-foreground h-20 text-center text-sm'
                  >
                    {t('No usage in this period')}
                  </TableCell>
                </TableRow>
              ) : (
                props.detail.items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell className='font-medium'>
                      {item.model_name}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {item.request_count}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {item.prompt_tokens + item.completion_tokens}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatQuotaText(item.quota)}
                    </TableCell>
                    <TableCell className='text-muted-foreground text-right tabular-nums'>
                      {formatQuotaText(item.base_quota)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatCents(item.amount_cents)}
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </div>
      </section>

      <section className='space-y-2'>
        <h3 className='text-sm font-semibold'>{t('Payment timeline')}</h3>
        {props.detail.payments.length === 0 ? (
          <p className='text-muted-foreground text-sm'>
            {t('No payments recorded yet')}
          </p>
        ) : (
          <ol className='border-border/60 space-y-2 border-l pl-4'>
            {props.detail.payments.map((payment) => (
              <li key={payment.id} className='relative text-sm'>
                <span className='bg-primary absolute top-1.5 -left-[21px] size-2 rounded-full' />
                <div className='flex items-center justify-between gap-2'>
                  <span className='font-medium'>
                    {formatCents(payment.amount_cents)}
                  </span>
                  <span className='text-muted-foreground text-xs'>
                    {formatDateTime(payment.paid_at)}
                  </span>
                </div>
                <div className='text-muted-foreground text-xs'>
                  {payment.method}
                  {payment.reference_no ? ` · ${payment.reference_no}` : ''}
                  {payment.remark ? ` · ${payment.remark}` : ''}
                </div>
              </li>
            ))}
          </ol>
        )}
      </section>
    </div>
  )
}

function Summary({
  label,
  value,
  tone = '',
}: {
  label: string
  value: string
  tone?: string
}) {
  return (
    <div className='min-w-0'>
      <div className='text-muted-foreground text-xs'>{label}</div>
      <div
        className={cn(
          'mt-0.5 truncate text-sm font-semibold tabular-nums',
          tone
        )}
      >
        {value}
      </div>
    </div>
  )
}
