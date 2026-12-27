package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ghosthand/internal/ai"
)

// Model rẻ chỉ để tìm chỗ trong ảnh (bước 74 C9): model chính gọi find_on_screen khi phần tử và chữ đều không ra; ảnh chỉ tới model rẻ,
// model chính nhận toạ độ. Ảnh vẫn chụp bằng tool screenshot nên các chốt che màn hình giữ nguyên.

const toolLook = "find_on_screen"

// LookBox – Toolbox có thêm find_on_screen.
type LookBox struct {
	Toolbox
	Eye ai.Provider
}

func (b LookBox) Tools(ctx context.Context) ([]ai.Tool, error) {
	list, err := b.Toolbox.Tools(ctx)
	if err != nil {
		return nil, err
	}
	return append(list, ai.Tool{Name: toolLook, Desc: "Tìm một thứ trên màn hình bằng mắt khi chữ và phần tử đều không ra (biểu tượng, hình). Trả toạ độ chuột để click.",
		Schema: json.RawMessage(`{"type":"object","properties":{"what":{"type":"string","description":"tả thứ cần tìm, vd nút bánh răng góc trên phải"},"window":{"type":"string","description":"chỉ tìm trong cửa sổ có tên này"}},"required":["what"]}`)}), nil
}

func (b LookBox) Call(ctx context.Context, name string, args json.RawMessage) (ai.Result, error) {
	if name != toolLook {
		return b.Toolbox.Call(ctx, name, args)
	}
	var in struct{ What, Window string }
	if _ = json.Unmarshal(args, &in); in.What == "" {
		return ai.Result{}, errors.New("thiếu what")
	}
	shotArgs, _ := json.Marshal(map[string]string{"window": in.Window})
	if in.Window == "" {
		shotArgs = []byte("{}")
	}
	shot, err := b.Toolbox.Call(ctx, "screenshot", shotArgs)
	if err != nil || shot.IsError || len(shot.Images) == 0 {
		return shot, err
	}
	var frame struct {
		Area struct{ X, Y, W, H int }
		// px ảnh × scale = px chuột
		Scale float64
	}
	if err := json.Unmarshal([]byte(shot.Text), &frame); err != nil || frame.Scale <= 0 {
		return ai.Result{}, errors.New("không đọc được khung ảnh chụp")
	}
	reply, err := b.Eye.Ask(ctx, ai.Request{Images: shot.Images[:1], JSON: true,
		Prompt: "Tìm trong ảnh chụp màn hình: " + in.What + `. Trả {"found":true,"x":…,"y":…} với x, y là pixel ở giữa thứ đó trong ảnh, hoặc {"found":false}. Không chắc thì found false.`})
	if err != nil {
		return ai.Result{}, err
	}
	return place(reply, frame.Area.X, frame.Area.Y, frame.Area.W, frame.Area.H, frame.Scale), nil
}

// place đổi px ảnh sang toạ độ chuột; ngoài khung thì coi như không thấy.
func place(reply string, x, y, w, h int, scale float64) ai.Result {
	var at struct {
		Found bool
		X, Y  float64
	}
	i, j := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if i < 0 || j < i || json.Unmarshal([]byte(reply[i:j+1]), &at) != nil {
		return ai.Result{Text: "không đọc được câu trả lời của model nhìn ảnh", IsError: true}
	}
	px, py := int(at.X*scale), int(at.Y*scale)
	if !at.Found || px < 0 || py < 0 || px >= w || py >= h {
		return ai.Result{Text: `{"found":false}`}
	}
	return ai.Result{Text: fmt.Sprintf(`{"found":true,"x":%d,"y":%d,"note":"toạ độ chuột, do model nhìn ảnh đoán – kiểm lại sau khi bấm"}`, x+px, y+py)}
}
