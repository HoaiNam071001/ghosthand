package session

import (
	"context"
	"errors"
	"slices"

	"ghosthand/internal/device"
	"ghosthand/internal/engine"
	"ghosthand/internal/model"
	"ghosthand/internal/policy"
)

// Event của một phiên (Emitter). Tên engine:* giữ như trước bước 22 – frontend nghe sẵn.
//   run:started {runId, source, script, path, preset} · engine:state bool · engine:countdown n · engine:progress Progress
//   engine:node StepResult · engine:failed FailedStep · engine:done RunSummary · run:ended Status

// Started – event "run:started".
type Started struct {
	RunID  string `json:"runId"`
	Source string `json:"source"`
	Script string `json:"script"`
	Path   string `json:"path,omitempty"`
	Preset string `json:"preset,omitempty"`
}

// FailedStep – bước làm lần chạy dừng vì lỗi (event engine:failed).
type FailedStep struct {
	StepID string             `json:"stepId"`
	Miss   *engine.FindResult `json:"miss,omitempty"` // chờ ảnh hết giờ: chỗ giống nhất
}

// exec chạy phiên r: đếm ngược, chạy engine, ghi lịch sử, emit event; luôn đóng r.done.
func (m *Manager) exec(ctx context.Context, r *run, canDanger bool) {
	st := m.status(r) // Stop có thể ghi StoppedBy ngay khi vừa Start
	raw := m.deps.Input()
	base, guideOnly := raw, false
	if st.Source == SourceAI {
		base = m.deps.SelfGuard(base)
		if guideOnly = m.deps.GuideOnly(); guideOnly {
			base = device.DenyInput{Raw: raw}
		}
	}
	held := &device.HeldInput{Input: base, Raw: raw}
	defer held.ReleaseAll() // kể cả khi engine panic – không để nút / phím kẹt lại
	in := &device.TrackingInput{Input: held}
	hand := &handover{m: m, in: in, held: held, ai: st.Source == SourceAI}
	hand.yields = st.Source == SourceAI || m.deps.YieldUser()
	guides := slices.ContainsFunc(r.sc.Steps, func(s model.Step) bool { return s.Type == model.StepGuide })
	hand.guided = guideOnly || guides && !slices.ContainsFunc(r.sc.Steps, func(s model.Step) bool { return s.Enabled && policy.OnPointer(s.Type) })
	watch := hand.yields || guides // node Chỉ chỗ cần biết người dùng bấm đâu
	rec := model.RunRecord{RunSummary: model.RunSummary{ID: st.RunID, Script: r.sc.Name, Source: st.Source}, Inputs: r.values, Results: []model.StepResult{}}
	types := map[string]string{}
	for _, s := range r.sc.Steps {
		types[s.ID] = s.Type
	}
	var err error
	defer func() { m.finish(r, err) }()

	br, closeBr, err := m.deps.Browser(in.Move)
	if err != nil {
		return
	}
	defer closeBr()
	var yield func(string)
	if hand.yields {
		yield = hand.touch
	}
	opt := engine.Options{}
	if st.Source == SourceAI {
		opt.Entry, opt.SecretEntry, opt.Policy, opt.ApproveKey, opt.View = m.deps.EntryProbe, r.opt.SecretEntry, m.deps.Policy, r.opt.ApproveKey, m.deps.View
	}
	ai := st.Source == SourceAI
	opt.Yield, opt.Ask = yield, m.askerFor(st.Source)
	opt.Targets, opt.CheckTarget = m.deps.Targets, ai || m.deps.CheckTarget()
	opt.Annotate, opt.GuideOnly = m.deps.Annotate, guideOnly
	opt.PasteLines, opt.WatchClicks, opt.AvoidCorners = ai, ai, ai
	opt.Screen, opt.Displays, opt.Browser = m.deps.Screen(), m.deps.Displays(), br
	opt.Debug, opt.StepMode, opt.FocusClick = st.Source == SourceUser, r.opt.Step, true
	opt.KeepShots, opt.ShotEach, opt.ShotsDir = true, r.opt.ShotEach, m.deps.ShotsDir()
	opt.AllowDanger, opt.StopAt, opt.Seed, opt.Pins = canDanger, r.opt.StopAt, r.seed, r.opt.Pins
	opt.Secrets, opt.MCP, opt.AIDefault = r.secrets, m.deps.MCP, m.deps.AIDefault().Config()
	if r.opt.Burst > 0 {
		opt.Burst = &engine.Burst{Max: r.opt.Burst, Displays: m.deps.Displays}
	}
	opt.OnProgress = func(p engine.Progress) {
		m.mu.Lock()
		r.status.Progress = &p
		m.mu.Unlock()
		m.emit("engine:progress", p)
		m.noteActivity(r)
	}
	tl := m.newTimeline(r)
	m.mu.Lock()
	r.tl = tl
	m.mu.Unlock()
	opt.PressClips = tl != nil
	var eng *engine.Engine
	opt.OnNode = func(res model.StepResult) {
		tl.node(res, eng.PressClip())
		rec.Add(res, types[res.NodeID])
		m.noteNode(r, res)
		m.emit("engine:node", res)
	}
	eng = engine.New(in, r.sc, opt)
	hand.ctx, hand.eng = ctx, eng
	m.mu.Lock()
	r.eng = eng
	m.mu.Unlock()
	context.AfterFunc(ctx, func() { held.ReleaseAll() }) // dừng (F8, góc, AI): nhả ngay, không đợi engine về tới chỗ nhả

	tl.add(model.RunEvent{Kind: model.EvStart, Script: st.Script}, nil, nil)
	m.emit("run:started", Started{RunID: st.RunID, Source: st.Source, Script: st.Script, Path: st.Path, Preset: st.Preset})
	m.emit("engine:state", true)
	m.noteActivity(r)
	defer m.emit("engine:state", false)

	if st.Source != SourceUser && m.deps.Stage != nil {
		if err = m.deps.Stage(r.focus); err != nil {
			return
		}
	}
	for n := r.opt.Countdown; n > 0; n-- {
		m.emit("engine:countdown", n)
		if engine.Sleep(ctx, 1000) != nil {
			err = context.Canceled // dừng khi đang đếm ngược – không ghi lịch sử
			return
		}
	}
	m.emit("engine:countdown", 0)
	m.setState(r, StateRunning)
	m.noteActivity(r)

	go m.deps.Corners(ctx, in, func() { m.StopWith(StopByCorner) })
	if watch { // người dùng chạm máy giữa lượt → nhường: tạm dừng, wait_run báo AI
		hand.watch()
	}

	if r.sc.KeepAwake { // giữ máy thức tới khi chạy xong; lỗi chỉ cảnh báo – kịch bản vẫn chạy
		if stop, kerr := m.deps.KeepAwake(ctx); kerr != nil {
			m.emit("log:error", "giữ máy thức: "+kerr.Error())
		} else {
			defer stop()
		}
	}

	rec.StartedAt = m.deps.Now()
	err = eng.Run(ctx)
	rec.DurationMs = m.deps.Now().Sub(rec.StartedAt).Milliseconds()
	rec.Status, rec.Error = outcome(err)
	if id, _ := eng.Failed(); err != nil && id != "" {
		rec.FailNode = id
	}
	carry := eng.Carry()
	m.mu.Lock()
	r.carry, r.shots, r.status.Reached, r.status.TimedOut, r.status.Cut = &carry, eng.Shots(), eng.Reached(), eng.TimedOut(), eng.Cut()
	m.mu.Unlock()
	if r.opt.NoHistory {
		// kịch bản tạm của AI: vết chạy vẫn giữ trong bộ nhớ (Trace), không ghi thư mục lịch sử
	} else if e := m.deps.SaveRun(rec, r.opt.Path, eng.Shots()); e != nil {
		m.emit("log:error", "lưu lịch sử chạy: "+e.Error()) // lịch sử chỉ là phụ – vẫn báo xong
	}
	m.emit("engine:done", rec.RunSummary)
	if id, miss := eng.Failed(); err != nil && id != "" {
		m.mu.Lock()
		r.status.FailedStep = id
		m.mu.Unlock()
		// frontend chọn bước lỗi; chờ ảnh hết giờ thì kèm chỗ giống nhất để xem lại
		m.emit("engine:failed", FailedStep{StepID: id, Miss: miss})
	}
}

func outcome(err error) (state, msg string) {
	switch {
	case errors.Is(err, context.Canceled):
		return StateStopped, ""
	case err != nil:
		return StateFail, err.Error()
	}
	return StateSuccess, ""
}

func (m *Manager) setState(r *run, state string) {
	m.mu.Lock()
	r.status.State = state
	m.mu.Unlock()
}

// finish – chốt trạng thái cuối, nhả phiên đang chạy, emit "run:ended", gọi OnEnd.
func (m *Manager) finish(r *run, err error) {
	r.cancel()
	state, msg := outcome(err)
	m.mu.Lock()
	r.status.State, r.status.Error = state, msg
	r.status.DurationMs = m.deps.Now().Sub(r.status.StartedAt).Milliseconds()
	if !errors.Is(err, context.Canceled) {
		r.err = err
	}
	if m.cur == r {
		m.cur = nil
	}
	st, tl := r.status, r.tl
	m.mu.Unlock()
	close(r.done)
	m.noteActivity(r)
	tl.add(model.RunEvent{Kind: model.EvEnd, Status: state, By: st.StoppedBy, Ms: st.DurationMs}, nil, nil)
	m.emit("run:ended", st)
	if m.OnEnd != nil {
		m.OnEnd(st, r.err)
	}
}

// askerFor – có người ngồi máy trả lời node Hỏi người dùng không: người dùng bấm Chạy, AI (người dùng thường ở cạnh).
func (m *Manager) askerFor(source string) engine.Asker {
	if source == SourceUser || source == SourceAI {
		return m.deps.Ask
	}
	return nil
}
