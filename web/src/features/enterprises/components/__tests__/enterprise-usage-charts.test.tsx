import { render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import type { EnterpriseUsage } from '../../types'
import { EnterpriseUsageCharts } from '../enterprise-usage-charts'

type ChartRow = {
  day?: string
  model?: string
  value: number
  requests: number
}
type TickFormatter = (value: number) => string
type TooltipFormatter = (value: number) => [string, string]

// 只保留图表组件对外可观察的契约：绘图数据与金额格式化函数。
const captured = vi.hoisted(() => ({
  areaData: [] as ChartRow[],
  barData: [] as ChartRow[],
  tickFormatters: [] as TickFormatter[],
  tooltipFormatters: [] as TooltipFormatter[],
}))

vi.mock('recharts', () => ({
  ResponsiveContainer: (props: { children?: ReactNode }) => props.children,
  // 图表子节点里有 <defs>/<linearGradient>，放在 svg 里渲染可避免 React 把
  // 它们当作未知 HTML 标签告警。
  AreaChart: (props: { data?: ChartRow[]; children?: ReactNode }) => {
    captured.areaData = props.data ?? []
    return <svg>{props.children}</svg>
  },
  BarChart: (props: { data?: ChartRow[]; children?: ReactNode }) => {
    captured.barData = props.data ?? []
    return <svg>{props.children}</svg>
  },
  XAxis: (props: { tickFormatter?: TickFormatter }) => {
    if (props.tickFormatter) captured.tickFormatters.push(props.tickFormatter)
    return null
  },
  YAxis: (props: { tickFormatter?: TickFormatter }) => {
    if (props.tickFormatter) captured.tickFormatters.push(props.tickFormatter)
    return null
  },
  Tooltip: (props: { formatter?: TooltipFormatter }) => {
    if (props.formatter) captured.tooltipFormatters.push(props.formatter)
    return null
  },
  CartesianGrid: () => null,
  Area: () => null,
  Bar: () => null,
}))

// 500,000 quota = 1 USD，此处 5,000,000 quota = 10 USD。
const QUOTA = 5_000_000
const usage: EnterpriseUsage = {
  start_day: 20261101,
  end_day: 20261201,
  by_day: [
    {
      day: 20261105,
      quota: QUOTA,
      base_quota: QUOTA,
      adjust_quota: 0,
      request_count: 10,
    },
  ],
  by_model: [
    {
      model_name: 'deepseek-v4',
      quota: QUOTA,
      base_quota: QUOTA,
      adjust_quota: 0,
      request_count: 10,
    },
  ],
}

describe('EnterpriseUsageCharts amount display', () => {
  beforeEach(() => {
    captured.areaData = []
    captured.barData = []
    captured.tickFormatters = []
    captured.tooltipFormatters = []
  })

  afterEach(() => {
    useSystemConfigStore
      .getState()
      .setConfig({ currency: DEFAULT_CURRENCY_CONFIG })
  })

  it('plots quota units and converts CNY display exactly once', () => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 7,
      },
    })

    render(<EnterpriseUsageCharts usage={usage} />)

    // 数据层保持额度原值；预先乘汇率会得到 70。
    expect(captured.areaData[0].value).toBe(QUOTA)
    expect(captured.barData[0].value).toBe(QUOTA)
    // $10 × 7 = ¥70；二次乘汇率会得到 ¥490。
    expect(captured.tickFormatters.map((format) => format(QUOTA))).toEqual([
      '¥70',
      '¥70',
    ])
    expect(
      captured.tooltipFormatters.map((format) => format(QUOTA)[0])
    ).toEqual(['¥70', '¥70'])
  })

  it('shows dollar amounts without conversion in USD display mode', () => {
    useSystemConfigStore.getState().setConfig({
      currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'USD' },
    })

    render(<EnterpriseUsageCharts usage={usage} />)

    expect(captured.areaData[0].value).toBe(QUOTA)
    expect(captured.tooltipFormatters[0](QUOTA)[0]).toBe('$10')
  })
})
