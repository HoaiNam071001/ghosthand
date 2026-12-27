package app

import (
	"errors"
	"image"
	"os"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
	"ghosthand/internal/session"
	"ghosthand/internal/vision"
)

// Ô mật khẩu ở lượt AI (68): người ngồi máy tự nhập thì AI không được nhìn màn hình; ảnh chụp cho AI che ô mật khẩu đang focus.

// errHandoff – trả cho mọi tool nhìn màn hình trong lúc người dùng tự nhập mật khẩu.
var errHandoff = errors.New("người dùng đang tự nhập mật khẩu – chưa nhìn màn hình lúc này; gọi wait_run chờ họ bấm Xong")

// handingOff – lượt chạy đang chờ người dùng tự nhập mật khẩu.
func (a *App) handingOff() bool {
	st, err := a.sess.Status("")
	if err != nil || st.Done() || st.Progress == nil {
		return false
	}
	return session.ActivityOf(st, st.StartedAt).Doing == session.DoingHandoff
}

// hideSecret tô đen ô mật khẩu đang focus trong ảnh img của vùng r; hidden = tên thứ đã che (trường hidden của tool).
func (a *App) hideSecret(img image.Image, r model.Rect) (out image.Image, hidden []string) {
	at := a.entries.Resolve(device.ReadEntry())
	if at.State != device.EntryProtected {
		return img, nil
	}
	wins, _ := device.SystemWindows{}.List()
	out, hit := vision.Redact(img, r, at.SecretBoxes(wins, r))
	if !hit {
		return img, nil
	}
	return out, []string{"ô mật khẩu"}
}

// keepFront nhớ cửa sổ đang ở trước (không phải của app); gọi hàm trả về để đưa nó lên lại – bấm nút trên thanh mini làm app
// này lên trước, node sau sẽ gõ nhầm vào Ghosthand.
func keepFront() (restore func()) {
	ws := device.SystemWindows{}
	wins, err := ws.List()
	if err != nil {
		return func() {}
	}
	w, err := stageTarget(wins, nil, os.Getpid())
	if err != nil || w.ID == 0 {
		return func() {}
	}
	return func() { _ = ws.Focus(w.ID) } // cửa sổ đã đóng (hộp đăng nhập): để hệ điều hành tự chọn
}
