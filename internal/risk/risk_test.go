package risk

import "testing"

func TestLabel(t *testing.T) {
	high := []string{"Gửi", "GỬI", "Gui", "Gửi tin nhắn", "Thanh toán", "Thanh toán ngay 120.000đ", "thanh toan", "Mua ngay", "Đặt hàng", "Đặt mua", "Xoá", "Xóa", "Xoá vĩnh viễn",
		"Xóa 3 mục đã chọn", "Đăng", "Đăng bài", "Chuyển khoản", "Chuyển tiền", "Rút tiền", "Ký", "Ký và gửi", "Phê duyệt", "Duyệt", "Đăng xuất", "Huỷ đơn hàng", "Khoá tài khoản",
		"Delete", "Delete forever", "Remove from cart", "Send", "Send now", "Send message", "Submit", "Submit order", "Post", "Publish", "Pay $30.00", "Buy now", "Place order",
		"Checkout", "Proceed to checkout", "Transfer", "Approve", "Log out", "Sign out", "Uninstall", "Reset", "Erase Mac"}
	routine := []string{"", "Đăng nhập", "Đăng ký", "dang nhap", "Dang ky", "Gửi lại mã", "Thư đã gửi", "Đã gửi", "Mùa hè", "Kỳ này", "Nhật ký hoạt động", "Trình duyệt", "Mua sắm",
		"Đơn hàng", "Bộ lọc", "Xoá bộ lọc", "Tìm kiếm", "Lưu", "Tiếp tục", "Đóng", "Huỷ", "Thêm vào giỏ", "Giao diện", "Gửi phản hồi", "Bài đăng của bạn",
		"Sign in", "Sign up", "Orders", "Order history", "Send feedback", "Sender", "Posts", "Design", "Assign", "Reset zoom", "Buyer guide", "Payment methods", "Cancel", "OK", "Save", "Next",
		"Đơn hàng của bạn đã được gửi đi hôm nay, thanh toán khi nhận hàng nhé bạn", "Format", "Định dạng"}
	for _, s := range high {
		if l, _ := Label(s); l != High {
			t.Errorf("%q phải là High", s)
		}
	}
	for _, s := range routine {
		if l, w := Label(s); l != Routine {
			t.Errorf("%q bị coi là High vì %q", s, w)
		}
	}
}

func TestKeysTyping(t *testing.T) {
	for _, c := range []struct {
		mods []string
		key  string
		want Level
	}{{[]string{"cmd"}, "enter", High}, {[]string{"Ctrl"}, "Enter", High}, {nil, "enter", Routine}, {[]string{"shift"}, "delete", High}, {[]string{"cmd"}, "q", High},
		{[]string{"ctrl"}, "q", Routine}, {[]string{"alt"}, "f4", High}, {[]string{"cmd"}, "s", Routine}, {[]string{"shift"}, "enter", Routine}} {
		if got := Keys(c.mods, c.key); got != c.want {
			t.Errorf("%v+%s: %v", c.mods, c.key, got)
		}
	}
	if Typing("Terminal", "ls\n") != High || Typing("WindowsTerminal.exe", "dir\n") != High || Typing("Terminal", "ls") != Routine || Typing("Notes", "a\nb") != Routine {
		t.Error("gõ lệnh vào terminal")
	}
}
