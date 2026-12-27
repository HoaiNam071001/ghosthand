package doctor

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	_ "image/png" // ảnh mẫu
	"strings"
	"time"

	"ghosthand/internal/perm"
	"ghosthand/internal/vision"
)

//go:embed sample.png
var samplePNG []byte

const sampleText = "ghosthand 2468"

// PermChecks – mỗi quyền hệ điều hành một dòng; quyền phải tự xem tay thì bỏ (không có gì để báo).
func PermChecks(items []perm.Item) []Check {
	var out []Check
	for _, it := range items {
		c := Check{ID: "perm." + string(it.ID), Name: it.Name, State: OK}
		switch {
		case it.Manual || it.State == perm.NotNeeded:
			continue
		case it.State == perm.Denied:
			c.State, c.Msg, c.Fix = Fail, "chưa cấp quyền", it.Hint
		case it.State == perm.Unknown:
			c.State, c.Msg = Skip, it.Note
		}
		out = append(out, c)
	}
	return out
}

// PermState – trạng thái quyền id; không có trong danh sách = hệ điều hành này không cần.
func PermState(items []perm.Item, id perm.ID) perm.State {
	for _, it := range items {
		if it.ID == id {
			return it.State
		}
	}
	return perm.NotNeeded
}

// Capture – quyền có trên giấy mà chụp ra đen: hay gặp sau khi cập nhật app hoặc khi màn hình đang khoá.
func Capture(granted bool, shoot func() (image.Image, error)) Probe {
	return Probe{ID: "capture", Name: "Chụp màn hình", Screen: true, Run: func(context.Context) Check {
		if !granted { // chụp lúc chưa có quyền thì macOS bật hộp thoại
			return Check{State: Skip, Msg: "chưa có quyền Ghi màn hình"}
		}
		img, err := shoot()
		if err != nil {
			return Check{State: Fail, Msg: err.Error(), Fix: "tắt rồi bật lại quyền Ghi màn hình cho Ghosthand, sau đó mở lại app"}
		}
		if vision.AllBlack(img) {
			return Check{State: Fail, Msg: "ảnh chụp đen hoàn toàn", Fix: "mở khoá màn hình; vẫn đen thì tắt rồi bật lại quyền Ghi màn hình cho Ghosthand, sau đó mở lại app"}
		}
		return Check{State: OK}
	}}
}

// OCR đọc thử một ảnh mẫu có sẵn chữ – không dùng màn hình thật.
func OCR(read func(image.Image) ([]string, error)) Probe {
	return Probe{ID: "ocr", Name: "Đọc chữ (OCR)", Screen: true, Run: func(context.Context) Check {
		img, _, err := image.Decode(bytes.NewReader(samplePNG))
		if err != nil {
			return Check{State: Fail, Msg: err.Error()}
		}
		lines, err := read(img)
		if err != nil {
			return Check{State: Fail, Msg: err.Error(), Fix: "Windows: cài gói ngôn ngữ OCR trong Settings → Time & language; macOS: mở lại app"}
		}
		if got := strings.ToLower(strings.Join(strings.Fields(strings.Join(lines, " ")), " ")); !strings.Contains(got, sampleText) {
			return Check{State: Warn, Msg: fmt.Sprintf("đọc chữ mẫu ra %q, đúng là %q – tìm theo chữ có thể trượt", got, sampleText)}
		}
		return Check{State: OK}
	}}
}

// Tree đọc thử cây phần tử của app đang ở trước. noWindow: lỗi "không có cửa sổ" không phải hỏng.
func Tree(granted bool, read func() (int, error), noWindow ...error) Probe {
	// app Electron / Chrome chỉ dựng cây khi có người hỏi lần đầu (VS Code mất 3–4 giây) – chờ lâu hơn để không báo hỏng oan
	return Probe{ID: "tree", Name: "Đọc phần tử app đang mở", Screen: true, Limit: 8 * time.Second, Run: func(context.Context) Check {
		if !granted {
			return Check{State: Skip, Msg: "chưa có quyền Trợ năng"}
		}
		n, err := read()
		for _, e := range noWindow {
			if errors.Is(err, e) {
				return Check{State: Skip, Msg: "không có cửa sổ app nào đang mở để thử"}
			}
		}
		switch {
		case err != nil:
			return Check{State: Fail, Msg: err.Error(), Fix: "bấm vào app khác rồi kiểm tra lại; vẫn lỗi thì tắt rồi bật lại quyền Trợ năng cho Ghosthand"}
		case n == 0:
			return Check{State: Warn, Msg: "app đang ở trước không cho đọc phần tử – với app đó dùng tìm ảnh / chữ"}
		}
		return Check{State: OK}
	}}
}
