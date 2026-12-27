package device

import (
	"reflect"
	"testing"

	"ghosthand/internal/model"
)

func TestSecretBoxes(t *testing.T) {
	area := model.Rect{W: 1000, H: 800}
	wins := []model.WindowInfo{{PID: 1, Box: model.Rect{X: 1, Y: 1, W: 1, H: 1}}, {PID: 7, Minimized: true}, {PID: 7, Box: model.Rect{X: 50, Y: 60, W: 300, H: 200}}}
	for name, c := range map[string]struct {
		e    Entry
		want []model.Rect
	}{
		"ô thường":        {Entry{State: EntryClear, PID: 7, Box: model.Rect{W: 5, H: 5}}, nil},
		"biết khung ô":    {Entry{State: EntryProtected, PID: 7, Box: model.Rect{X: 100, Y: 100, W: 50, H: 20}}, []model.Rect{{X: 96, Y: 96, W: 58, H: 28}}},
		"chỉ biết cửa sổ": {Entry{State: EntryProtected, PID: 7}, []model.Rect{{X: 50, Y: 60, W: 300, H: 200}}},
		"không biết gì":   {Entry{State: EntryProtected, PID: 9}, []model.Rect{area}},
	} {
		if got := c.e.SecretBoxes(wins, area); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, muốn %v", name, got, c.want)
		}
	}
}
