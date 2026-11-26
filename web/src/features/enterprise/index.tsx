import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { SectionPageLayout } from '@/components/layout'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatQuota, formatTimestampInTimeZone } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { getEnterpriseSelf, getEnterpriseSelfUsage } from './api'
import { NoEnterpriseCard } from './components/no-enterprise-card'

export function EnterpriseSelf() {
  const { t } = useTranslation()
  // 订阅展示配置：切换「货币与展示」后额度需要立即按新口径重渲染。
  useSystemConfigStore((state) => state.config.currency)

  const summaryQuery = useQuery({
    queryKey: ['enterprise-self'],
    queryFn: async () => {
      const result = requireServerSuccess(await getEnterpriseSelf())
      return result.data ?? null
    },
    retry: false,
  })
  const usageQuery = useQuery({
    queryKey: ['enterprise-self-usage'],
    enabled: !!summaryQuery.data,
    queryFn: async () => {
      const result = requireServerSuccess(await getEnterpriseSelfUsage())
      return result.data
    },
  })

  const summary = summaryQuery.data
  if (summaryQuery.isLoading) {
    return (
      <div className='text-muted-foreground p-6 text-sm'>{t('Loading...')}</div>
    )
  }
  if (!summary) {
    return <NoEnterpriseCard />
  }

  const enterprise = summary.enterprise
  // 结算周期边界按企业时区展示，结束取闭区间最后一秒。
  const periodStartAt = formatTimestampInTimeZone(
    summary.current_period_from,
    enterprise.time_zone
  )
  const periodEndAt = formatTimestampInTimeZone(
    summary.current_period_to - 1,
    enterprise.time_zone
  )
  const percent =
    enterprise.credit_limit > 0
      ? Math.min(
          999,
          ((summary.credit_used + summary.billed_unpaid) /
            enterprise.credit_limit) *
            100
        )
      : 0
  let ringColor = '#1D4ED8'
  if (percent >= 100) {
    ringColor = '#DC2626'
  } else if (percent >= 80) {
    ringColor = '#D97706'
  }
  const byDay = (usageQuery.data?.by_day || []).map((row) => ({
    day: String(row.day).slice(4),
    // 图值保持额度原值，展示币种换算只由 formatQuota 做一次。
    value: row.quota + row.adjust_quota,
  }))

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Enterprise credit')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='flex flex-col gap-4'>
          <Card className='overflow-hidden'>
            <CardContent className='flex flex-col items-start gap-6 p-5 sm:flex-row sm:items-center'>
              <div
                className='relative size-40 shrink-0 rounded-full'
                style={{
                  background: `conic-gradient(${ringColor} ${Math.min(percent, 100)}%, var(--muted) 0)`,
                }}
              >
                <div className='bg-card absolute inset-4 flex flex-col items-center justify-center rounded-full'>
                  <span className='text-muted-foreground text-xs'>
                    {t('Available credit')}
                  </span>
                  <span
                    className={cn(
                      'text-2xl font-semibold tabular-nums',
                      summary.available_quota < 0 && 'text-red-600'
                    )}
                  >
                    {formatQuota(summary.available_quota || 0)}
                  </span>
                  <span className='text-muted-foreground mt-1 text-xs tabular-nums'>
                    {percent.toFixed(0)}% {t('occupied')}
                  </span>
                </div>
              </div>
              <div className='grid w-full grid-cols-2 gap-4 sm:grid-cols-3'>
                <Metric label={t('Enterprise')} value={enterprise.name} />
                <Metric
                  label={t('Credit limit')}
                  value={formatQuota(enterprise.credit_limit)}
                />
                <Metric
                  label={t('Credit used')}
                  value={formatQuota(summary.credit_used)}
                />
                <Metric
                  label={t('Billed unpaid')}
                  value={formatQuota(summary.billed_unpaid)}
                />
                <Metric
                  label={t('Prepaid credit')}
                  value={formatQuota(summary.prepaid_credit)}
                />
                <Metric
                  label={t('Current settlement period')}
                  value={`${periodStartAt} → ${periodEndAt}`}
                />
                <Metric
                  label={t('Payment term')}
                  value={t('{{months}} month(s)', {
                    months: enterprise.payment_terms_months || 1,
                  })}
                />
              </div>
            </CardContent>
          </Card>

          {percent >= 80 ? (
            <div
              className={cn(
                'rounded-lg border p-3 text-sm',
                percent >= 100
                  ? 'border-red-500/30 bg-red-500/5 text-red-600'
                  : 'border-amber-500/30 bg-amber-500/5 text-amber-600'
              )}
            >
              {percent >= 100
                ? t(
                    'Credit usage exceeded the limit. Requests are still accepted; please arrange a payment with your account manager.'
                  )
                : t(
                    'Credit usage is approaching the limit. Consider an early payment to free credit.'
                  )}
            </div>
          ) : null}

          <Card>
            <CardHeader className='pb-2'>
              <CardTitle className='text-base'>{t('Daily usage')}</CardTitle>
            </CardHeader>
            <CardContent className='h-64'>
              {byDay.length === 0 ? (
                <div className='text-muted-foreground flex h-full items-center justify-center text-sm'>
                  {t('No usage in this period')}
                </div>
              ) : (
                <ResponsiveContainer width='100%' height='100%'>
                  <AreaChart data={byDay}>
                    <defs>
                      <linearGradient
                        id='selfUsage'
                        x1='0'
                        y1='0'
                        x2='0'
                        y2='1'
                      >
                        <stop
                          offset='0%'
                          stopColor='#1D4ED8'
                          stopOpacity={0.35}
                        />
                        <stop
                          offset='100%'
                          stopColor='#1D4ED8'
                          stopOpacity={0.02}
                        />
                      </linearGradient>
                    </defs>
                    <CartesianGrid strokeDasharray='3 3' vertical={false} />
                    <XAxis
                      dataKey='day'
                      tickLine={false}
                      axisLine={false}
                      fontSize={12}
                    />
                    <YAxis
                      tickLine={false}
                      axisLine={false}
                      fontSize={12}
                      width={72}
                      tickFormatter={(value) => formatQuota(Number(value))}
                    />
                    <Tooltip
                      formatter={(value) => [
                        formatQuota(Number(value ?? 0)),
                        t('Amount'),
                      ]}
                    />
                    <Area
                      type='monotone'
                      dataKey='value'
                      stroke='#1D4ED8'
                      strokeWidth={2}
                      fill='url(#selfUsage)'
                    />
                  </AreaChart>
                </ResponsiveContainer>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className='pb-2'>
              <CardTitle className='text-base'>{t('Usage by model')}</CardTitle>
            </CardHeader>
            <CardContent>
              <div className='border-border/60 overflow-hidden rounded-lg border'>
                <Table>
                  <TableHeader>
                    <TableRow className='hover:bg-transparent'>
                      <TableHead>{t('Model')}</TableHead>
                      <TableHead className='text-right'>
                        {t('Requests')}
                      </TableHead>
                      <TableHead className='text-right'>{t('Quota')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(usageQuery.data?.by_model || []).length === 0 ? (
                      <TableRow>
                        <TableCell
                          colSpan={3}
                          className='text-muted-foreground h-20 text-center text-sm'
                        >
                          {t('No usage in this period')}
                        </TableCell>
                      </TableRow>
                    ) : (
                      usageQuery.data?.by_model.map((row) => (
                        <TableRow key={row.model_name}>
                          <TableCell className='font-medium'>
                            {row.model_name}
                          </TableCell>
                          <TableCell className='text-right tabular-nums'>
                            {row.request_count}
                          </TableCell>
                          <TableCell className='text-right tabular-nums'>
                            {formatQuota(row.quota + row.adjust_quota)}
                          </TableCell>
                        </TableRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </div>
            </CardContent>
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div className='min-w-0'>
      <div className='text-muted-foreground text-xs'>{label}</div>
      <div className='mt-1 truncate text-sm font-semibold tabular-nums'>
        {value}
      </div>
    </div>
  )
}
