package mcpsrv

import (
	"fmt"
	"slices"
	"strings"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/session"
)

// Cụm node của run_step (72): AI gửi vài thao tác đã chắc trong một lần gọi. Trần nhỏ + chỉ thao tác trên cửa sổ đang mở, vì giữa cụm
// không ai nhìn màn hình; việc có hậu quả ngoài màn hình (lệnh, tệp, HTTP, mở / thoát app) phải đi từng step.

const (
	burstMaxNodes  = 12
	burstMaxS      = 20
	burstGraceS    = 8
	burstNodeMs    = 5000 // một node chờ / giữ tối đa
	burstMaxChars  = 500  // tổng chữ gõ của cụm
	burstMaxPress  = 3    // số lần nhấn / số phím của một node
	burstAltAction = "chạy riêng bằng step, hoặc cả đoạn bằng run_script"
)

var burstTypes = []string{model.StepClick, model.StepDouble, model.StepHold, model.StepDrag, model.StepPath, model.StepClickImage, model.StepText, model.StepKey,
	model.StepScroll, model.StepWait, model.StepWaitImage, model.StepWaitPixel, model.StepWaitScreen, model.StepWaitUIEvent, model.StepElementRead, model.StepElementAction}

// checkBurst – cụm có chạy được không, trước khi đụng máy; rút TimeoutMs của node chờ xuống trần (chỉ lượt này, nháp giữ số AI viết).
func checkBurst(steps []model.Step) error {
	if len(steps) > burstMaxNodes {
		return fmt.Errorf("steps có %d node, tối đa %d – chia thành nhiều lần gọi", len(steps), burstMaxNodes)
	}
	chars := 0
	for i := range steps {
		s := &steps[i]
		chars += len([]rune(s.Text))
		switch {
		case !slices.Contains(burstTypes, s.Type):
			return fmt.Errorf("node %s (%s) không chạy theo cụm được – %s", s.Ref, s.Type, burstAltAction)
		case s.Retry != nil:
			return fmt.Errorf("node %s có retry: trong cụm, node lỗi thì dừng để xem lại – bỏ retry hoặc %s", s.Ref, burstAltAction)
		case max(s.DelayAfter, s.HoldMs, s.DragMs) > burstNodeMs:
			return fmt.Errorf("node %s chờ / giữ quá %d ms – dùng node chờ có điều kiện, hoặc %s", s.Ref, burstNodeMs, burstAltAction)
		case max(s.Clicks, len(s.Keys)) > burstMaxPress:
			return fmt.Errorf("node %s nhấn quá %d lần – %s", s.Ref, burstMaxPress, burstAltAction)
		}
		s.TimeoutMs = min(s.TimeoutMs, burstNodeMs)
	}
	if chars > burstMaxChars {
		return fmt.Errorf("cụm gõ %d ký tự, tối đa %d – chia nhỏ", chars, burstMaxChars)
	}
	return nil
}

func nodeIDs(steps []model.Step) []string {
	ids := make([]string, len(steps))
	for i, s := range steps {
		ids[i] = s.ID
	}
	return ids
}

// finished – bao nhiêu node đầu đã chạy xong không lỗi.
func finished(steps []model.Step, res []model.StepResult) int {
	n := 0
	for n < len(steps) && n < len(res) && res[n].NodeID == steps[n].ID && res[n].Status != model.StatusFail && res[n].Status != model.StatusCancelled {
		n++
	}
	return n
}

// burstNote – cụm xong tới đâu, vì sao dừng, node nào chưa chạy (để AI gửi đúng phần còn lại, không gõ lại chữ đã gõ).
func burstNote(name string, steps []model.Step, tr session.Trace, done, total int) string {
	head := fmt.Sprintf("Cụm: xong %d/%d node, nháp %q có %d node.", done, len(steps), name, total)
	if done == len(steps) {
		return head + " Tiếp: run_step, hoặc draft save."
	}
	rest := done
	switch {
	case tr.Cut != nil:
		head += fmt.Sprintf(" Dừng (%s): %s.", tr.Cut.Why, tr.Cut.Note)
		if tr.Cut.Why == engine.CutTouched {
			head += " Hỏi người dùng trước khi làm tiếp."
		}
	case len(tr.Results) > done || tr.State != session.StateSuccess:
		rest++
		head += fmt.Sprintf(" Node %s %s – KHÔNG vào nháp, có thể đã làm dở: xem ảnh rồi sửa / làm lại phần thiếu.", steps[done].Ref, haltText(tr))
	}
	if rest >= len(steps) {
		return head
	}
	var left []string
	for _, s := range steps[rest:] {
		left = append(left, s.Ref+" "+s.Type)
	}
	return head + fmt.Sprintf(" CHƯA chạy: %s. Nhìn lại màn hình rồi chỉ gửi phần này, đừng gửi lại cả cụm.", strings.Join(left, ", "))
}

func haltText(tr session.Trace) string {
	if tr.State == session.StateFail {
		return "lỗi"
	}
	return "bị dừng giữa chừng"
}
