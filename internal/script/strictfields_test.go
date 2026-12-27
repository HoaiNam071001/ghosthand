package script

import (
	"encoding/json"
	"strings"
	"testing"

	"ghosthand/internal/model"
)

// Viết sai / thiếu trường phải là lỗi, không chạy với mặc định (66: click {"x","y"} từng bấm ở 0,0).
func TestExpandRejectsWrongFields(t *testing.T) {
	bad := map[string][]string{
		`{"type":"click","x":800,"y":145}`:                    {`"x"`, "points", "coordSpace"},
		`{"type":"click"}`:                                    {"thiếu điểm"},
		`{"type":"hold"}`:                                     {"thiếu điểm"},
		`{"type":"drag","points":[{"x":1,"y":2}]}`:            {"thiếu điểm"},
		`{"type":"waitPixel","color":"#fff000"}`:              {"thiếu điểm"},
		`{"type":"click","points":[{"left":800,"top":145}]}`:  {`"left"`},
		`{"type":"waitImage","findBy":"text","selektor":"x"}`: {`"selektor"`, "findText"},
	}
	for src, want := range bad {
		var c Compact
		if err := json.Unmarshal([]byte(`{"steps":[`+src+`]}`), &c); err != nil {
			t.Fatal(err)
		}
		sc, err := Expand(c)
		if err == nil {
			_, err = Checked(sc)
		}
		if err == nil {
			t.Errorf("%s: phải báo lỗi", src)
			continue
		}
		for _, w := range want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: lỗi %q thiếu %q", src, err, w)
			}
		}
	}
}

// update_script: đè trường không có vào node đang có cũng là lỗi; trường thật (viết hoa khác) vẫn nhận.
func TestPatchRejectsWrongFields(t *testing.T) {
	sc := compactScript(t, `{"steps":[{"type":"click","points":[{"x":5,"y":6}]}]}`)
	if _, _, err := ApplyPatch(sc, Patch{Steps: []json.RawMessage{json.RawMessage(`{"ref":"n1","x":9}`)}}); err == nil || !strings.Contains(err.Error(), "points") {
		t.Errorf("trường lạ khi sửa: %v", err)
	}
	out, _, err := ApplyPatch(sc, Patch{Steps: []json.RawMessage{json.RawMessage(`{"ref":"n1","clicks":2}`)}})
	if err != nil || out.Steps[0].Clicks != 2 || out.Steps[0].Points[0] != (model.Point{X: 5, Y: 6}) {
		t.Errorf("sửa trường thật: %+v, %v", out.Steps[0], err)
	}
}

// Điểm (0, 0) là giá trị thật: Shrink phải ghi ra, đọc lại không mất.
func TestShrinkKeepsZeroPoint(t *testing.T) {
	sc := compactScript(t, `{"steps":[{"type":"click","points":[{"x":0,"y":0}]}]}`)
	sh, err := Shrink(sc)
	if err != nil || !strings.Contains(string(sh.Steps[0]), `"points"`) {
		t.Fatalf("%s, %v", sh.Steps[0], err)
	}
}
