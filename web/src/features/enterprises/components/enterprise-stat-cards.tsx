import { Building2, Landmark, ReceiptText, TrendingUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Card, CardContent } from '@/components/ui/card'
import { formatQuota } from '@/lib/format'

import type { EnterpriseStats } from '../types'

interface Props {
  stats?: EnterpriseStats
  loading?: boolean
}

const items = [
  {
    key: 'enterprise_count',
    icon: Building2,
    label: 'Enterprises',
    hint: 'Bound postpaid accounts',
    tone: 'text-sky-600 bg-sky-500/10',
    format: (stats: EnterpriseStats) => String(stats.enterprise_count || 0),
  },
  {
    key: 'total_credit',
    icon: Landmark,
    label: 'Total credit',
    hint: 'Sum of credit limits',
    tone: 'text-indigo-600 bg-indigo-500/10',
    format: (stats: EnterpriseStats) => formatQuota(stats.total_credit || 0),
  },
  {
    key: 'current_used',
    icon: TrendingUp,
    label: 'Current usage',
    hint: 'Unbilled credit occupancy',
    tone: 'text-emerald-600 bg-emerald-500/10',
    format: (stats: EnterpriseStats) => formatQuota(stats.current_used || 0),
  },
  {
    key: 'billed_unpaid',
    icon: ReceiptText,
    label: 'Billed unpaid',
    hint: 'Issued but not collected',
    tone: 'text-amber-600 bg-amber-500/10',
    format: (stats: EnterpriseStats) => formatQuota(stats.billed_unpaid || 0),
  },
] as const

export function EnterpriseStatCards({ stats, loading }: Props) {
  const { t } = useTranslation()

  return (
    <div className='grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4'>
      {items.map((item) => {
        const Icon = item.icon
        return (
          <Card
            key={item.key}
            className='group border-border/60 overflow-hidden shadow-[0_1px_2px_rgba(15,23,42,0.04)] transition-all duration-200 hover:-translate-y-0.5 hover:shadow-[0_8px_24px_rgba(15,23,42,0.08)]'
          >
            <CardContent className='flex items-start justify-between gap-3 p-4'>
              <div className='min-w-0'>
                <div className='text-muted-foreground text-xs font-medium tracking-wide uppercase'>
                  {t(item.label)}
                </div>
                <div className='mt-2 truncate text-2xl font-semibold tabular-nums'>
                  {loading || !stats ? '—' : item.format(stats)}
                </div>
                <div className='text-muted-foreground/80 mt-1 truncate text-xs'>
                  {t(item.hint)}
                </div>
              </div>
              <span
                className={`inline-flex size-9 shrink-0 items-center justify-center rounded-xl ${item.tone}`}
              >
                <Icon className='size-4' aria-hidden />
              </span>
            </CardContent>
          </Card>
        )
      })}
    </div>
  )
}
