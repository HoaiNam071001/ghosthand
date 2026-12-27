package mcpsrv

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/session"
	"ghosthand/internal/vision"
)

// Vết chạy gọn cho AI: mỗi node đã chạy một dòng, node lỗi có đủ chi tiết; chữ trước, ảnh sau (client không xem
// được ảnh vẫn dùng được).

const (
	maxTraceNodes = 40   // vòng lặp dài: chỉ trả chừng này node cuối
	maxShots      = 2    // ảnh lúc lỗi gửi kèm (mới nhất)
	maxEachSent   = 3    // ảnh sau node (shots: each) gửi kèm mặc định (mới nhất) – ảnh khác AI xin theo tên
	maxWant       = 4    // ảnh AI xin theo tên mỗi lần
	imgMaxW       = 1280 // ảnh gửi AI rộng hơn thì thu nhỏ
)

type nodeView struct {
	ID       string           `json:"id"`
	Ref      string           `json:"ref"`
	Type     string           `json:"type,omitempty"`
	Status   string           `json:"status"`
	Port     string           `json:"port,omitempty"`
	Loop     int              `json:"loop,omitempty"`
	Attempts int              `json:"attempts,omitempty"`
	Ms       int64            `json:"ms"`
	Output   map[string]any   `json:"output,omitempty"`
	Input    map[string]any   `json:"input,omitempty"` // chỉ node lỗi: ô có biến sau khi thay – AI thấy giá trị thật node đã dùng
	Error    *model.StepError `json:"error,omitempty"`
	Logs     []model.LogLine  `json:"logs,omitempty"`    // chỉ node lỗi
	Shot     string           `json:"shot,omitempty"`    // ảnh lúc lỗi / sau node (shots: each) – gửi kèm dưới hoặc xin bằng wait_run shots
	Changes  map[string]any   `json:"changes,omitempty"` // giao diện đổi gì sau node (shots: each) – biết click có tác dụng không mà không cần ảnh
	Effect   *model.Effect    `json:"effect,omitempty"`  // node chuột / phím: có thấy tác dụng không (engine/effect.go)
	// rộng ảnh gửi kèm (px): toạ độ thật = error.detail.context.shotArea.x + px ảnh × shotArea.w / ShotW (y tương tự)
	ShotW int `json:"shotWidth,omitempty"`
}

func traceView(tr session.Trace, sc model.Script, shotW map[string]int) map[string]any {
	types := map[string]string{}
	for _, s := range sc.Steps {
		types[s.ID] = s.Type
	}
	res := tr.Results
	omitted := max(len(res)-maxTraceNodes, 0)
	nodes := make([]nodeView, 0, len(res)-omitted)
	for _, r := range res[omitted:] {
		n := nodeView{ID: r.NodeID, Ref: r.Ref, Type: types[r.NodeID], Status: r.Status, Port: r.Port, Loop: r.Loop,
			Attempts: r.Attempts, Ms: r.DurationMs, Output: trimMap(r.Output), Error: r.Error, Changes: r.Changes, Effect: r.Effect, ShotW: shotW[r.Shot]}
		if tr.Shots[r.Shot] != nil { // shots: each chỉ giữ ảnh mới nhất – ảnh đã bỏ thì không báo tên
			n.Shot = r.Shot
		}
		if r.Status == model.StatusFail {
			n.Logs, n.Input = r.Logs, r.Input
		}
		nodes = append(nodes, n)
	}
	v := map[string]any{"runId": tr.RunID, "script": tr.Script, "path": tr.Path, "state": tr.State, "done": tr.Done(),
		"durationMs": tr.DurationMs, "nodes": nodes}
	if omitted > 0 {
		v["omittedNodes"] = omitted
	}
	if tr.Reached {
		v["reached"] = true
	}
	if tr.TimedOut {
		v["timedOut"] = true
	}
	if tr.Cut != nil {
		v["cut"] = tr.Cut
	}
	if tr.Error != "" {
		v["error"] = tr.Error
	}
	if tr.FailedStep != "" {
		v["failedStep"] = tr.FailedStep
	}
	if p := tr.Progress; !tr.Done() && p != nil {
		cur := map[string]any{"id": p.NodeID, "ref": p.Ref, "wait": p.Wait, "doing": session.ActivityOf(tr.Status, time.Now()).Doing}
		if p.Paused {
			cur["paused"] = pausedInfo(*p, time.Now())
		}
		v["current"] = cur
		if p.Ask != nil { // node Hỏi người dùng (56 D1): chỉ người ngồi máy trả lời được
			v["status"], v["needsInput"] = "needs_input", p.Ask
		}
	}
	v["next"] = nextHint(tr)
	if h := effectHint(res); h != "" {
		v["hint"] = h
	}
	return v
}

// pausedInfo – current.paused: by (touch | button | debug), touchBy = loại chạm (device.Touch*), resumeInS = giây nữa tự chạy tiếp (chạm máy, 57 B4;
// không có = chờ người dùng bấm Tiếp tục).
func pausedInfo(p engine.Progress, now time.Time) map[string]any {
	by := "button"
	switch {
	case p.PausedBy != "":
		by = p.PausedBy
	case p.Break != "":
		by = "debug"
	}
	out := map[string]any{"by": by}
	if p.TouchBy != "" {
		out["touchBy"] = p.TouchBy
	}
	if p.PausedBy == engine.PausedTouch && p.ResumeAt > 0 {
		out["resumeInS"] = max(0, int(math.Ceil(float64(p.ResumeAt-now.UnixMilli())/1000)))
	}
	return out
}

// stoppedByText – ai dừng lần chạy (session.StopBy*); "" = không rõ.
var stoppedByText = map[string]string{
	session.StopByF8:       "người dùng bấm F8 – đừng chạy lại, hỏi người dùng",
	session.StopByCorner:   "người dùng rê chuột vào góc màn hình (dừng khẩn cấp) – đừng chạy lại, hỏi người dùng",
	session.StopByEsc:      "người dùng bấm Esc hai lần – đừng chạy lại, hỏi người dùng",
	session.StopByVoice:    "người dùng nói dừng – đừng chạy lại, hỏi người dùng",
	session.StopByButton:   "người dùng bấm Dừng – đừng chạy lại, hỏi người dùng",
	session.StopByAI:       "do stop_run",
	session.StopByAPI:      "chương trình khác gọi API dừng",
	session.StopBySettings: "người dùng tắt quyền chạy của AI trong Cài đặt – đừng chạy lại",
	"":                     "không rõ ai dừng",
}

// nextHint – việc AI nên làm tiếp.
func nextHint(tr session.Trace) string {
	switch {
	case !tr.Done() && tr.Progress != nil && tr.Progress.Paused && tr.Progress.PausedBy == engine.PausedTouch && tr.Progress.ResumeAt > 0:
		return "người dùng vừa chạm chuột / phím nên app đã tạm dừng – máy yên thì tự chạy tiếp sau resumeInS giây; đừng chạy lại, gọi wait_run"
	case !tr.Done() && tr.Progress != nil && tr.Progress.Paused && tr.Progress.PausedBy == engine.PausedTouch:
		return "người dùng vừa chạm chuột / phím nên app đã tạm dừng (nhường người dùng) – đừng chạy lại; chờ người dùng bấm Tiếp tục trên thanh mini (wait_run) hoặc hỏi người dùng / stop_run"
	case !tr.Done() && tr.Progress != nil && tr.Progress.Ask != nil && tr.Progress.Ask.Kind == engine.AskHandoff:
		return "tới ô mật khẩu – app đang nhờ người dùng tự nhập; đừng chụp màn hình, gọi wait_run"
	case !tr.Done() && tr.Progress != nil && tr.Progress.Ask != nil && tr.Progress.Ask.Kind == engine.AskGuide:
		return "đang khoanh chỗ trên màn hình chờ người dùng tự làm – gọi wait_run"
	case !tr.Done() && tr.Progress != nil && tr.Progress.Ask != nil:
		return "kịch bản đang hỏi người dùng (needsInput) trên thanh mini – báo người dùng trả lời trên máy (AI không trả lời thay), rồi wait_run"
	case !tr.Done():
		return "chưa xong – gọi wait_run"
	case tr.State == session.StateFail && tr.FailedStep != "":
		return "node " + tr.FailedStep + " lỗi: đọc error.detail / ảnh, sửa bằng update_script rồi resume_run (chạy tiếp từ node đó, giữ biến node trước)"
	case tr.State == session.StateStopped:
		return "đã dừng – " + stoppedByText[tr.StoppedBy]
	case tr.Cut != nil:
		return "cụm dừng giữa chừng (cut) – xem lại màn hình rồi mới làm tiếp phần chưa chạy"
	case tr.TimedOut:
		return "dừng vì hết thời gian tối đa (maxMinutes của kịch bản hoặc trần mỗi lượt AI trong Cài đặt) – chưa chắc đã chạy hết; resume_run from node kế nếu cần"
	case tr.Reached:
		return "đã chạy tới stopAt – resume_run với from = node kế để chạy tiếp"
	}
	return "xong"
}

// shotImages – ảnh gửi kèm + rộng từng ảnh đã gửi theo tên. want (AI xin theo tên) → đúng các ảnh đó (≤ maxWant);
// không thì ảnh lúc node lỗi (≤ maxShots) + ảnh sau node mới nhất (≤ maxEachSent, shots: each). Gửi theo thứ tự chạy, mỗi
// ảnh có dòng chú thích trước (thứ tự node, ref, thành công / lỗi, tên ảnh) – AI không phải đoán ảnh nào của node nào.
func shotImages(tr session.Trace, want []string) ([]mcp.Content, map[string]int) {
	pick := map[string]bool{}
	if len(want) > 0 {
		for _, name := range want[:min(len(want), maxWant)] {
			pick[name] = true
		}
	} else {
		fails, each := 0, 0
		for i := len(tr.Results) - 1; i >= 0; i-- {
			r := tr.Results[i]
			switch {
			case r.Shot == "":
			case r.Status == model.StatusFail && fails < maxShots:
				fails++
				pick[r.Shot] = true
			case r.Status != model.StatusFail && each < maxEachSent:
				each++
				pick[r.Shot] = true
			}
		}
	}
	var out []mcp.Content
	widths := map[string]int{}
	for i, r := range tr.Results {
		img := tr.Shots[r.Shot]
		if r.Shot == "" || !pick[r.Shot] || img == nil || widths[r.Shot] != 0 {
			continue
		}
		c, w := pngContent(img)
		if c == nil {
			continue
		}
		what := "sau node (thành công)"
		if r.Status == model.StatusFail {
			what = "lúc node lỗi"
		}
		caption := fmt.Sprintf("Ảnh %s – node #%d %s %s", r.Shot, i+1, r.Ref, what)
		out, widths[r.Shot] = append(out, &mcp.TextContent{Text: caption}, c), w
	}
	return out, widths
}

// pngContent – ảnh PNG thu nhỏ còn rộng ≤ imgMaxW + rộng sau thu nhỏ; lỗi mã hoá thì nil.
func pngContent(img image.Image) (*mcp.ImageContent, int) {
	img = vision.Shrink(img, imgMaxW)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0
	}
	return &mcp.ImageContent{Data: buf.Bytes(), MIMEType: "image/png"}, img.Bounds().Dx()
}
