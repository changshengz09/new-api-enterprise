package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEnterpriseDueAt 覆盖自然月账期的到期日规则：同日、月末对齐、闰年与跨年。
func TestEnterpriseDueAt(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)

	issueAt := func(year int, month time.Month, day int) int64 {
		return time.Date(year, month, day, 10, 30, 0, 0, shanghai).Unix()
	}

	cases := []struct {
		name     string
		issuedAt int64
		months   int
		timeZone string
		want     time.Time
	}{
		{
			name:     "same day next month",
			issuedAt: issueAt(2026, time.January, 15),
			months:   1,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2026, time.February, 15, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "day 31 clamps to february month end",
			issuedAt: issueAt(2026, time.January, 31),
			months:   1,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2026, time.February, 28, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "leap year february",
			issuedAt: issueAt(2024, time.January, 31),
			months:   1,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2024, time.February, 29, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "month end aligns across three months",
			issuedAt: issueAt(2026, time.November, 30),
			months:   3,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2027, time.February, 28, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "year rollover",
			issuedAt: issueAt(2026, time.December, 31),
			months:   2,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2027, time.February, 28, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "zero months falls back to one month",
			issuedAt: issueAt(2026, time.March, 31),
			months:   0,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2026, time.April, 30, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "negative months falls back to one month",
			issuedAt: issueAt(2026, time.March, 15),
			months:   -1,
			timeZone: "Asia/Shanghai",
			want:     time.Date(2026, time.April, 15, 23, 59, 59, 0, shanghai),
		},
		{
			name:     "invalid time zone falls back to server time zone",
			issuedAt: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.Local).Unix(),
			months:   1,
			timeZone: "Not/AZone",
			want:     time.Date(2026, time.February, 15, 23, 59, 59, 0, time.Local),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want.Unix(), EnterpriseDueAt(tc.issuedAt, tc.months, tc.timeZone))
		})
	}
}
