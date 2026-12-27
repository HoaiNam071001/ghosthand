package engine

import (
	"fmt"

	"ghosthand/internal/device"
	"ghosthand/internal/model"
)

// Lượt AI không đưa chuột vào góc dừng khẩn cấp (66 C3): toạ độ ở đó gần như luôn là viết sai, và chuột nằm lại góc thì
// lần chạy kế dừng ngay. Từ chối trước khi di chuột. Kịch bản người dùng tự chạy không bị chặn – bấm góc là cố ý
// (Hot Corners, nút Start).

// cornerErr – điểm nằm trong góc dừng khẩn cấp (StepError code failsafe_zone).
type cornerErr struct{ msg string }

func (e *cornerErr) Error() string { return e.msg }

// checkCorner – lỗi nếu (x, y) trong góc dừng khẩn cấp (Options.AvoidCorners bật).
func (e *Engine) checkCorner(x, y int) error {
	if !e.avoidCorners || !device.InHardCorner(x, y, e.displays) {
		return nil
	}
	return &cornerErr{fmt.Sprintf("điểm X %d Y %d nằm ở góc màn hình – vùng dừng khẩn cấp, chưa di chuột / bấm gì; kiểm tra lại points (cách góc ít nhất %d px)", x, y, device.CornerSize)}
}

// checkCorners – như checkCorner cho mọi điểm của một nét kéo / vẽ, kiểm hết trước khi nhấn nút.
func (e *Engine) checkCorners(pts ...model.Point) error {
	for _, p := range pts {
		if err := e.checkCorner(p.X, p.Y); err != nil {
			return err
		}
	}
	return nil
}
