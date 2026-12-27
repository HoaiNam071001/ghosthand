package session

import (
	"context"
	"image"
	"time"

	"ghosthand/internal/aiview"
	"ghosthand/internal/annotate"
	"ghosthand/internal/device"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
	"ghosthand/internal/power"
	"ghosthand/internal/secrets"
	"ghosthand/internal/store"
	"ghosthand/internal/web"
	"ghosthand/internal/wisp"
)

// Deps – thiết bị + lưu trữ một phiên dùng; trường nil = bản thật. Test thay bằng bản giả.
type Deps struct {
	Input       func() device.Input
	Screen      func() model.Rect
	Displays    func() []model.Rect
	Now         func() time.Time
	AllowDanger func(sc model.Script, path, confirm string) (bool, error)
	// Browser – trình duyệt cho node web theo Cài đặt (Chrome của app / Wisp – bước 62, nối lười); close gọi khi phiên xong.
	Browser func(move func(x, y int) error) (b web.Browser, close func(), err error)
	// Corners – dừng khẩn khi chuột chạm góc màn hình (chạy tới khi ctx huỷ).
	Corners func(ctx context.Context, in *device.TrackingInput, onHit func())
	// EntryProbe – ô đang nhận phím có phải ô mật khẩu không (68, chỉ lượt AI); nil = device.ReadEntry.
	EntryProbe device.EntryProbe
	// Targets – cửa sổ nằm dưới điểm bấm / đang nhận phím (69); nil = device.SystemTargets. CheckTarget – lượt không do AI chạy
	// cũng kiểm mọi cú bấm; nil = theo Cài đặt → Khi chạy.
	Targets     *device.TargetProbe
	CheckTarget func() bool
	// Policy – luật của người dùng cho lượt AI (70), đọc lại trước mỗi thao tác; nil = Cài đặt → AI. View – mắt của lượt AI; nil = thiết
	// bị thật che theo Policy.
	Policy func() policy.Rules
	View   *aiview.View
	// Touch – lượt AI: người dùng đụng chuột (chuột tới chỗ engine không đưa tới) → onTouch (chạy tới khi ctx huỷ).
	Touch func(ctx context.Context, in *device.TrackingInput, paused func() bool, onTouch func())
	// Physical – cảm biến chuột / phím vật lý (67); nil = device.WatchPhysical.
	Physical func(ctx context.Context, on func(device.PhysEvent)) error
	// YieldUser – lượt không do AI chạy cũng nhường khi người dùng chạm máy (Cài đặt → Màn hình & khi chạy); YieldKeys – chạm phím
	// có tính không (Cài đặt → AI). nil = theo Cài đặt.
	YieldUser, YieldKeys func() bool
	// OwnAt – cửa sổ trên cùng tại (x, y) là của app: bấm nút trên thanh mini không phải chen tay. nil = thật.
	OwnAt func(x, y int) (bool, error)
	// Stage – lần chạy không do người dùng bấm trong app (AI / hẹn giờ / CLI / API – 57 B1, B2): thu cửa sổ chính về thanh
	// mini rồi đưa cửa sổ đích lên trước – focus (chạy tiếp từ node lỗi: cửa sổ đang ở trước lúc lỗi), nil = cửa sổ đang ở
	// trước lúc thu. Lỗi (cửa sổ đích đã đóng) = lần chạy lỗi, chưa thao tác gì. nil = không làm gì (test).
	Stage func(focus *model.WindowInfo) error
	// TouchResume – lượt AI bị tạm dừng vì đụng chuột: chuột đứng yên bao lâu thì tự chạy tiếp (57 B4); 0 = chờ bấm
	// Tiếp tục. nil = Cài đặt → MCP.
	TouchResume func() time.Duration
	// Still – chờ chuột đứng yên liền d (device.WaitStill); nil = chuột thật.
	Still func(ctx context.Context, d time.Duration, last func() time.Time, cancel func() bool, at func(time.Time)) bool
	// SelfGuard – lượt AI: bọc Input để không bấm / gõ vào cửa sổ của chính app (hộp hỏi quyền, Cài đặt).
	SelfGuard func(in device.Input) device.Input
	SaveRun   func(rec model.RunRecord, path string, shots map[string]image.Image) error
	// Timeline – nơi ghi dòng thời gian của lượt AI (76 C6); nil = không ghi.
	Timeline Timeline
	// ShotsDir – thư mục ảnh trong Cài đặt (node Chụp màn hình để trống saveDir), đọc lúc bắt đầu mỗi phiên.
	ShotsDir func() string
	// KeepAwake – giữ máy thức trong lúc chạy (Script.KeepAwake); nil = thật (macOS caffeinate, Windows SetThreadExecutionState).
	KeepAwake func(ctx context.Context) (stop func(), err error)
	// Secrets – kho bí mật (bước 43 S10); nil = Keychain / Credential Manager thật.
	Secrets *secrets.Store
	// MCP – gọi tool MCP server ngoài qua cổng quyền của app (node Gọi tool MCP, bước 55); nil = node báo chỉ chạy trong app.
	MCP engine.MCPCaller
	// AIDefault – nhà cung cấp AI mặc định của node Hỏi AI (Cài đặt → Hỏi AI), đọc lúc bắt đầu mỗi phiên; nil = settings.
	AIDefault func() store.AISettings
	// GuideOnly – mức AI là Hướng dẫn: lượt AI không được đụng chuột / phím, đọc lúc bắt đầu mỗi phiên; nil = Cài đặt.
	GuideOnly func() bool
	// Annotate – vẽ hình lên màn hình (node Chỉ chỗ, thẻ duyệt – 73); nil = lớp vẽ thật.
	Annotate func([]annotate.Shape) error
	// Ask – node Hỏi người dùng (56 D1): hỏi người ngồi máy (thanh mini). Chỉ lượt người dùng bấm Chạy / AI – hẹn giờ,
	// CLI, API không có người nên node đi cổng timeout. nil = không hỏi được (test).
	Ask engine.Asker
}

// UseWisp – node web chạy trên Wisp không (choice = store.WebSettings.Browser); launch = Wisp chưa mở thì tự mở.
// Tự động: chỉ dùng Wisp khi đang mở + bật cổng (running), không thì Chrome của app.
func UseWisp(choice string, running func() bool) (use, launch bool) {
	switch choice {
	case store.WebBrowserWisp:
		return true, true
	case store.WebBrowserChrome:
		return false, false
	}
	return running(), false
}

func (d Deps) withDefaults() Deps {
	if d.Input == nil {
		d.Input = func() device.Input { return device.RobotgoInput{} }
	}
	if d.Screen == nil {
		d.Screen = device.MainScreen
	}
	if d.Displays == nil {
		d.Displays = device.Displays
	}
	if d.GuideOnly == nil {
		d.GuideOnly = func() bool { return store.CurrentSettings().MCP.RunMode() == store.AIRunGuide }
	}
	if d.Annotate == nil {
		d.Annotate = annotate.Show
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.AllowDanger == nil {
		d.AllowDanger = AllowDanger
	}
	if d.Browser == nil {
		d.Browser = func(move func(x, y int) error) (web.Browser, func(), error) {
			if use, launch := UseWisp(store.CurrentSettings().Web.Browser, wisp.Running); use {
				br := wisp.New(launch)
				return br, br.Close, nil
			}
			profile, err := store.BrowserProfile()
			if err != nil {
				return nil, nil, err
			}
			br := web.NewChrome(profile, move) // nối lười – kịch bản không có node web thì không đụng trình duyệt
			return br, br.Close, nil
		}
	}
	if d.AIDefault == nil {
		d.AIDefault = func() store.AISettings { return store.CurrentSettings().AI }
	}
	if d.Corners == nil {
		d.Corners = func(ctx context.Context, in *device.TrackingInput, onHit func()) {
			device.WatchCorners(ctx, device.Location, device.HardCorners(device.Displays()), in, onHit)
		}
	}
	if d.Touch == nil {
		d.Touch = func(ctx context.Context, in *device.TrackingInput, paused func() bool, onTouch func()) {
			device.WatchTouch(ctx, device.Location, in, paused, onTouch)
		}
	}
	if d.EntryProbe == nil {
		d.EntryProbe = device.ReadEntry
	}
	if d.Targets == nil {
		d.Targets = device.SystemTargets()
	}
	if d.CheckTarget == nil {
		d.CheckTarget = func() bool { return store.CurrentSettings().Overlay.CheckTarget }
	}
	if d.Policy == nil {
		d.Policy = func() policy.Rules { return store.CurrentSettings().AIPolicy }
	}
	if d.View == nil {
		v := aiview.New(d.Policy)
		d.View = &v
	}
	if d.Physical == nil {
		d.Physical = device.WatchPhysical
	}
	if d.YieldUser == nil {
		d.YieldUser = func() bool { return store.CurrentSettings().Overlay.YieldUser }
	}
	if d.YieldKeys == nil {
		d.YieldKeys = func() bool { return !store.CurrentSettings().MCP.IgnoreKeys }
	}
	if d.OwnAt == nil {
		d.OwnAt = device.OwnWindowAt
	}
	if d.TouchResume == nil {
		d.TouchResume = func() time.Duration { return store.CurrentSettings().MCP.TouchResume() }
	}
	if d.Still == nil {
		d.Still = func(ctx context.Context, dur time.Duration, last func() time.Time, cancel func() bool, at func(time.Time)) bool {
			return device.WaitStill(ctx, device.Location, dur, last, cancel, at)
		}
	}
	if d.SelfGuard == nil {
		d.SelfGuard = func(in device.Input) device.Input {
			return &device.SelfGuardInput{Input: in, Own: device.OwnWindowAt, OwnFront: device.OwnFront}
		}
	}
	if d.KeepAwake == nil {
		d.KeepAwake = power.KeepAwake
	}
	if d.Secrets == nil {
		d.Secrets = store.Secrets()
	}
	if d.ShotsDir == nil {
		d.ShotsDir = store.ShotsDir
	}
	if d.SaveRun == nil {
		d.SaveRun = func(rec model.RunRecord, path string, shots map[string]image.Image) error {
			base, err := store.ConfigDir()
			if err != nil {
				return err
			}
			return store.SaveRun(store.RunsDir(base, rec.Script, path), rec, shots)
		}
	}
	return d
}
