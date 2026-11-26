/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { expect, test } from 'vitest'

import { formatTimestampInTimeZone } from '../format'

// 2026-11-01T00:00:00+08:00 / 2026-11-30T23:59:59+08:00
const PERIOD_START = Date.UTC(2026, 9, 31, 16, 0, 0) / 1000
const PERIOD_END = Date.UTC(2026, 10, 30, 15, 59, 59) / 1000

test('formatTimestampInTimeZone keeps the enterprise zone boundaries', () => {
  expect(formatTimestampInTimeZone(PERIOD_START, 'Asia/Shanghai')).toBe(
    '2026-11-01 00:00:00'
  )
  expect(formatTimestampInTimeZone(PERIOD_END, 'Asia/Shanghai')).toBe(
    '2026-11-30 23:59:59'
  )
})

test('formatTimestampInTimeZone falls back to local time for empty or invalid zones', () => {
  const local = formatTimestampInTimeZone(PERIOD_START, '')
  expect(formatTimestampInTimeZone(PERIOD_START, 'Not/AZone')).toBe(local)
  expect(local).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
})

test('formatTimestampInTimeZone keeps the never sentinel', () => {
  expect(formatTimestampInTimeZone(-1, 'Asia/Shanghai')).toBe('-')
})
