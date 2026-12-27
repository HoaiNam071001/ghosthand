package assistant

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"time"

	"ghosthand/internal/agentcli"
)

const (
	wallLimit = 15 * time.Minute // trần mỗi lượt: quá nữa thường là đang loay hoay
	linesMax  = 200
	textMax   = 4000
)

var (
	ErrBusy    = errors.New("trợ lý đang làm việc trước – bấm Dừng nếu muốn giao việc khác")
	errNoTools = errors.New("model trả lời được nhưng không gọi tool nên không làm trợ lý được – chọn model khác")
	errStopped = errors.New("đã dừng")
	errTimeout = errors.New("quá 15 phút mà chưa xong nên đã dừng – chia nhỏ việc rồi giao lại")
)

// Loại dòng trong khung trò chuyện.
const (
	LineUser  = "user"  // câu người dùng
	LineSay   = "say"   // câu trợ lý
	LineDo    = "do"    // tool vừa gọi (Text = tên tool), gộp lần liền nhau vào Count
	LineError = "error" // lỗi / bị dừng
	LineRun   = "run"   // lệnh tức thì: đã chạy, không qua AI (Text = tên)
)

type Line struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Count int    `json:"count,omitempty"`
}

// State – gửi nguyên cho giao diện mỗi lần đổi.
type State struct {
	Busy    bool    `json:"busy"`
	Doing   string  `json:"doing,omitempty"` // tool đang gọi; "" = đang nghĩ
	Lines   []Line  `json:"lines"`
	Steps   int     `json:"steps"`             // số bước chạy được, lưu thành kịch bản được
	CostUSD float64 `json:"costUsd,omitempty"` // cộng dồn từ lúc giao việc, app AI có báo mới có
	Tokens  int     `json:"tokens,omitempty"`  // chỉ có khi gọi thẳng nhà cung cấp
	CanTalk bool    `json:"canTalk"`           // còn phiên để nói tiếp
}

// Runner – agentcli.Agent.Run.
type Runner func(ctx context.Context, j agentcli.Job, on func(agentcli.Event)) (agentcli.Reply, error)

// Manager giữ một việc tại một thời điểm.
type Manager struct {
	MCP   string        // file chạy Ghosthand
	Steps func() int    // số bước trong nháp; < 0 = đang chạy dở, chưa đếm được
	Reset func()        // bỏ nháp cũ khi có việc mới
	Notes func() string // điều người dùng bảo nhớ, mỗi dòng một điều; "" = không có
	On    func(State)

	mu      sync.Mutex
	st      State
	goal    string // việc đầu tiên của cuộc trò chuyện
	agent   string // app AI giữ phiên session
	session string
	token   string // mã lượt đang chạy; "" = không có lượt nào
	cancel  context.CancelCauseFunc
	done    chan struct{}
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.copy()
}

func (m *Manager) copy() State {
	s := m.st
	s.Lines = append([]Line{}, s.Lines...)
	return s
}

// Goal – việc đầu tiên người dùng giao (gợi ý tên kịch bản, input).
func (m *Manager) Goal() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.goal
}

// Owns – token là của lượt đang chạy.
func (m *Manager) Owns(token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return token != "" && token == m.token
}

// change sửa trạng thái rồi báo giao diện.
func (m *Manager) change(f func(s *State)) {
	m.mu.Lock()
	f(&m.st)
	if n := len(m.st.Lines); n > linesMax {
		m.st.Lines = slices.Clone(m.st.Lines[n-linesMax:])
	}
	s := m.copy()
	m.mu.Unlock()
	if m.On != nil {
		m.On(s)
	}
}

func (s *State) add(kind, text string) {
	if r := []rune(text); len(r) > textMax {
		text = string(r[:textMax]) + "…"
	}
	if n := len(s.Lines); kind == LineDo && n > 0 && s.Lines[n-1].Kind == LineDo && s.Lines[n-1].Text == text {
		s.Lines[n-1].Count++
		return
	}
	l := Line{Kind: kind, Text: text}
	if kind == LineDo {
		l.Count = 1
	}
	s.Lines = append(s.Lines, l)
}

// Note ghi câu người dùng + kết quả của lệnh tức thì (không qua AI).
func (m *Manager) Note(text, kind, result string) {
	m.change(func(s *State) {
		s.add(LineUser, text)
		if result != "" {
			s.add(kind, result)
		}
	})
}

// Ask giao việc: fresh = quên cuộc trò chuyện trước. Trả về ngay, tiến độ qua On.
func (m *Manager) Ask(agentID string, run Runner, text string, fresh bool) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	m.mu.Lock()
	if m.token != "" {
		m.mu.Unlock()
		cancel(nil)
		return ErrBusy
	}
	if agentID != m.agent {
		fresh = true // phiên của app AI này không mở được ở app kia
	}
	if fresh {
		m.st, m.session, m.goal, m.agent = State{}, "", "", agentID
	}
	job := agentcli.Job{Prompt: text, Text: text, Resume: m.session, MCP: m.MCP, Token: rand.Text()}
	if m.session == "" { // việc mới, hoặc lần trước hỏng trước khi có phiên
		m.goal, job.Prompt = text, firstPrompt(text)
		if m.Notes != nil {
			if n := m.Notes(); n != "" {
				job.Prompt += "\n\nNgười dùng từng bảo nhớ:\n" + n
			}
		}
	}
	m.token, m.cancel, m.done = job.Token, cancel, make(chan struct{})
	done, first := m.done, job.Resume == ""
	m.mu.Unlock()
	if first && m.Reset != nil {
		m.Reset()
	}
	m.change(func(s *State) {
		if first {
			s.Steps = 0
		}
		s.Busy, s.Doing = true, ""
		s.add(LineUser, text)
	})
	go m.work(ctx, run, job, done)
	return nil
}

func (m *Manager) work(ctx context.Context, run Runner, job agentcli.Job, done chan struct{}) {
	defer close(done)
	ctx, stop := context.WithTimeoutCause(ctx, wallLimit, errTimeout)
	defer stop()
	last := ""
	r, err := run(ctx, job, func(e agentcli.Event) {
		if e.Text != "" {
			last = e.Text
		}
		steps := m.steps()
		m.change(func(s *State) {
			s.Tokens, s.CostUSD = s.Tokens+e.Tokens, s.CostUSD+e.CostUSD
			if e.Tokens > 0 { // chỉ báo chi phí
				return
			}
			s.Doing = e.Tool
			s.count(steps)
			if e.Tool != "" {
				s.add(LineDo, e.Tool)
			} else if e.Text != "" {
				s.add(LineSay, e.Text)
			}
		})
	})
	steps := m.steps()
	m.change(func(s *State) {
		if r.Session != "" {
			m.session = r.Session
		}
		m.token = ""
		s.Busy, s.Doing, s.CanTalk = false, "", m.session != ""
		s.count(steps)
		s.CostUSD += r.CostUSD
		switch {
		case err != nil:
			s.add(LineError, err.Error())
		case r.Text != "" && r.Text != last:
			s.add(LineSay, r.Text)
		}
	})
}

func (s *State) count(steps int) {
	if steps >= 0 {
		s.Steps = steps
	}
}

func (m *Manager) steps() int {
	if m.Steps == nil {
		return -1
	}
	return m.Steps()
}

// Stop dừng lượt đang chạy. Trả về ngay.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token != "" {
		m.cancel(errStopped)
	}
}

// Close dừng và chờ dọn xong tiến trình con (lúc thoát app), lâu nhất d.
func (m *Manager) Close(d time.Duration) {
	m.Stop()
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(d):
	}
}
