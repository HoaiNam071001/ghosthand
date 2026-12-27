package script

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"ghosthand/internal/model"
)

// Node dạng gọn viết sai trường phải báo lỗi, không lặng lẽ chạy với mặc định (66): AI ghi click {"x":800,"y":145} mà
// không ai nói gì thì node bấm ở điểm mặc định (0, 0).

// blankStep – mặc định của loại node cho dạng gọn: như NewStep (người dùng thêm node trên canvas) nhưng không điền sẵn
// điểm – thiếu points phải là lỗi. Expand và Shrink dùng chung nên điểm luôn được ghi ra.
func blankStep(stepType string) (model.Step, error) {
	s, err := model.NewStep(stepType)
	if err != nil {
		return s, err
	}
	s.Points = []model.Point{}
	return s, nil
}

// fieldHints – trường AI hay viết nhầm → cách viết đúng.
var fieldHints = map[string]string{
	"x": pointsHint, "y": pointsHint, "point": pointsHint, "position": pointsHint, "coords": pointsHint, "coordinates": pointsHint,
	"key":      `phím dùng keys: "cmd+s" hoặc keys + modifiers`,
	"ms":       "node wait dùng delayAfter (ms); node chờ khác dùng timeoutMs",
	"duration": "node wait dùng delayAfter (ms), hold dùng holdMs, drag / path dùng dragMs",
	"seconds":  "thời gian tính bằng ms: delayAfter / timeoutMs",
	"timeout":  "dùng timeoutMs (ms)",
	"selector": "dùng selectors: [\"…\"] (danh sách)",
	"window":   `bấm trong một cửa sổ: coordSpace: "window" + winApp / winTitle`,
	"query":    "tìm chữ dùng findBy: \"text\" + findText",
}

const pointsHint = `toạ độ ghi ở points: [{"x":800,"y":145}], thêm coordSpace: "absolute" nếu là toạ độ màn hình (như ảnh screenshot), "window" + winApp / winTitle nếu tính trong cửa sổ`

// checkRawFields – raw có trường model.Step không có (kể cả trong points, cases…) → lỗi kèm gợi ý + trường của loại đó.
// Trường có thật nhưng loại này không dùng thì bỏ qua: file đổi loại node vẫn mang trường cũ.
func checkRawFields(raw json.RawMessage, stepType string) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s model.Step
	err := dec.Decode(&s)
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	_, name, unknown := strings.Cut(err.Error(), "unknown field ")
	if !unknown {
		return nil // sai kiểu dữ liệu: bước đọc vào model.Step ngay sau báo rõ hơn
	}
	name = strings.Trim(name, `"`)
	msg := fmt.Sprintf("trường %q không có ở node %s", name, stepType)
	if h := fieldHints[strings.ToLower(name)]; h != "" {
		msg += " – " + h
	}
	if own := ownFields(stepType); len(own) > 0 {
		msg += fmt.Sprintf(" (trường của %s: %s)", stepType, strings.Join(own, ", "))
	}
	return errors.New(msg)
}

// ownFields – trường riêng của loại node theo tài liệu cho AI ("points[1]" → points).
func ownFields(stepType string) []string {
	var out []string
	for _, d := range model.StepTypeDocs() {
		if d.Type != stepType {
			continue
		}
		for _, f := range d.Fields {
			if f, _, _ = strings.Cut(f, "["); !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}
