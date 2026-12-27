// Package aiviewtest – mắt AI giả cho test phiên chạy: màn hình trắng đứng yên, không cửa sổ nào (không chụp máy đang chạy test).
package aiviewtest

import (
	"image"
	"image/color"

	"ghosthand/internal/aiview"
	"ghosthand/internal/device/devicetest"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
)

type blank struct{}

func (blank) Capture(r model.Rect) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, r.W, r.H)), nil
}
func (blank) Pixel(int, int) (color.RGBA, error) { return color.RGBA{}, nil }
func (blank) DPIScale(model.Rect) float64        { return 1 }

// Blank – View giả, không luật nào.
func Blank() *aiview.View {
	return &aiview.View{Rules: func() policy.Rules { return policy.Rules{} }, Screen: blank{}, Windows: &devicetest.FakeWindows{}, Apps: &devicetest.FakeApps{},
		Elems: &devicetest.FakeElements{}, Shot: func(r model.Rect, _ []int) (image.Image, error) { return blank{}.Capture(r) }}
}
