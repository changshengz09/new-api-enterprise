import { useTranslation } from 'react-i18next'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatQuota } from '@/lib/format'

import { formatDay } from '../lib'
import type { EnterpriseUsage } from '../types'

interface Props {
  usage?: EnterpriseUsage
  loading?: boolean
}

export function EnterpriseUsageCharts({ usage, loading }: Props) {
  const { t } = useTranslation()
  // 图值保持额度原值，展示币种换算只由 formatQuota 做一次；预先换算会被
  // 金额格式化函数再乘一次汇率，导致图表悬浮金额偏大 USDExchangeRate 倍。
  const byDay = (usage?.by_day || []).map((row) => ({
    day: formatDay(row.day).slice(5),
    value: row.quota + row.adjust_quota,
    requests: row.request_count,
  }))
  const byModel = (usage?.by_model || []).slice(0, 8).map((row) => ({
    model: row.model_name,
    value: row.quota + row.adjust_quota,
    requests: row.request_count,
  }))

  return (
    <div className='grid grid-cols-1 gap-4 xl:grid-cols-3'>
      <Card className='xl:col-span-2'>
        <CardHeader className='pb-2'>
          <CardTitle className='text-base'>{t('Daily usage')}</CardTitle>
        </CardHeader>
        <CardContent className='h-64'>
          {loading && (
            <div className='text-muted-foreground flex h-full items-center justify-center text-sm'>
              {t('Loading...')}
            </div>
          )}
          {!loading && byDay.length === 0 && (
            <div className='text-muted-foreground flex h-full items-center justify-center text-sm'>
              {t('No usage in this period')}
            </div>
          )}
          {!loading && byDay.length > 0 && (
            <ResponsiveContainer width='100%' height='100%'>
              <AreaChart data={byDay}>
                <defs>
                  <linearGradient
                    id='enterpriseUsage'
                    x1='0'
                    y1='0'
                    x2='0'
                    y2='1'
                  >
                    <stop offset='0%' stopColor='#2563EB' stopOpacity={0.35} />
                    <stop
                      offset='100%'
                      stopColor='#2563EB'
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
                  stroke='#2563EB'
                  strokeWidth={2}
                  fill='url(#enterpriseUsage)'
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
        <CardContent className='h-64'>
          {loading && (
            <div className='text-muted-foreground flex h-full items-center justify-center text-sm'>
              {t('Loading...')}
            </div>
          )}
          {!loading && byModel.length === 0 && (
            <div className='text-muted-foreground flex h-full items-center justify-center text-sm'>
              {t('No usage in this period')}
            </div>
          )}
          {!loading && byModel.length > 0 && (
            <ResponsiveContainer width='100%' height='100%'>
              <BarChart data={byModel} layout='vertical' margin={{ left: 8 }}>
                <CartesianGrid strokeDasharray='3 3' horizontal={false} />
                <XAxis
                  type='number'
                  tickLine={false}
                  axisLine={false}
                  fontSize={11}
                  tickFormatter={(value) => formatQuota(Number(value))}
                />
                <YAxis
                  type='category'
                  dataKey='model'
                  tickLine={false}
                  axisLine={false}
                  width={96}
                  fontSize={11}
                />
                <Tooltip
                  formatter={(value) => [
                    formatQuota(Number(value ?? 0)),
                    t('Amount'),
                  ]}
                />
                <Bar dataKey='value' fill='#0F766E' radius={[0, 4, 4, 0]} />
              </BarChart>
            </ResponsiveContainer>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
