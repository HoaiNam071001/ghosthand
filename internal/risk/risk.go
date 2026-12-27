// Package risk – nhận ra cú bấm / phím có hậu quả lớn (gửi, trả tiền, xoá) qua nhãn nút (70 C4). Là lưới đỡ, không phải
// tường: nút chỉ có icon hoặc nhãn lạ thì không nhận ra.
package risk

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"ghosthand/internal/textop"
)

type Level int

const (
	Routine Level = iota
	High
)

// maxWords – nhãn dài hơn là nội dung (dòng thư, bài viết) chứ không phải nút.
const maxWords = 8

// So theo từ nguyên. Tiếng Việt so có dấu; nhãn không có dấu nào thì so bản bỏ dấu.
var viWords = []string{"xoá", "xóa", "huỷ đơn", "hủy đơn", "huỷ đăng ký", "hủy đăng ký", "gỡ cài đặt", "đặt lại", "định dạng ổ", "gửi", "đăng", "chia sẻ công khai",
	"thanh toán", "trả tiền", "mua", "đặt hàng", "đặt mua", "đặt vé", "chuyển khoản", "chuyển tiền", "rút tiền", "nạp tiền", "ký", "duyệt",
	"phê duyệt", "xác nhận giao dịch", "đăng xuất", "khoá tài khoản", "khóa tài khoản"}

var enWords = []string{"delete", "remove", "erase", "uninstall", "reset", "send", "submit", "post", "publish", "pay", "buy", "purchase", "order",
	"checkout", "check out", "transfer", "withdraw", "sign", "approve", "confirm payment", "log out", "logout", "sign out", "deactivate", "unsubscribe"}

// Cụm chứa từ trên nhưng vô hại – bỏ khỏi nhãn trước khi so.
var viSafe = []string{"đăng nhập", "đăng ký", "gửi lại mã", "gửi mã", "đã gửi", "thư đã gửi", "gửi phản hồi", "gửi góp ý", "đã xoá", "đã xóa", "đã đăng", "đã mua",
	"xoá bộ lọc", "xóa bộ lọc", "xoá tìm kiếm", "xóa tìm kiếm", "đặt lại bộ lọc", "đặt lại thu phóng", "mua sắm", "nhật ký", "ký tự", "ký hiệu",
	"chữ ký", "trình duyệt", "duyệt web", "duyệt tệp", "duyệt file", "lịch sử thanh toán", "phương thức thanh toán", "lịch sử mua hàng", "tin đăng", "bài đăng", "người đăng", "ngày đăng"}

var enSafe = []string{"sign in", "sign up", "sign language", "send feedback", "send code", "resend code", "undo send", "order history", "order by", "order details",
	"order status", "my order", "track order", "sort order", "purchase history", "payment history", "transfer history", "remove filter", "remove filters",
	"reset zoom", "reset filter", "reset filters", "reset view", "post code", "checkout history"}

// Label – mức của nút có nhãn s và từ làm nó thành High.
func Label(s string) (Level, string) {
	if len(tokens(s)) > maxWords {
		return Routine, ""
	}
	return Sentence(s)
}

// Sentence như Label nhưng nhận cả câu dài: câu lệnh người dùng nói ra (75 C4).
func Sentence(s string) (Level, string) {
	words := tokens(s)
	if len(words) == 0 {
		return Routine, ""
	}
	text := " " + strings.Join(words, " ") + " "
	fold := func(w string) string { return w }
	if textop.StripAccents(text) == text { // nhãn không dấu: có thể là tiếng Việt gõ không dấu
		fold = textop.StripAccents
	}
	has := func(p string) string { return " " + p + " " }
	for _, p := range viSafe {
		text = strings.ReplaceAll(text, has(fold(p)), " | ")
	}
	for _, p := range enSafe {
		text = strings.ReplaceAll(text, has(p), " | ")
	}
	for _, p := range viWords {
		if strings.Contains(text, has(fold(p))) {
			return High, p
		}
	}
	for _, p := range enWords {
		if strings.Contains(text, has(p)) {
			return High, p
		}
	}
	return Routine, ""
}

func tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(norm.NFC.String(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Keys – mức của tổ hợp phím: gửi (Cmd / Ctrl + Enter), xoá, đóng / thoát app. Enter đơn không tính – nhầm quá nhiều.
func Keys(mods []string, key string) Level {
	key = strings.ToLower(key)
	has := func(names ...string) bool {
		return slices.ContainsFunc(mods, func(m string) bool { return slices.Contains(names, strings.ToLower(m)) })
	}
	del := key == "delete" || key == "backspace"
	switch {
	case has("cmd", "command", "ctrl", "control") && (key == "enter" || key == "return" || del):
		return High
	case has("shift") && key == "delete", has("alt", "option") && key == "f4", has("cmd", "command") && key == "q":
		return High
	}
	return Routine
}

// terminals – app nhận lệnh: gõ chữ có xuống dòng là chạy lệnh.
var terminals = []string{"terminal", "iterm", "iterm2", "warp", "ghostty", "kitty", "alacritty", "powershell", "pwsh", "cmd", "windowsterminal", "wt", "conhost"}

// Typing – mức của việc gõ text vào app.
func Typing(app, text string) Level {
	app = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(app)), ".exe")
	if strings.ContainsAny(text, "\r\n") && slices.Contains(terminals, app) {
		return High
	}
	return Routine
}
