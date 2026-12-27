package device

import (
	"sync"

	"ghosthand/internal/model"
)

// Ô đang nhận phím có phải ô mật khẩu không (68). Hỏi hệ điều hành ngay trước mỗi lần gõ; ba câu trả lời – không biết thì
// nói không biết, không coi là an toàn.

type EntryState int

const (
	EntryUnknown   EntryState = iota // app không trả lời / vẽ tay / game
	EntryClear                       // ô thường, hoặc không phải ô nhập
	EntryProtected                   // ô mật khẩu
)

func (s EntryState) String() string {
	return [...]string{"unknown", "clear", "protected"}[s]
}

// Entry – ô đang focus. Không mang nhãn / nội dung ô.
type Entry struct {
	State    EntryState
	App      string
	PID      int
	WindowID uint64     // cửa sổ chứa ô (0 = không rõ) – chỉ để so
	Box      model.Rect // khung ô (W = 0: không rõ) – ô mật khẩu thì tô đen trong ảnh gửi AI; ô thường thì so trước / sau thao tác
}

// EntryProbe hỏi hệ điều hành ô đang nhận phím.
type EntryProbe func() Entry

// ReadEntry – EntryProbe thật.
func ReadEntry() Entry { return readEntry() }

type entryKey struct {
	pid int
	win uint64
}

// EntryMemory nhớ cửa sổ nào đang đứng ở ô mật khẩu: lần đọc sau app không trả lời (Unknown – hết giờ, đang bận) không
// được coi là đã rời ô; chỉ lần đọc rõ là ô thường (Clear) mới xoá.
type EntryMemory struct {
	mu        sync.Mutex
	protected map[entryKey]Entry
}

// Resolve – kết luận cuối cho lần đọc e.
func (m *EntryMemory) Resolve(e Entry) Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := entryKey{e.PID, e.WindowID}
	switch e.State {
	case EntryProtected:
		if m.protected == nil {
			m.protected = map[entryKey]Entry{}
		}
		m.protected[k] = e
	case EntryClear:
		delete(m.protected, k)
	default:
		if old, ok := m.protected[k]; ok {
			return old
		}
		if e.WindowID != 0 {
			break
		}
		for k, old := range m.protected { // app không nói cửa sổ nào: còn ô mật khẩu của app này thì vẫn coi là nó
			if k.pid == e.PID {
				return old
			}
		}
	}
	return e
}

// entryPad – nới khung ô khi tô đen (viền, bo góc).
const entryPad = 4

// SecretBoxes – phần màn hình phải che trong ảnh gửi AI: khung ô mật khẩu; không biết khung thì cả cửa sổ trên cùng của app
// đó (wins theo thứ tự chồng); cửa sổ cũng không thấy thì cả vùng chụp area.
func (e Entry) SecretBoxes(wins []model.WindowInfo, area model.Rect) []model.Rect {
	if e.State != EntryProtected {
		return nil
	}
	if b := e.Box; b.W > 0 && b.H > 0 {
		return []model.Rect{{X: b.X - entryPad, Y: b.Y - entryPad, W: b.W + 2*entryPad, H: b.H + 2*entryPad}}
	}
	for _, w := range wins {
		if w.PID == e.PID && !w.Minimized {
			return []model.Rect{w.Box}
		}
	}
	return []model.Rect{area}
}
