package model

import (
	"fmt"
	"strconv"
	"strings"
)

// Chọn cửa sổ theo một ô tên (tool chụp / đọc màn hình của AI): chữ ngắn dễ khớp nhiều cửa sổ, lấy đại cái trên cùng thì AI
// nhìn nhầm chỗ mà không biết (69 C7). Node của kịch bản vẫn dùng MatchWindow.

// RankWindows – các cửa sổ khớp query ở bậc cao nhất có kết quả: đúng "#id" > đúng cả tiêu đề > đúng tên app > tiêu đề kết thúc
// bằng > tiêu đề / app chứa. Bỏ cửa sổ thu nhỏ; cùng bậc mà có cửa sổ mang tiêu đề thì bỏ cái không tiêu đề (cửa sổ phụ).
func RankWindows(ws []WindowInfo, query string) []WindowInfo {
	q := foldName(query)
	if q == "" {
		return nil
	}
	if id, err := strconv.ParseUint(strings.TrimPrefix(q, "#"), 10, 64); err == nil && q[0] == '#' {
		for _, w := range ws {
			if w.ID == id {
				return []WindowInfo{w}
			}
		}
		return nil
	}
	app := func(w WindowInfo, mode string) bool {
		ok, _ := MatchApp(w.App, w.AppID, query, mode)
		return ok
	}
	for _, match := range []func(w WindowInfo) bool{
		func(w WindowInfo) bool { return foldName(w.Title) == q },
		func(w WindowInfo) bool { return app(w, MatchExact) },
		func(w WindowInfo) bool { return strings.HasSuffix(foldName(w.Title), q) },
		func(w WindowInfo) bool { return strings.Contains(foldName(w.Title), q) || app(w, MatchContains) },
	} {
		var best, titled []WindowInfo
		for _, w := range ws {
			if w.Minimized || !match(w) {
				continue
			}
			if best = append(best, w); w.Title != "" {
				titled = append(titled, w)
			}
		}
		if len(titled) > 0 {
			return titled
		}
		if len(best) > 0 {
			return best
		}
	}
	return nil
}

// WindowList – tối đa n cửa sổ dạng `app – "tiêu đề" #id` để hỏi lại chọn cái nào.
func WindowList(ws []WindowInfo, n int) string {
	var out []string
	for _, w := range ws[:min(n, len(ws))] {
		out = append(out, fmt.Sprintf("%s – %q #%d", w.App, w.Title, w.ID))
	}
	if len(ws) > n {
		out = append(out, fmt.Sprintf("… còn %d", len(ws)-n))
	}
	return strings.Join(out, "; ")
}
