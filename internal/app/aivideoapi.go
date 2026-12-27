package app

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"ghosthand/internal/device"
	"ghosthand/internal/doctor"
	"ghosthand/internal/launch"
	"ghosthand/internal/screenrec"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
)

// Quay màn hình lượt AI (76 C7, internal/screenrec): tắt sẵn, chỉ lúc AI đang thao tác. Lúc nhường, chờ duyệt, chờ người dùng nhập
// mật khẩu thì ngừng quay vì khi đó chính người dùng đang dùng máy.

func videoDir() (string, error) {
	dir, err := store.ConfigDir()
	return filepath.Join(dir, "ai-video"), err
}

func (a *App) startVideo(ctx context.Context) {
	dir, err := videoDir()
	if err != nil || !screenrec.Supported() {
		return
	}
	var entries device.EntryMemory
	r := screenrec.New(dir)
	r.Secret = func() bool { return entries.Resolve(device.ReadEntry()).State == device.EntryProtected }
	r.Hidden = eyes.HiddenPIDs
	r.At = device.Location
	r.Free = doctor.FreeSpace
	r.On = func(on bool) { a.emitUI("ai:video", on) }
	a.video = r
	go r.Serve(ctx)
}

// videoFollow – máy quay theo việc lượt chạy đang làm.
func (a *App) videoFollow(act session.Activity) {
	if a.video == nil {
		return
	}
	acting := slices.Contains([]string{session.DoingCountdown, session.DoingActing, session.DoingWaiting}, act.Doing)
	a.video.Run(acting && act.Source == session.SourceAI && store.CurrentSettings().MCP.RecordVideo)
}

func (a *App) stopVideo(wait time.Duration) {
	if a.video != nil {
		a.video.Finish(wait)
	}
}

// AIVideos – các đoạn đã quay trong một ngày (2026-12-27), cũ trước như dòng thời gian.
func (a *App) AIVideos(day string) []screenrec.Video {
	dir, err := videoDir()
	if err != nil {
		return []screenrec.Video{}
	}
	out := slices.DeleteFunc(screenrec.Videos(dir), func(v screenrec.Video) bool { return v.At.Format(time.DateOnly) != day })
	slices.Reverse(out)
	return out
}

// OpenAIVideo mở một đoạn bằng trình xem video của máy.
func (a *App) OpenAIVideo(name string) error {
	dir, err := videoDir()
	if err != nil {
		return err
	}
	p, err := screenrec.Path(dir, name)
	if err != nil {
		return err
	}
	return launch.OpenTarget(p, "")
}

func clearVideos() error {
	dir, err := videoDir()
	if err != nil {
		return err
	}
	return screenrec.Clear(dir)
}
