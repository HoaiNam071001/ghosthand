package annotate

import (
	"slices"
	"sync"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// keepFor – hình tự xoá sau ngần này dù ai đó quên Clear: hình còn sót mà bấm xuyên qua được là thứ khó hiểu nhất với người dùng.
const keepFor = 10 * time.Minute

var live struct {
	mu   sync.Mutex
	stop chan struct{} // khác nil khi đang có hình
}

// Show thay mọi hình đang hiện bằng shapes; rỗng = xoá hết. Bố trí màn hình đổi thì tự xoá (toạ độ cũ không còn đúng).
func Show(shapes []Shape) error { return ShowFor(shapes, keepFor) }

// ShowFor – như Show, tự xoá sau keep.
func ShowFor(shapes []Shape, keep time.Duration) error {
	screens := device.Displays()
	displays := make([]Display, len(screens))
	for i, r := range screens {
		displays[i] = Display{r, device.DPIScale(r)}
	}
	placed, err := Layout(shapes, displays)
	live.mu.Lock()
	defer live.mu.Unlock()
	if live.stop != nil {
		close(live.stop)
		live.stop = nil
	}
	if err != nil || len(placed) == 0 {
		hide()
		return err
	}
	show(placed)
	live.stop = make(chan struct{})
	go expire(live.stop, screens, keep)
	return nil
}

// Clear xoá mọi hình.
func Clear() { _ = Show(nil) }

func expire(stop <-chan struct{}, screens []model.Rect, keep time.Duration) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	end := time.After(keep)
	for {
		select {
		case <-stop:
			return
		case <-end:
		case <-tick.C:
			if slices.Equal(device.Displays(), screens) {
				continue
			}
		}
		live.mu.Lock()
		defer live.mu.Unlock()
		select {
		case <-stop: // vừa có hình mới
		default:
			live.stop = nil
			hide()
		}
		return
	}
}
