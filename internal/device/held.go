package device

import (
	"slices"
	"sync"
)

// HeldInput nhớ nút chuột / phím đang giữ để nhả hết ngay khi nhường người dùng hoặc dừng (67 C6) – không đợi engine đi
// tới chỗ nhả của nó. Nhả một nút không còn giữ thì bỏ qua (defer nhả sẵn có trong engine thành vô hại).
type HeldInput struct {
	Input       // đường nhấn: đã qua các chốt chặn (SelfGuard…)
	Raw   Input // đường nhả: thẳng xuống thiết bị – nhả không bao giờ bị chặn

	mu   sync.Mutex
	held []heldKey // theo thứ tự nhấn
}

type heldKey struct {
	mouse bool
	name  string
}

func (h *HeldInput) Toggle(button string, down bool) error {
	return h.toggle(heldKey{true, button}, down, func() error { return h.Input.Toggle(button, true) })
}

func (h *HeldInput) KeyToggle(key string, down bool, modifiers []string) error {
	return h.toggle(heldKey{false, key}, down, func() error { return h.Input.KeyToggle(key, true, modifiers) })
}

// toggle – khoá suốt lúc nhấn / nhả để ReleaseAll không chen giữa "đã nhấn" và "đã ghi nhớ".
func (h *HeldInput) toggle(k heldKey, down bool, press func() error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if down {
		if err := press(); err != nil {
			return err
		}
		if !slices.Contains(h.held, k) {
			h.held = append(h.held, k)
		}
		return nil
	}
	i := slices.Index(h.held, k)
	if i < 0 {
		return nil
	}
	h.held = slices.Delete(h.held, i, i+1)
	return h.release(k)
}

func (h *HeldInput) release(k heldKey) error {
	if k.mouse {
		return h.Raw.Toggle(k.name, false)
	}
	return h.Raw.KeyToggle(k.name, false, nil)
}

// ReleaseAll nhả mọi thứ đang giữ, ngược thứ tự nhấn; trả số nút / phím đã nhả.
func (h *HeldInput) ReleaseAll() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := len(h.held)
	for i := n - 1; i >= 0; i-- {
		h.release(h.held[i])
	}
	h.held = nil
	return n
}
