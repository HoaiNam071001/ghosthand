package device_test

import (
	"errors"
	"reflect"
	"testing"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
)

func TestDenyInput(t *testing.T) {
	raw := &devicetest.FakeInput{}
	var in device.Input = device.DenyInput{Raw: raw}
	for name, err := range map[string]error{"move": in.Move(1, 1), "step": in.MoveStep(1, 1), "drag": in.Drag(1, 1, "left"), "click": in.Click("left", false),
		"gõ": in.TypeStr("a"), "cuộn": in.Scroll("down"), "nhấn": in.Toggle("left", true), "phím": in.KeyToggle("a", true, nil)} {
		if !errors.Is(err, device.ErrGuideOnly) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(raw.Lines()) != 0 {
		t.Fatalf("lọt xuống máy: %v", raw.Lines())
	}
	if in.Toggle("left", false) != nil || in.KeyToggle("a", false, nil) != nil || !reflect.DeepEqual(len(raw.Lines()), 2) {
		t.Errorf("nhả nút phải tới máy: %v", raw.Lines())
	}
}
