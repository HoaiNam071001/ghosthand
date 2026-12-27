package device

import (
	"testing"
	"time"
)

func TestTouchFilter(t *testing.T) {
	t0 := time.Now()
	type ev struct {
		atMs, dx, dy int
		kind         PhysKind
	}
	moves := func(n, everyMs int, dx func(i int) int) (out []ev) {
		for i := range n {
			out = append(out, ev{atMs: i * everyMs, dx: dx(i)})
		}
		return out
	}
	cases := []struct {
		name string
		evs  []ev
		want string // "" = không tính là chạm
	}{
		{"rung 3 px qua lại 10 lần", moves(10, 20, func(i int) int { return 3 - 6*(i%2) }), ""},
		{"dời 7 px trong 200 ms", moves(7, 30, func(int) int { return 1 }), TouchMouse},
		{"dời 7 px trong 2 s", moves(7, 300, func(int) int { return 1 }), ""},
		{"một phím", []ev{{kind: PhysKey}}, TouchKey},
		{"một nút", []ev{{kind: PhysButton}}, TouchButton},
		{"một nấc cuộn", []ev{{kind: PhysScroll}}, TouchScroll},
		{"Esc", []ev{{kind: PhysEsc}}, TouchEsc},
	}
	for _, c := range cases {
		var f TouchFilter
		got := ""
		for _, e := range c.evs {
			if ok, by := f.Feed(PhysEvent{Kind: e.kind, DX: e.dx, DY: e.dy, At: t0.Add(time.Duration(e.atMs) * time.Millisecond)}); ok && got == "" {
				got = by
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, muốn %q", c.name, got, c.want)
		}
	}
}
