package device

import (
	"os"

	"ghosthand/internal/model"
)

// OwnWindow – khung cửa sổ của app này đang hiện (false = không hiện). SystemWindows.List bỏ cửa sổ của chính app.
func OwnWindow() (model.Rect, bool) {
	self := uint32(os.Getpid())
	var best model.Rect
	for _, w := range topWindows() {
		if w.pid != self || w.minimized {
			continue
		}
		if r := frameRect(w.hwnd).rect(); r.W*r.H > best.W*best.H {
			best = r
		}
	}
	return best, best.W > 0
}
