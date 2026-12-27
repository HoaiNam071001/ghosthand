// Package selfcheck – tự thử nhìn, tìm, bấm (bước 76 C3): app mở một nút ở chỗ ngẫu nhiên trong cửa sổ của chính nó, chạy kịch
// bản thật tìm chữ → bấm → chờ chữ đổi. Khác doctor (chỉ xem điều kiện): ở đây chuột đi thật và cú bấm phải tới nơi.
package selfcheck

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"ghosthand/internal/doctor"
	"ghosthand/internal/model"
)

// Target – nút cần bấm: chữ trước / sau khi bấm (số ngẫu nhiên để không khớp nhầm chữ khác trên màn), chỗ đặt theo % cửa sổ.
type Target struct {
	Label string `json:"label"`
	Done  string `json:"done"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}

func newTarget() Target {
	a := 1000 + rand.IntN(4000)
	return Target{Label: fmt.Sprintf("GO %d", a), Done: fmt.Sprintf("OK %d", a+4321), X: 15 + rand.IntN(70), Y: 25 + rand.IntN(55)}
}

// Stage – cửa sổ mẫu và máy chạy kịch bản. App nối thật, test dùng bản giả.
type Stage struct {
	Show    func(ctx context.Context, t Target) (model.Rect, error)                     // hiện nút, trả khung cửa sổ (toạ độ màn hình)
	Pressed func() bool                                                                 // nút đã nhận cú bấm
	Play    func(ctx context.Context, sc model.Script, on func(model.StepResult)) error // chạy kịch bản bằng thiết bị thật
	Close   func()
}

const (
	limit    = 30 * time.Second
	stepWait = 6000 // ms
)

// Run thử một lượt. Kết quả luôn đủ bốn dòng; dòng sau chỗ hỏng thì bỏ qua.
func Run(ctx context.Context, st Stage) []doctor.Check {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out := []doctor.Check{
		{ID: "window", Name: "Mở cửa sổ mẫu", State: doctor.Skip},
		{ID: "see", Name: "Nhìn thấy nút", State: doctor.Skip},
		{ID: "press", Name: "Bấm trúng nút", State: doctor.Skip},
		{ID: "react", Name: "Thấy nút đổi chữ", State: doctor.Skip},
	}
	t := newTarget()
	defer st.Close()
	start := time.Now()
	area, err := st.Show(ctx, t)
	out[0].Ms = time.Since(start).Milliseconds()
	if err != nil {
		out[0].State, out[0].Msg, out[0].Fix = doctor.Fail, err.Error(), "mở lại Ghosthand rồi thử lại"
		return out
	}
	out[0].State = doctor.OK
	sc, err := script(t, area)
	if err != nil {
		out[1].State, out[1].Msg = doctor.Fail, err.Error()
		return out
	}
	row := 1
	err = st.Play(ctx, sc, func(r model.StepResult) {
		if row >= len(out) {
			return
		}
		out[row].Ms = r.DurationMs
		if out[row].State = doctor.OK; r.Status != model.StatusSuccess {
			out[row].State = doctor.Fail
			if r.Error != nil {
				out[row].Msg = r.Error.Message
			}
		}
		row++
	})
	judge(out, st.Pressed(), err)
	return out
}

// judge – ghép kết quả của kịch bản với việc nút có thật sự nhận cú bấm không, và nói cách sửa.
func judge(out []doctor.Check, pressed bool, err error) {
	see, press, react := &out[1], &out[2], &out[3]
	if err != nil && see.State != doctor.Fail && press.State != doctor.Fail && react.State != doctor.Fail { // dừng giữa chừng, lỗi ngoài node
		for i := range out {
			if out[i].State == doctor.Skip {
				out[i].State, out[i].Msg = doctor.Fail, err.Error()
				break
			}
		}
	}
	if see.State == doctor.Fail {
		see.Fix = "cửa sổ mẫu bị che, hoặc chụp màn hình / đọc chữ có vấn đề – chạy ghosthand doctor"
	}
	if press.State == doctor.OK && !pressed {
		press.State, press.Msg = doctor.Fail, "chuột đã bấm nhưng nút không nhận được"
	}
	if press.State == doctor.Fail {
		press.Fix = "macOS: tắt rồi bật lại quyền Trợ năng cho Ghosthand; Windows: đóng app chạy quyền quản trị đang ở trước"
		if react.State == doctor.Fail { // hệ quả của việc bấm trượt, không phải lỗi thứ hai
			react.State, react.Msg = doctor.Skip, ""
		}
	}
	if react.State == doctor.Fail {
		react.Fix = "nút đã nhận cú bấm nhưng app không đọc ra chữ mới – chạy ghosthand doctor xem mục Đọc chữ"
	}
}

func script(t Target, area model.Rect) (model.Script, error) {
	see, err := model.NewStep(model.StepWaitImage)
	if err != nil {
		return model.Script{}, err
	}
	press, err := model.NewStep(model.StepClickImage)
	if err != nil {
		return model.Script{}, err
	}
	react, err := model.NewStep(model.StepWaitImage)
	if err != nil {
		return model.Script{}, err
	}
	see.FindBy, see.FindText = model.FindByText, t.Label
	press.ImageFrom = see.ID
	react.FindBy, react.FindText = model.FindByText, t.Done
	steps := []model.Step{see, press, react}
	for i := range steps {
		steps[i].Ref = fmt.Sprintf("n%d", i+1)
		steps[i].TimeoutMs, steps[i].IntervalMs, steps[i].DelayAfter = stepWait, 300, 100
	}
	return model.Script{Name: "self-check", Loops: 1, Region: &area, Steps: steps, Start: see.ID, Edges: []model.Edge{
		{ID: "e1", From: see.ID, Port: model.PortSuccess, To: press.ID},
		{ID: "e2", From: press.ID, Port: model.PortSuccess, To: react.ID},
	}}, nil
}
