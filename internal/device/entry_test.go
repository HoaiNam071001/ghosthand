package device

import "testing"

func TestEntryMemory(t *testing.T) {
	at := func(s EntryState, pid int, win uint64) Entry { return Entry{State: s, PID: pid, WindowID: win} }
	steps := []struct {
		name string
		in   Entry
		want EntryState
	}{
		{"chưa biết gì", at(EntryUnknown, 1, 10), EntryUnknown},
		{"vào ô mật khẩu", at(EntryProtected, 1, 10), EntryProtected},
		{"app không trả lời", at(EntryUnknown, 1, 10), EntryProtected},
		{"cửa sổ khác", at(EntryUnknown, 1, 11), EntryUnknown},
		{"app khác", at(EntryClear, 2, 20), EntryClear},
		{"quay lại cửa sổ cũ", at(EntryUnknown, 1, 10), EntryProtected},
		{"không rõ cửa sổ", at(EntryUnknown, 1, 0), EntryProtected},
		{"rời sang ô thường", at(EntryClear, 1, 10), EntryClear},
		{"sau đó app im", at(EntryUnknown, 1, 10), EntryUnknown},
	}
	var m EntryMemory
	for _, s := range steps {
		if got := m.Resolve(s.in); got.State != s.want {
			t.Errorf("%s: %v, muốn %v", s.name, got.State, s.want)
		}
	}
}
