package app

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"ghosthand/internal/api"
	"ghosthand/internal/assistant"
	"ghosthand/internal/device"
	"ghosthand/internal/mcpclient"
	"ghosthand/internal/mcpsrv"
	"ghosthand/internal/model"
	"ghosthand/internal/screenrec"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
	"ghosthand/internal/web"
	"ghosthand/internal/winfloat"
	"ghosthand/internal/wisp"
)

// App struct
type App struct {
	ctx context.Context

	mu        sync.Mutex
	sess      *session.Manager          // phiên chạy (nút Chạy, API, CLI, hẹn giờ)
	hub       *api.Hub                  // event cho SSE của API local
	revs      *store.Revisions          // revision file kịch bản (storage.go)
	apiSrv    *api.Server               // API local (apiserver.go)
	apiCLI    *api.Listener             // kênh cho CLI – luôn bật
	apiExt    *api.Listener             // cổng cho chương trình khác – theo Cài đặt
	schedRuns map[string]model.Schedule // file kịch bản → hẹn giờ đang chạy nó (scheduleapi.go – thông báo khi xong)
	stopBg    context.CancelFunc        // dừng bộ hẹn giờ
	mode      string                    // chế độ cửa sổ hiện tại, xem window.go
	miniSlim  bool                      // thanh mini đang thu gọn 1 dòng (SetMiniBarSlim)
	miniAsk   bool                      // thanh mini đang nở để hỏi (askBar)
	mainRect  winRect                   // vị trí/kích thước main để khôi phục
	mainMax   bool                      // main đang phóng to (nút phóng to trên thanh tiêu đề) – phóng to lại khi quay về
	mainDisp  int                       // màn chứa cửa sổ main lúc rời main (chỉ số displays()), quay về main thì dời về đây
	winDisp   int                       // màn cửa sổ đang nằm (-1 = chưa biết)
	ovDisp    int                       // màn người dùng chọn cho overlay (-1 = màn chứa cửa sổ app)
	dirty     bool                      // kịch bản đang soạn có thay đổi chưa lưu (storage.go)
	editPath  string                    // file của kịch bản đang soạn ("" = chưa lưu)
	mcp       *mcpsrv.Server            // MCP cho AI (mcpapi.go)
	mcpg      mcpGate                   // hỏi quyền dùng server ngoài (mcpgate.go)
	mcpc      *mcpclient.Manager        // app làm MCP client tới server ngoài (mcpserversapi.go)
	quitting  bool                      // đã hỏi xong, đóng thật
	ai        aiGate                    // hỏi quyền AI chạy (mcprun.go)
	asks      askGate                   // node Hỏi người dùng đang chờ trả lời (askapi.go)
	entries   device.EntryMemory        // cửa sổ đang đứng ở ô mật khẩu – ảnh cho AI che ô đó (handoff.go)
	batches   batchState                // lượt chạy nhiều kịch bản (batchrun.go)
	// app do AI mở nền (`--background`, bước 31b): khởi động ẩn, AI chạy thì chỉ hiện thanh mini
	background bool
	quitTimer  *time.Timer // hẹn giờ tự đóng sau lượt AI (runstage.go, planAutoQuit)
	running    bool        // đang có lần chạy (theo session.Activity) – thanh mini nổi (58 D6); đọc / ghi dưới mu

	web        *web.Chrome        // Chrome của app cho giao diện (webapi.go) – tạo lười
	wispB      *wisp.Browser      // Wisp cho giao diện / MCP khi Cài đặt chọn Wisp (wispapi.go) – tạo lười
	pickCancel context.CancelFunc // huỷ lần Chọn phần tử đang chờ
	wispPickB  *wisp.Browser      // kết nối Wisp riêng cho Chọn element (wisppick.go) – không phụ thuộc Cài đặt trình duyệt

	selfTry selfChecking // lượt tự thử nhìn – tìm – bấm (selfcheckapi.go)

	helper *assistant.Manager // trợ lý trong app (assistantapi.go)
	talks  assistant.Talks
	voice  voiceBox // giọng nói (voice.go)

	aiLog *store.AILog        // dòng thời gian của AI (ailogapi.go)
	video *screenrec.Recorder // quay màn hình lượt AI (aivideoapi.go); nil = hệ này không quay được

	upd updateState // bản mới đã hỏi được + đang cập nhật (updateapi.go)

	cloudsync syncState // đồng bộ cloud (syncrun.go)
	syncg     syncGate  // hỏi xung đột khi đồng bộ (syncgate.go)
}

// NewApp tạo App; background = app do AI mở nền (cờ `--background`).
func NewApp(background bool) *App {
	a := &App{mode: ModeMain, winDisp: -1, ovDisp: -1, hub: api.NewHub(), mcpc: &mcpclient.Manager{}, revs: store.NewRevisions(), schedRuns: map[string]model.Schedule{},
		ai:   aiGate{pending: map[string]chan string{}, allowed: newAllowList()},
		asks: askGate{pending: map[string]askWaiting{}, always: map[string]bool{}}}
	deps := session.Deps{MCP: a.mcpCall, Stage: a.stageRun, Ask: a.askUser}
	if a.aiLog = newAILog(); a.aiLog != nil {
		deps.Timeline = a.aiLog.Add
	}
	a.sess = session.New(a.emit, deps)
	a.sess.OnEnd = a.onRunEnd
	a.sess.OnActivity = a.onActivity
	a.background = background
	a.helper = a.newAssistant()
	return a
}

// Hooks – vòng đời cho wails.Run. Hàm thường, không phải method: method xuất của App bị Wails bind sang frontend.
func Hooks(a *App) (startup, shutdown func(context.Context), beforeClose func(context.Context) bool) {
	return a.startup, a.shutdown, a.beforeClose
}

// Background – app đang chạy nền (khởi động ẩn). Hàm thường vì lý do như Hooks.
func Background(a *App) bool { return a.background }

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.startLog()
	a.startVoice()
	a.startHotkeys()
	a.startAPI()
	bg, stop := context.WithCancel(ctx)
	a.stopBg = stop
	a.startScheduler(bg)
	a.startAutoSync(bg)
	a.startVideo(bg)
	a.checkUpdateAtStart(bg)
	go a.cleanTrials()
	winfloat.OnReopen(a.userOpen) // macOS: bấm icon Dock khi app đang ẩn
	winfloat.FollowActiveSpace()  // macOS: màn chính hiện ở Space đang đứng
}

// shutdown is called when the app is closing.
func (a *App) shutdown(ctx context.Context) {
	// Dọn nào treo (hook phím, server API, MCP con, WebView2) cũng không để tiến trình ghosthand.exe nằm lại trong Task Manager.
	time.AfterFunc(3*time.Second, func() { os.Exit(0) })
	log.Print("thoát")
	a.StopScript()
	saved := make(chan struct{})
	go func() { a.stopVideo(1500 * time.Millisecond); close(saved) }() // cùng lúc với việc dưới: cả hai phải kịp trước hẹn giờ thoát
	a.helper.Close(1500 * time.Millisecond)                            // app AI là nhóm tiến trình riêng, không tự chết theo app
	<-saved
	if a.aiLog != nil {
		a.aiLog.Flush()
	}
	a.CancelPick()
	a.stopHotkeys()
	a.stopVoice()
	a.stopAPI()
	a.mcpc.CloseAll()
	if a.stopBg != nil {
		a.stopBg()
	}
}

// NewStep trả bước mới với giá trị mặc định theo loại – dùng cho nút "+ Thêm bước".
func (a *App) NewStep(stepType string) (model.Step, error) { return model.NewStep(stepType) }

// NewScript trả kịch bản rỗng mặc định.
func (a *App) NewScript() model.Script { return model.NewScript() }

// StepTypes trả mô tả các loại bước app đang hỗ trợ.
func (a *App) StepTypes() []model.StepTypeDoc { return model.StepTypeDocs() }

// Platform – hệ điều hành đang chạy (GOOS: darwin | windows) để UI báo loại node không chạy được ở đây.
func (a *App) Platform() string { return runtime.GOOS }

// StepOnlyOS – loại node chỉ chạy trên một số hệ điều hành (loại vắng = chạy cả macOS + Windows).
func (a *App) StepOnlyOS() map[string][]string { return model.OnlyOS() }

// FlowGuide trả hướng dẫn cấu trúc flow, trường chung và kịch bản mẫu (cho AI / MCP, bước 31).
func (a *App) FlowGuide() model.FlowGuideDoc { return model.Guide() }

// GetSettings trả cấu hình đã lưu (mặc định nếu chưa có / không đọc được thư mục cấu hình).
func (a *App) GetSettings() store.Settings { return store.CurrentSettings() }

// SetOverlaySettings lưu cài đặt overlay (cạnh đặt thanh công cụ – bước 49).
func (a *App) SetOverlaySettings(o store.OverlaySettings) error { return store.SetOverlay(o) }

// SetTheme lưu theme: light | dark | system.
func (a *App) SetTheme(theme string) error { return store.SetTheme(theme) }

// SetLanguage lưu ngôn ngữ giao diện: vi | en | system (bước 64).
func (a *App) SetLanguage(lang string) error { return store.SetLanguage(lang) }

// GetInputMemory trả giá trị lần trước / preset của kịch bản id (đường dẫn file, hoặc tên khi chưa lưu).
func (a *App) GetInputMemory(id string) store.InputMemory { return store.InputMemoryFor(id) }

// SaveInputMemory ghi giá trị lần trước / preset của kịch bản id.
func (a *App) SaveInputMemory(id string, m store.InputMemory) error {
	return store.SaveInputMemory(id, m)
}
