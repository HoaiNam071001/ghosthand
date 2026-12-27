package device_test

import (
	"errors"
	"slices"
	"testing"

	"ghosthand/internal/device"
	"ghosthand/internal/device/devicetest"
)

func TestHeldReleaseAll(t *testing.T) {
	in := &devicetest.FakeInput{}
	h := &device.HeldInput{Input: in, Raw: in}
	h.KeyToggle("shift", true, nil)
	h.KeyToggle("a", true, nil)
	h.KeyToggle("a", false, nil)
	h.Toggle("left", true)
	if n := h.ReleaseAll(); n != 2 {
		t.Errorf("nhả %d, muốn 2", n)
	}
	h.Toggle("left", false) // đã nhả rồi – bỏ qua
	h.KeyToggle("shift", false, nil)
	want := []string{"down shift []", "down a []", "up a", "toggle left true", "toggle left false", "up shift"}
	if got := in.Lines(); !slices.Equal(got, want) {
		t.Errorf("%q\nmuốn %q", got, want)
	}
}

type refuse struct{ device.Input }

func (refuse) Toggle(string, bool) error { return errors.New("bị chặn") }

// Nhả đi thẳng xuống thiết bị, không qua chốt; nhấn bị chặn thì không coi là đang giữ.
func TestHeldReleaseBypassesGuard(t *testing.T) {
	in := &devicetest.FakeInput{}
	h := &device.HeldInput{Input: refuse{in}, Raw: in}
	if err := h.Toggle("left", true); err == nil {
		t.Fatal("nhấn phải bị chặn")
	}
	if n := h.ReleaseAll(); n != 0 || len(in.Lines()) != 0 {
		t.Errorf("chưa nhấn được thì không có gì để nhả: %d %v", n, in.Lines())
	}
}
