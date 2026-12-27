package device

import (
	"os"
	"slices"
	"testing"
	"time"
)

// GHOSTHAND_REAL=1: cửa sổ dưới vài điểm trên màn hình thật + thời gian một lần hỏi (69 C4). Chỉ đọc.
func TestRealHitTarget(t *testing.T) {
	if os.Getenv("GHOSTHAND_REAL") != "1" {
		t.Skip("đặt GHOSTHAND_REAL=1 để đo trên máy thật")
	}
	m := MainScreen()
	for _, p := range [][2]int{{m.X + m.W/2, m.Y + m.H/2}, {m.X + 300, m.Y + 8}, {m.X + m.W/2, m.Y + m.H - 30}, {m.X + 4, m.Y + m.H/2}} {
		got, err := HitTarget(p[0], p[1])
		t.Logf("%v: %+v %v", p, got, err)
	}
	f, err := FrontTarget()
	t.Logf("trước: %+v %v", f, err)
	var ms []float64
	for range 200 {
		t0 := time.Now()
		HitTarget(m.X+m.W/2, m.Y+m.H/2)
		ms = append(ms, float64(time.Since(t0).Microseconds())/1000)
	}
	slices.Sort(ms)
	t.Logf("p50 %.2f ms, p95 %.2f ms", ms[100], ms[190])
}

// Cửa sổ phủ kín màn của Dock (click xuyên) không được che mất cửa sổ thật bên dưới – không thì SelfGuardInput không bao giờ
// nhận ra cửa sổ của app này.
func TestRealDockDoesNotHideWindows(t *testing.T) {
	if os.Getenv("GHOSTHAND_REAL") != "1" {
		t.Skip("đặt GHOSTHAND_REAL=1 để đo trên máy thật")
	}
	m := MainScreen()
	if got, err := HitTarget(m.X+m.W/2, m.Y+m.H/2); err != nil || got.System == SystemDock {
		t.Errorf("giữa màn hình phải là cửa sổ app hoặc nền, được %+v %v", got, err)
	}
}
