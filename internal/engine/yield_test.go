package engine

import (
	"context"
	"slices"
	"testing"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
)

// nudged – chuột bị người dùng dời ngay sau lần đưa tới đầu tiên.
type nudged struct {
	*devicetest.FakeInput
	moves int
}

func (n *nudged) Location() (int, int) {
	x, y := n.FakeInput.Location()
	if n.moves == 1 {
		return x + 40, y
	}
	return x, y
}

func (n *nudged) Move(x, y int) error { n.moves++; return n.FakeInput.Move(x, y) }

// Chuột bị dời giữa lúc đưa tới và lúc bấm: nhường trước, xong đưa chuột về đúng chỗ rồi mới bấm.
func TestClickYieldsWhenNudged(t *testing.T) {
	in := &nudged{FakeInput: &devicetest.FakeInput{}}
	e := newEngine(in, model.Script{}, nil)
	e.displays = []model.Rect{{W: 1920, H: 1080}}
	var by []string
	e.yield = func(b string) {
		by = append(by, b)
		e.PauseTouchedBy(b)
		go e.Resume()
	}
	if _, err := e.runStep(context.Background(), model.Step{Type: "click", Button: "left", Points: []model.Point{{X: 100, Y: 100}}}, 0); err != nil {
		t.Fatal(err)
	}
	if want := []string{"move 100,100", "move 100,100", "click left false"}; !slices.Equal(in.Lines(), want) || !slices.Equal(by, []string{device.TouchMouse}) {
		t.Errorf("%q, nhường %v", in.Lines(), by)
	}
}
