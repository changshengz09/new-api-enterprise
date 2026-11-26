import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowLeft, ArrowLeftRight, Ban, Landmark, Pencil } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatQuota, formatTimestamp } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getEnterprise, getEnterpriseUsage } from '../api'
import {
  billingModeLabel,
  enterpriseOccupied,
  enterpriseOwnerLabel,
  enterpriseStatusMeta,
  formatDiscount,
  usagePercent,
} from '../lib'
import type { Enterprise } from '../types'
import {
  EnterpriseCreditDialog,
  EnterpriseModeDialog,
  EnterpriseStatusDialog,
} from './enterprise-actions'
import { EnterpriseFormSheet } from './enterprise-form-sheet'
import { EnterpriseUsageCharts } from './enterprise-usage-charts'

export function EnterpriseDetail({ enterpriseId }: { enterpriseId: number }) {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const isRoot = (user?.role ?? 0) >= ROLE.SUPER_ADMIN

  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Enterprise | null>(null)
  const [creditOpen, setCreditOpen] = useState(false)
  const [modeOpen, setModeOpen] = useState(false)
  const [statusOpen, setStatusOpen] = useState(false)

  const detailQuery = useQuery({
    queryKey: ['enterprise', enterpriseId],
    queryFn: async () => {
      const result = requireServerSuccess(await getEnterprise(enterpriseId))
      return result.data
    },
  })
  const usageQuery = useQuery({
    queryKey: ['enterprise-usage', enterpriseId],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterpriseUsage(enterpriseId)
      )
      return result.data
    },
  })

  const detail = detailQuery.data
  const enterprise = detail?.enterprise
  if (!enterprise) {
    return (
      <div className='text-muted-foreground p-6 text-sm'>
        {detailQuery.isLoading ? t('Loading...') : t('Enterprise not found')}
      </div>
    )
  }

  const status = enterpriseStatusMeta(enterprise.status)
  const used = detail.credit_used || 0
  const occupied = enterpriseOccupied(enterprise)
  const percent = usagePercent(
    used,
    enterprise.billed_unpaid,
    enterprise.credit_limit
  )
  let ringColor = '#2563EB'
  if (percent >= 100) {
    ringColor = '#DC2626'
  } else if (percent >= 80) {
    ringColor = '#D97706'
  }

  return (
    <div className='flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4 sm:p-6'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <div className='flex min-w-0 items-center gap-3'>
          <Button
            variant='ghost'
            size='icon-sm'
            render={<Link to='/enterprises' aria-label={t('Back')} />}
          >
            <ArrowLeft className='size-4' />
          </Button>
          <div className='min-w-0'>
            <div className='flex items-center gap-2'>
              <h1 className='truncate text-xl font-semibold'>
                {enterprise.name}
              </h1>
              <span
                className={`inline-flex h-5 items-center rounded-full border px-2 text-xs font-medium ${status.className}`}
              >
                {status.label}
              </span>
            </div>
            <div className='text-muted-foreground mt-0.5 truncate text-xs'>
              <span className='font-mono'>{enterprise.code}</span>
              {' · '}
              {t('Owner')}{' '}
              {detail?.owner
                ? enterpriseOwnerLabel(detail.owner)
                : `#${enterprise.user_id}`}
            </div>
          </div>
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            variant='outline'
            size='sm'
            onClick={() => {
              setEditing(enterprise)
              setFormOpen(true)
            }}
          >
            <Pencil className='size-4' />
            {t('Edit')}
          </Button>
          {isRoot ? (
            <>
              <Button
                variant='outline'
                size='sm'
                onClick={() => setCreditOpen(true)}
              >
                <Landmark className='size-4' />
                {t('Adjust credit')}
              </Button>
              <Button
                variant='outline'
                size='sm'
                onClick={() => setModeOpen(true)}
              >
                <ArrowLeftRight className='size-4' />
                {t('Switch billing mode')}
              </Button>
            </>
          ) : null}
          <Button
            variant='outline'
            size='sm'
            onClick={() => setStatusOpen(true)}
          >
            <Ban className='size-4' />
            {enterprise.status === 1 ? t('Suspend') : t('Resume')}
          </Button>
        </div>
      </div>

      <div className='grid grid-cols-1 gap-4 xl:grid-cols-3'>
        <Card className='xl:col-span-2'>
          <CardHeader className='pb-2'>
            <CardTitle className='text-base'>{t('Credit overview')}</CardTitle>
          </CardHeader>
          <CardContent>
            <div className='flex flex-col items-start gap-6 sm:flex-row sm:items-center'>
              <div
                className='relative size-36 shrink-0 rounded-full'
                style={{
                  background: `conic-gradient(${ringColor} ${Math.min(percent, 100)}%, var(--muted) 0)`,
                }}
              >
                <div className='bg-card absolute inset-3 flex flex-col items-center justify-center rounded-full'>
                  <span className='text-2xl font-semibold tabular-nums'>
                    {percent.toFixed(0)}%
                  </span>
                  <span className='text-muted-foreground text-xs'>
                    {t('occupied')}
                  </span>
                </div>
              </div>
              <div className='grid w-full grid-cols-2 gap-4 sm:grid-cols-3'>
                <Metric
                  label={t('Available credit')}
                  value={formatQuota(detail.available_quota || 0)}
                  tone={(detail.available_quota || 0) < 0 ? 'text-red-600' : ''}
                />
                <Metric
                  label={t('Credit limit')}
                  value={formatQuota(enterprise.credit_limit || 0)}
                />
                <Metric label={t('Credit used')} value={formatQuota(used)} />
                <Metric
                  label={t('In-flight holds')}
                  value={formatQuota(detail.credit_holds || 0)}
                />
                <Metric
                  label={t('Billed unpaid')}
                  value={formatQuota(enterprise.billed_unpaid || 0)}
                />
                <Metric
                  label={t('Prepaid credit')}
                  value={formatQuota(enterprise.prepaid_credit || 0)}
                />
              </div>
            </div>
            <div className='text-muted-foreground mt-4 text-xs'>
              {t(
                'Occupancy = credit used + billed unpaid. The list page shows a 5-second snapshot; this page reads the authoritative sum.'
              )}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className='pb-2'>
            <CardTitle className='text-base'>
              {t('Billing configuration')}
            </CardTitle>
          </CardHeader>
          <CardContent className='space-y-2 text-sm'>
            <InfoRow
              label={t('Billing mode')}
              value={billingModeLabel(enterprise.billing_mode)}
            />
            <InfoRow
              label={t('Discount')}
              value={formatDiscount(enterprise.discount_permille)}
            />
            <InfoRow
              label={t('Settlement day')}
              value={String(enterprise.settlement_day)}
            />
            <InfoRow
              label={t('Payment term (months)')}
              value={t('{{months}} month(s)', {
                months: enterprise.payment_terms_months || 1,
              })}
            />
            <InfoRow
              label={t('Time zone')}
              value={enterprise.time_zone || t('Server default')}
            />
            <InfoRow label={t('Currency')} value={enterprise.currency} />
            <InfoRow
              label={t('Max request quota')}
              value={
                enterprise.max_request_quota > 0
                  ? formatQuota(enterprise.max_request_quota)
                  : t('Unlimited')
              }
            />
            <InfoRow
              label={t('Invoice title')}
              value={enterprise.invoice_title || '-'}
            />
            <InfoRow label={t('Tax number')} value={enterprise.tax_no || '-'} />
            <InfoRow
              label={t('Created')}
              value={formatTimestamp(enterprise.created_at)}
            />
            <InfoRow label={t('Occupied')} value={formatQuota(occupied)} />
          </CardContent>
        </Card>
      </div>

      <EnterpriseUsageCharts
        usage={usageQuery.data}
        loading={usageQuery.isLoading}
      />

      <EnterpriseFormSheet
        open={formOpen}
        onOpenChange={setFormOpen}
        enterprise={editing}
        owner={detail?.owner ?? null}
        onSaved={() => detailQuery.refetch()}
      />
      <EnterpriseCreditDialog
        enterprise={creditOpen ? enterprise : null}
        onOpenChange={setCreditOpen}
        onDone={() => detailQuery.refetch()}
      />
      <EnterpriseModeDialog
        enterprise={modeOpen ? enterprise : null}
        onOpenChange={setModeOpen}
        onDone={() => {
          detailQuery.refetch()
          usageQuery.refetch()
        }}
      />
      <EnterpriseStatusDialog
        enterprise={statusOpen ? enterprise : null}
        onOpenChange={setStatusOpen}
        onDone={() => detailQuery.refetch()}
      />
    </div>
  )
}

function Metric({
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
        className={`mt-1 truncate text-lg font-semibold tabular-nums ${tone}`}
      >
        {value}
      </div>
    </div>
  )
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className='border-border/40 flex items-center justify-between gap-3 border-b pb-1.5 last:border-0'>
      <span className='text-muted-foreground'>{label}</span>
      <span className='truncate font-medium'>{value}</span>
    </div>
  )
}
