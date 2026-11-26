package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnterpriseCalendarMonthRange(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	newYork, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	cases := []struct {
		name     string
		year     int
		month    time.Month
		timeZone string
		loc      *time.Location
	}{
		{"31 day month", 2026, time.October, "Asia/Shanghai", shanghai},
		{"30 day month", 2026, time.November, "Asia/Shanghai", shanghai},
		{"non leap february", 2026, time.February, "UTC", time.UTC},
		{"leap february", 2024, time.February, "Asia/Shanghai", shanghai},
		{"december rollover", 2026, time.December, "Asia/Shanghai", shanghai},
		{"dst boundary", 2026, time.March, "America/New_York", newYork},
		{"empty time zone uses local", 2026, time.October, "", time.Local},
		{"invalid time zone uses local", 2026, time.October, "Not/AZone", time.Local},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end := EnterpriseCalendarMonthRange(tc.year, tc.month, tc.timeZone)
			wantStart := time.Date(tc.year, tc.month, 1, 0, 0, 0, 0, tc.loc)
			assert.Equal(t, wantStart.Unix(), start.Unix())
			assert.Equal(t, wantStart.AddDate(0, 1, 0).Unix(), end.Unix())

			lastIncludedDay := time.Date(tc.year, tc.month+1, 0, 23, 59, 59, 0, tc.loc)
			assert.Equal(t, lastIncludedDay.Unix(), end.Add(-1).Unix(),
				"the last second of the month must be inside the range")
			assert.Equal(t, lastIncludedDay.Day(),
				time.Unix(end.Add(-1).Unix(), 0).In(tc.loc).Day())
		})
	}
}

func TestEnterpriseCalendarMonthRangeMatchesSettlementDayOne(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)

	for _, month := range []time.Month{time.January, time.February, time.December} {
		year := 2026
		now := time.Date(year, month, 15, 10, 30, 0, 0, shanghai)
		cycleStart, cycleEnd := EnterprisePeriodStart(now, 1, "Asia/Shanghai")
		monthStart, monthEnd := EnterpriseCalendarMonthRange(year, month, "Asia/Shanghai")
		assert.Equal(t, cycleStart.Unix(), monthStart.Unix(), "month %s", month)
		assert.Equal(t, cycleEnd.Unix(), monthEnd.Unix(), "month %s", month)
	}
}
