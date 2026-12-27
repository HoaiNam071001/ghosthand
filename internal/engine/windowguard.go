package engine

import (
	"context"
	"fmt"
	"slices"

	"ghosthand/internal/model"
	"ghosthand/internal/script"
)

// windowMismatchErr – node đặt OnlyInWindow nhưng cửa sổ đích mất hoặc không ở trước (46 C2).
type windowMismatchErr struct{ msg string }

func (e *windowMismatchErr) Error() string { return e.msg }

// guardedTypes – node chuột / phím có công tắc OnlyInWindow (khớp script.VarFields, frontend flow/windowGuard.ts).
var guardedTypes = map[string]bool{model.StepClick: true, model.StepDouble: true, model.StepHold: true, model.StepDrag: true,
	model.StepScroll: true, model.StepPath: true, model.StepText: true, model.StepKey: true}

// guardWindow chặn thao tác khi cửa sổ khớp WinApp + WinTitle không phải cửa sổ đang ở trước. Chưa thao tác gì
// trước khi từ chối – input không bao giờ gõ / bấm nhầm sang app khác. Không đọc được danh sách cửa sổ cũng từ chối.
func (e *Engine) guardWindow(s model.Step) error {
	if !s.OnlyInWindow || !guardedTypes[s.Type] {
		return nil
	}
	wins, err := e.wins.List()
	if err != nil {
		return fmt.Errorf("không kiểm tra được cửa sổ đang ở trước (%w) – node đặt chỉ thao tác trong cửa sổ đã chọn", err)
	}
	i, err := model.MatchWindow(wins, s.WinApp, s.WinTitle, s.WinMatch)
	if err != nil {
		return &invalidErr{err.Error()}
	}
	want := windowLabel(s)
	front, hasFront := foreground(wins)
	if hasFront {
		// cửa sổ đang ở trước khớp là đủ – nhiều cửa sổ cùng app thì MatchWindow chọn theo thứ tự chồng, không đáng tin
		if j, _ := model.MatchWindow([]model.WindowInfo{front}, s.WinApp, s.WinTitle, s.WinMatch); j == 0 {
			e.aimWindow(front, s.WinTitle == "")
			return nil
		}
	}
	if i < 0 {
		return &windowMismatchErr{fmt.Sprintf("không thấy cửa sổ %s (đã đóng hoặc chưa mở)%s – chưa thao tác gì", want, frontNote(front, hasFront))}
	}
	if !hasFront || wins[i].ID != front.ID {
		return &windowMismatchErr{fmt.Sprintf("cửa sổ %s không ở trước%s – chưa thao tác gì; thêm node Cửa sổ (focus) trước node này", want, frontNote(front, hasFront))}
	}
	e.aimWindow(front, s.WinTitle == "")
	return nil
}

// useWindowFrame – node có điểm tính trong cửa sổ (coordSpace window, 66 C4): tìm cửa sổ, đưa lên trước, nhớ khung để tính điểm.
func (e *Engine) useWindowFrame(ctx context.Context, s model.Step) error {
	if s.CoordSpace != script.CoordWindow || len(s.Points) == 0 {
		return nil
	}
	wins, err := e.wins.List()
	if err != nil {
		return err
	}
	w, ok, err := frameWindow(wins, s)
	if err != nil {
		return err
	}
	if !ok {
		return &notFoundErr{msg: fmt.Sprintf("không thấy cửa sổ %s để tính điểm – chưa thao tác gì", windowLabel(s)), detail: windowMiss(s, wins)}
	}
	if front, has := foreground(wins); !has || front.ID != w.ID {
		if err := e.wins.Focus(w.ID); err != nil {
			return err
		}
		if err := Sleep(ctx, focusSettleMs); err != nil {
			return err
		}
		w = e.reread(w) // đang thu nhỏ thì khung cũ rỗng
	}
	e.winFrame = w.Box
	e.aimWindow(w, false)
	return nil
}

// frameWindow – cửa sổ khớp node, ưu tiên cái có tiêu đề: Chrome toàn màn hình (macOS) tách dải tab / thanh địa chỉ thành
// các cửa sổ không tên nằm trên cửa sổ chính, tính điểm theo chúng là sai chỗ.
func frameWindow(wins []model.WindowInfo, s model.Step) (model.WindowInfo, bool, error) {
	titled := slices.DeleteFunc(slices.Clone(wins), func(w model.WindowInfo) bool { return w.Title == "" })
	for _, ws := range [][]model.WindowInfo{titled, wins} {
		i, err := model.MatchWindow(ws, s.WinApp, s.WinTitle, s.WinMatch)
		if err != nil {
			return model.WindowInfo{}, false, &invalidErr{err.Error()}
		}
		if i >= 0 {
			return ws[i], true, nil
		}
	}
	return model.WindowInfo{}, false, nil
}

func windowLabel(s model.Step) string {
	switch {
	case s.WinApp != "" && s.WinTitle != "":
		return fmt.Sprintf("%q · %q", s.WinApp, s.WinTitle)
	case s.WinApp != "":
		return fmt.Sprintf("%q", s.WinApp)
	}
	return fmt.Sprintf("%q", s.WinTitle)
}

func frontNote(w model.WindowInfo, ok bool) string {
	if !ok {
		return ""
	}
	return fmt.Sprintf(" (đang ở trước: %s – %q)", w.App, w.Title)
}
