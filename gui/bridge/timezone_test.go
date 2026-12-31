package main

import (
	"os"
	"testing"
	"time"
)

func TestSetTimeZone(t *testing.T) {
	defer func(was *time.Location) { time.Local = was }(time.Local)
	data, err := os.ReadFile("/usr/share/zoneinfo/America/Chicago")
	if err != nil {
		t.Skip(err)
	}
	const layout = "2006-01-02 15:04 MST"
	winter := time.Date(2026, 12, 31, 23, 42, 0, 0, time.UTC)
	summer := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		data           []byte
		winter, summer string
	}{
		{data, "2026-12-31 17:42 CST", "2026-07-01 07:00 CDT"},
		{nil, "2026-12-31 17:42 CST", "2026-07-01 06:00 CST"},
		{[]byte("no zone"), "2026-12-31 17:42 CST", "2026-07-01 06:00 CST"},
	} {
		time.Local = time.UTC
		setTimeZone(tc.data, "CST", -6*3600)
		if got := winter.Local().Format(layout); got != tc.winter {
			t.Errorf("%d bytes: %s, want %s", len(tc.data), got, tc.winter)
		}
		if got := summer.Local().Format(layout); got != tc.summer {
			t.Errorf("%d bytes: %s, want %s", len(tc.data), got, tc.summer)
		}
	}
}
