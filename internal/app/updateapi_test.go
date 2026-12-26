package app

import (
	"errors"
	"runtime"
	"testing"

	"ghosthand/internal/api"
	"ghosthand/internal/model"
	"ghosthand/internal/model/modeltest"
	"ghosthand/internal/script/scripttest"
	"ghosthand/internal/session"
	"ghosthand/internal/update"
)

// Kịch bản chưa lưu không chặn cập nhật (ghi nháp lúc thoát); đang chạy kịch bản vẫn chặn.
func TestBeginUpdate(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("hệ điều hành chưa hỗ trợ tự cập nhật")
	}
	a := batchApp()
	var assets []update.Asset
	for _, n := range []string{"g.dmg", "g-setup.exe", "g-portable.zip"} {
		assets = append(assets, update.Asset{Name: n}, update.Asset{Name: n + ".sha256"})
	}
	a.upd.set(update.Info{Newer: true, Assets: assets})
	a.SetEditorState("/a.json", true)

	if _, _, err := a.beginUpdate(); err != nil {
		t.Fatalf("chưa lưu vẫn phải cập nhật được: %v", err)
	}
	a.endUpdate(nil)
	if err := a.quitBlocker("thoát"); !errors.Is(err, api.ErrUnsaved) {
		t.Errorf("API /quit vẫn phải chặn khi chưa lưu: %v", err)
	}

	wait := modeltest.Node("s1", "n1", model.StepWait, func(s *model.Step) { s.DelayAfter = 60000 })
	id, err := a.sess.Start(scripttest.Linear(model.Script{Name: "cho", Loops: 1, Steps: []model.Step{wait}}), nil, session.Options{NoHistory: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.sess.Stop(id, session.StopByAPI)
	if _, _, err := a.beginUpdate(); !errors.Is(err, session.ErrBusy) {
		t.Errorf("đang chạy kịch bản phải chặn: %v", err)
	}
	if a.upd.busy {
		t.Error("bị chặn thì phải nhả cờ đang cài")
	}
}
