package model

import "time"

// RunEvent – một mốc trong dòng thời gian của AI (76 C6, store/ailog.go). Không chứa chữ đã gõ, phím đã bấm.
type RunEvent struct {
	Seq    int       `json:"seq"` // số thứ tự trong ngày, liền nhau; nhảy số = mất mốc
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`             // Ev*
	RunID  string    `json:"runId,omitempty"`  //
	Script string    `json:"script,omitempty"` // EvStart
	// EvNode
	Ref    string  `json:"ref,omitempty"`
	Type   string  `json:"type,omitempty"` // loại node
	Name   string  `json:"name,omitempty"` // tên người dùng đặt cho node
	What   string  `json:"what,omitempty"` // thứ node tìm / mở; EvAsk: việc AI xin làm; EvHandoff: app
	Status string  `json:"status,omitempty"`
	Code   string  `json:"code,omitempty"` // mã lỗi
	Msg    string  `json:"msg,omitempty"`  // lời lỗi
	Ms     int64   `json:"ms,omitempty"`
	Chars  int     `json:"chars,omitempty"` // số ký tự đã gõ
	Effect *Effect `json:"effect,omitempty"`
	Clip   *Clip   `json:"clip,omitempty"`
	By     string  `json:"by,omitempty"`   // EvPause: ai / vì sao (mouse, key, esc… "" = nút Tạm dừng); EvEnd: ai dừng
	Lost   int     `json:"lost,omitempty"` // EvGap: số mốc không ghi được
}

// Loại mốc.
const (
	EvStart   = "start"
	EvNode    = "node"
	EvAsk     = "ask"     // AI xin phép, đang chờ người dùng
	EvHandoff = "handoff" // chờ người dùng tự nhập mật khẩu
	EvGuide   = "guide"   // khoanh chỗ, chờ người dùng làm
	EvPause   = "pause"
	EvResume  = "resume" // hết chờ / hết tạm dừng, AI làm tiếp
	EvEnd     = "end"
	EvGap     = "gap"
)

// Clip – ảnh nhỏ quanh chỗ bấm: tên file, chỗ bấm theo % khung ảnh.
type Clip struct {
	Before string  `json:"before"`
	After  string  `json:"after,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}
