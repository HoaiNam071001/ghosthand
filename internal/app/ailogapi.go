package app

import (
	"errors"

	"ghosthand/internal/model"
	"ghosthand/internal/store"
)

// Dòng thời gian của AI (bước 76 C6): Lịch sử chạy → AI đã làm. Ghi ở store.AILog, mốc do session/timeline.go tạo.

func newAILog() *store.AILog {
	dir, err := store.ConfigDir()
	if err != nil {
		return nil
	}
	return store.NewAILog(dir)
}

// AILogDays – các ngày có nhật ký (2026-12-27), mới nhất trước.
func (a *App) AILogDays() []string {
	if a.aiLog == nil {
		return []string{}
	}
	return a.aiLog.Days()
}

// AILogEvents – các mốc của một ngày, cũ trước.
func (a *App) AILogEvents(day string) ([]model.RunEvent, error) {
	if a.aiLog == nil {
		return []model.RunEvent{}, nil
	}
	return a.aiLog.Events(day)
}

// AILogImage – ảnh nhỏ quanh chỗ bấm (Clip.Before / After) dạng data URL.
func (a *App) AILogImage(day, name string) (string, error) {
	if a.aiLog == nil {
		return "", nil
	}
	return a.aiLog.Image(day, name)
}

// ClearAILog xoá toàn bộ dòng thời gian và video của AI (người dùng bấm Xoá).
func (a *App) ClearAILog() error {
	err := clearVideos()
	if a.aiLog == nil {
		return err
	}
	return errors.Join(err, a.aiLog.Clear())
}
