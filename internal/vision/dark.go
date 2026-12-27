package vision

import "image"

// AllBlack – ảnh đen hoàn toàn: chưa có quyền chụp, màn hình tắt hoặc bị khoá. Xem lưới 32×32 điểm là đủ: màn hình thật luôn
// có thanh menu, chữ, viền sáng hơn đen tuyệt đối.
func AllBlack(img image.Image) bool {
	b := img.Bounds()
	const n = 32
	for y := range n {
		for x := range n {
			r, g, bl, _ := img.At(b.Min.X+(2*x+1)*b.Dx()/(2*n), b.Min.Y+(2*y+1)*b.Dy()/(2*n)).RGBA()
			if r|g|bl > 0x0300 {
				return false
			}
		}
	}
	return true
}
