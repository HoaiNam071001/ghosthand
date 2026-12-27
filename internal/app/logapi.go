package app

import (
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"
	"time"

	"ghosthand/internal/applog"
	"ghosthand/internal/doctor"
	"ghosthand/internal/engine"
	"ghosthand/internal/launch"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
)

// Nhật ký của app (bước 76 C8, internal/applog). Chỉ tiến trình app ghi file; lệnh CLI in thẳng ra terminal.

func logDir() (string, error) {
	dir, err := store.ConfigDir()
	return filepath.Join(dir, "logs"), err
}

func (a *App) startLog() {
	dir, err := logDir()
	if err == nil {
		err = applog.Start(dir)
	}
	if err != nil {
		log.Printf("không ghi được nhật ký ra file: %v", err)
	}
	log.Printf("khởi động %s, %s/%s, mở nền: %v", a.AppVersion(), goruntime.GOOS, goruntime.GOARCH, a.background)
}

// logRun – id, nguồn, kết quả, mã lỗi; không ghi tên kịch bản và lời lỗi (có thể chứa chữ trên màn hình).
func logRun(st session.Status, err error) {
	code := ""
	if err != nil {
		code = " (" + engine.Code(err) + ")"
	}
	log.Printf("lượt %s nguồn %s: %s%s, %s", st.RunID, st.Source, st.State, code, time.Duration(st.DurationMs)*time.Millisecond)
}

func logChecks(cs []doctor.Check) {
	for _, c := range doctor.Problems(cs) {
		log.Printf("tự khám %s: %s – %s", c.ID, c.State, c.Msg)
	}
}

// OpenLogFolder mở thư mục nhật ký trong Finder / Explorer.
func (a *App) OpenLogFolder() error {
	dir, err := logDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return launch.OpenTarget(dir, "")
}
