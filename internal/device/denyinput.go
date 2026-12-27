package device

import "errors"

// ErrGuideOnly – mức AI Hướng dẫn: không chuột / phím nào được chạy.
var ErrGuideOnly = errors.New("app đang ở mức Hướng dẫn: AI chỉ được khoanh chỗ cho người dùng tự bấm")

// DenyInput – chuột / phím từ chối mọi thao tác, chỉ cho hỏi vị trí chuột và nhả nút. Mức Hướng dẫn hứa không bấm gì nên ngoài
// việc chặn theo loại node (engine) còn chặn lần nữa ở đây.
type DenyInput struct{ Raw Input }

func (d DenyInput) Location() (int, int)      { return d.Raw.Location() }
func (DenyInput) Move(int, int) error         { return ErrGuideOnly }
func (DenyInput) MoveStep(int, int) error     { return ErrGuideOnly }
func (DenyInput) Drag(int, int, string) error { return ErrGuideOnly }
func (DenyInput) Click(string, bool) error    { return ErrGuideOnly }
func (DenyInput) TypeStr(string) error        { return ErrGuideOnly }
func (DenyInput) Scroll(string) error         { return ErrGuideOnly }

func (d DenyInput) Toggle(button string, down bool) error {
	if down {
		return ErrGuideOnly
	}
	return d.Raw.Toggle(button, false)
}

func (d DenyInput) KeyToggle(key string, down bool, modifiers []string) error {
	if down {
		return ErrGuideOnly
	}
	return d.Raw.KeyToggle(key, false, modifiers)
}
