package device

import (
	"os"
	"slices"
	"testing"
	"time"
)

// GHOSTHAND_REAL=1: trạng thái ô đang focus + thời gian một lần dò (68 C1). Mở app cần đo ra trước rồi chạy.
func TestRealEntryProbe(t *testing.T) {
	if os.Getenv("GHOSTHAND_REAL") != "1" {
		t.Skip("đặt GHOSTHAND_REAL=1 để đo trên máy thật")
	}
	var ms []float64
	var e Entry
	for range 200 {
		t0 := time.Now()
		e = ReadEntry()
		ms = append(ms, float64(time.Since(t0).Microseconds())/1000)
	}
	slices.Sort(ms)
	t.Logf("%s: %v, khung %v, cửa sổ %d – p50 %.2f ms, p95 %.2f ms", e.App, e.State, e.Box, e.WindowID, ms[100], ms[190])
}
