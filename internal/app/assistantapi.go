package app

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ghosthand/internal/agentcli"
	"ghosthand/internal/assistant"
	"ghosthand/internal/device"
	"ghosthand/internal/instant"
	"ghosthand/internal/mcpsrv"
	"ghosthand/internal/model"
	"ghosthand/internal/script"
	"ghosthand/internal/session"
	"ghosthand/internal/store"
)

// Trợ lý trong app (bước 74 đợt 0): câu gõ ở ô trợ lý (Ctrl / Cmd + J) khớp lệnh tức thì thì làm ngay, còn lại giao cho app AI dòng
// lệnh đã cài; app đó gọi ngược lại MCP của Ghosthand nên mọi chốt của lượt AI (nhường tay, ô mật khẩu, Giới hạn AI) vẫn giữ.

// AssistantInfo – cho khung trợ lý và Cài đặt → AI → Trợ lý.
type AssistantInfo struct {
	Agents   []agentcli.Agent        `json:"agents"` // app AI tìm thấy trên máy
	Use      string                  `json:"use"`    // id app sẽ dùng; "" = chưa có
	Settings store.AssistantSettings `json:"settings"`
	Level    string                  `json:"level"` // mức AI chung: off | edit | guide | ask | auto
	API      AssistantAPI            `json:"api"`
	Agree    string                  `json:"agree"` // mã cần có trong settings.agreed trước khi giao việc; "" = không gửi gì ra khỏi máy
	Notes    []string                `json:"notes"`
	Today    store.AIUsage           `json:"today"`
}

func (a *App) newAssistant() *assistant.Manager {
	exe, err := os.Executable()
	if err != nil {
		log.Print("trợ lý: không biết đường dẫn app: ", err)
	}
	return &assistant.Manager{
		MCP: exe,
		Steps: func() int {
			if a.mcp == nil {
				return 0
			}
			return a.mcp.DraftSize(mcpsrv.AssistantDraft)
		},
		Reset: func() {
			if a.mcp != nil {
				a.mcp.DropDraft(mcpsrv.AssistantDraft)
			}
		},
		Notes: noteLines,
		On: func(s assistant.State) {
			a.emit("assistant:event", s)
			a.voiceOnAssistant(s)
		},
	}
}

func pickAgent(s store.AssistantSettings) (agentcli.Agent, error) {
	return agentcli.Pick(agentcli.System(), s.Agent, s.Path)
}

func aiLevel(m store.MCPSettings) string {
	if !m.Enabled {
		return "off"
	}
	return m.RunMode()
}

// GetAssistantInfo – app AI tìm thấy, cài đặt trợ lý, mức AI.
func (a *App) GetAssistantInfo() AssistantInfo {
	s := store.CurrentSettings()
	info := AssistantInfo{Agents: agentcli.Find(agentcli.System()), Settings: s.Assistant, Level: aiLevel(s.MCP), API: assistantAPI(s),
		Notes: store.AssistantNotes(), Today: store.AIUsageOn(time.Now())}
	info.Use, info.Agree = assistantBrain(s)
	return info
}

// SetAssistantSettings lưu cài đặt trợ lý.
func (a *App) SetAssistantSettings(s store.AssistantSettings) (store.AssistantSettings, error) {
	return store.SetAssistant(s)
}

// AssistantState – cuộc trò chuyện hiện tại (event assistant:event gửi mỗi lần đổi).
func (a *App) AssistantState() assistant.State { return a.helper.State() }

// StopAssistant dừng trợ lý và thao tác nó đang làm.
func (a *App) StopAssistant() { a.StopScript() }

// AssistantSuggest – kịch bản đã lưu có tên gần với câu đang gõ.
func (a *App) AssistantSuggest(text string) []instant.Script {
	return instant.Suggest(text, savedScripts())
}

// RunSaved chạy kịch bản đã lưu ngay từ ô trợ lý (bấm gợi ý).
func (a *App) RunSaved(path string) error {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return a.runInstant(instant.Command{Path: path, Name: name}, name)
}

// AskAssistant làm việc text: lệnh tức thì, không thì giao app AI. fresh = quên cuộc trò chuyện trước.
func (a *App) AskAssistant(text string, fresh bool) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("gõ việc cần làm")
	}
	s := store.CurrentSettings()
	if c, ok := instant.Match(text, savedScripts(), s.Assistant.Aliases); ok {
		return a.runInstant(c, text)
	}
	if a.sess.Running() != "" {
		return session.ErrBusy
	}
	switch aiLevel(s.MCP) {
	case "off":
		return errors.New("AI đang Tắt – bật ở Cài đặt → AI rồi giao việc")
	case store.AIRunEdit:
		return errors.New("mức AI đang là Chỉ soạn nên trợ lý không thao tác được – đổi ở Cài đặt → AI")
	}
	use, agree := assistantBrain(s)
	if agree != "" && s.Assistant.Agreed != agree {
		return errors.New("cần đồng ý gửi nội dung màn hình tới AI trước")
	}
	if use == store.AgentAPI {
		return a.askDirect(s, text, fresh)
	}
	g, err := pickAgent(s.Assistant)
	if err != nil {
		return err
	}
	dir, err := assistantWorkDir()
	if err != nil {
		return err
	}
	a.keepOpen()
	run := func(ctx context.Context, j agentcli.Job, on func(agentcli.Event)) (agentcli.Reply, error) {
		j.WorkDir = dir
		return g.Run(ctx, j, on)
	}
	return a.helper.Ask(g.ID, run, text, fresh)
}

// assistantWorkDir – thư mục trống riêng: app AI không đọc nhầm hướng dẫn của dự án nào.
func assistantWorkDir() (string, error) {
	dir, err := store.ConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "assistant", "work")
	return dir, os.MkdirAll(dir, 0o700)
}

func (a *App) runInstant(c instant.Command, text string) error {
	if c.Stop {
		a.StopAssistant()
		return nil
	}
	if a.helper.State().Busy {
		return assistant.ErrBusy
	}
	sc := model.NewScript()
	sc.Name, sc.Steps = c.Name, c.Step
	if c.Path != "" {
		var err error
		if sc, err = store.ReadScriptFile(c.Path); err != nil {
			return err
		}
	} else if len(c.Step) > 0 {
		sc.Start, sc.Loops = c.Step[0].ID, 1
	}
	a.keepOpen()
	if _, err := a.sess.Start(sc, nil, session.Options{Path: c.Path, Source: session.SourceQuick, NoHistory: c.Path == ""}); err != nil {
		return err
	}
	a.helper.Note(text, assistant.LineRun, sc.Name)
	return nil
}

// savedScripts – kịch bản mở gần đây + trong thư mục của AI, trừ bản AI thử.
func savedScripts() []instant.Script {
	paths := slices.Clone(store.RecentScripts())
	if dir, err := store.AIScriptsDir(); err == nil {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		paths = append(paths, files...)
	}
	out, seen := []instant.Script{}, map[string]bool{}
	for _, p := range paths {
		if seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		if sc, err := store.ReadScriptFile(p); err == nil && !sc.IsTrial() {
			out = append(out, instant.Script{Name: sc.Name, Path: p})
		}
	}
	return out
}

// assistantAuto – lời gọi của trợ lý đang chạy và người dùng đã chọn Tự làm: giao việc rồi thì không hỏi lại từng bước. Mức Tắt / Chỉ
// soạn / Hướng dẫn vẫn giữ nguyên.
func (a *App) assistantAuto(token string) bool {
	s := store.CurrentSettings()
	return s.Assistant.Auto && aiLevel(s.MCP) == store.AIRunAsk && a.helper.Owns(token)
}

// assistantRunEnd – người dùng dừng một lượt chạy giữa lúc trợ lý làm việc là muốn dừng cả việc.
func (a *App) assistantRunEnd(st session.Status) {
	if slices.Contains([]string{session.StopByF8, session.StopByCorner, session.StopByButton, session.StopByEsc, session.StopByVoice, session.StopBySettings}, st.StoppedBy) {
		a.stopHelper()
	}
}

// SaveAssistantScript lưu các bước trợ lý vừa làm thành kịch bản name ("" = theo câu giao việc) rồi mở trong màn soạn.
func (a *App) SaveAssistantScript(name string) (string, error) {
	if a.mcp == nil {
		return "", errors.New("app chưa sẵn sàng")
	}
	if a.helper.State().Busy {
		return "", assistant.ErrBusy
	}
	sc, err := a.mcp.Draft(mcpsrv.AssistantDraft)
	if err != nil {
		return "", errors.New("trợ lý chưa làm bước nào lưu được")
	}
	goal := a.helper.Goal()
	if name = strings.TrimSpace(name); name == "" {
		name = assistant.Name(goal)
	}
	sc = assistant.Tidy(sc, goal)
	sc.Name, sc.Meta = name, &model.ScriptMeta{CreatedBy: model.CreatedByAI}
	if err := script.ValidateScript(sc, device.MainScreen()); err != nil {
		return "", err
	}
	dir, err := store.AIScriptsDir()
	if err != nil {
		return "", err
	}
	path := store.FreePath(dir, script.SafeFileName(name))
	b := mcpBackend{a}
	if _, err := b.WriteScript(path, sc, -1); err != nil {
		return "", err
	}
	return path, b.OpenInApp(path)
}
