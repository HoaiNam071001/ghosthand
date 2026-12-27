package app

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"ghosthand/internal/ai"
	"ghosthand/internal/assistant"
	"ghosthand/internal/secrets"
	"ghosthand/internal/store"
)

// Trợ lý tự gọi nhà cung cấp AI (bước 74 đợt A–C): dùng kết nối ở Cài đặt → Hỏi AI, model riêng nếu người dùng ghi.

// AssistantAPI – kết nối sẽ dùng khi không mượn app AI nào.
type AssistantAPI struct {
	Name  string `json:"name"` // Anthropic | OpenAI | Google | địa chỉ máy chủ
	Model string `json:"model"`
	Local bool   `json:"local"` // chạy trên máy này: màn hình không đi đâu
	Error string `json:"error,omitempty"`
}

var tryTimeout = time.Minute

// assistantConfig – kết nối của Hỏi AI với model của trợ lý; key còn là {{secret.*}}.
func assistantConfig(s store.Settings) ai.Config {
	c := s.AI.Config()
	if s.Assistant.Model != "" {
		c.Model = s.Assistant.Model
	}
	return c
}

func vendor(c ai.Config) (name string, local bool) {
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil || u.Host == "" {
		switch c.Kind {
		case ai.KindAnthropic:
			return "Anthropic", false
		case ai.KindGemini:
			return "Google", false
		}
		return "OpenAI", false
	}
	h := u.Hostname()
	return u.Host, h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// assistantAPI không đọc kho bí mật (macOS sẽ hỏi Keychain chỉ vì mở khung trợ lý).
func assistantAPI(s store.Settings) AssistantAPI {
	c := assistantConfig(s)
	name, local := vendor(c)
	out := AssistantAPI{Name: name, Model: c.Model, Local: local}
	if refs := secrets.Refs(c.Key); len(refs) == 1 && !store.Secrets().Has(refs[0]) {
		out.Error = "không còn bí mật “" + refs[0] + "” – chọn lại key ở Cài đặt → Hỏi AI"
		return out
	}
	if _, err := ai.NewChat(c, nil); err != nil {
		out.Error = err.Error()
	}
	return out
}

// assistantBrain – bộ não sẽ dùng ("" = chưa có gì) và mã đồng ý gửi nội dung màn hình.
func assistantBrain(s store.Settings) (use, agree string) {
	if s.Assistant.Agent != store.AgentAPI {
		if g, err := pickAgent(s.Assistant); err == nil {
			return g.ID, g.ID
		} else if s.Assistant.Agent != "" {
			return "", ""
		}
	}
	d := assistantAPI(s)
	switch {
	case d.Error != "" && s.Assistant.Agent == "":
		return "", ""
	case d.Local:
		return store.AgentAPI, ""
	}
	return store.AgentAPI, store.AgentAPI + ":" + d.Name
}

// withKey thay {{secret.*}} bằng giá trị thật.
func withKey(ctx context.Context, c ai.Config) (ai.Config, error) {
	names := secrets.Refs(c.Key)
	if len(names) == 0 {
		return c, nil
	}
	vals, missing, err := store.Secrets().Resolve(ctx, names)
	if err != nil {
		return c, err
	}
	if len(missing) > 0 {
		return c, errors.New("chưa đọc được key “" + missing[0] + "” – xem Cài đặt → Bí mật")
	}
	c.Key = secrets.Expand(c.Key, vals)
	return c, nil
}

// askDirect giao việc cho vòng tự gọi.
func (a *App) askDirect(s store.Settings, text string, fresh bool) error {
	if d := assistantAPI(s); d.Error != "" {
		return errors.New(d.Error)
	}
	if a.mcp == nil {
		return errors.New("app chưa sẵn sàng")
	}
	c, err := withKey(a.ctx, assistantConfig(s))
	if err != nil {
		return err
	}
	d := assistant.Direct{Notes: noteLines(), Budget: budgetOf(s.Assistant), Connect: a.assistantBox}
	if d.Chat, err = ai.NewChat(c, nil); err != nil {
		return err
	}
	if c.Model = s.Assistant.LookModel; c.Model != "" {
		if d.Eye, err = ai.New(c, nil); err != nil {
			return err
		}
	}
	a.keepOpen()
	// đổi hãng / model thì phiên cũ không dùng lại được: phần nghĩ thầm chỉ đúng model đã viết nó đọc được
	name, _ := vendor(c)
	return a.helper.Ask(store.AgentAPI+":"+name+":"+assistantConfig(s).Model, d.Runner(&a.talks), text, fresh)
}

func (a *App) assistantBox(ctx context.Context, token string) (assistant.Toolbox, func(), error) {
	cs, err := a.mcp.InProcess(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	return assistant.MCPBox{S: cs}, func() { _ = cs.Close() }, nil
}

func budgetOf(s store.AssistantSettings) *assistant.Budget {
	return &assistant.Budget{Task: s.TaskUSD, Day: s.DayUSD, Today: store.AIUsageOn(time.Now()).USD, Record: func(u ai.Usage) float64 {
		usd := s.Price.Cost(u)
		_, _ = store.AddAIUsage(time.Now(), u, usd) // không ghi được sổ thì trần mỗi việc vẫn giữ
		return usd
	}}
}

// TryAssistantAI – nút Thử kết nối: một câu hỏi ngắn tới đúng model trợ lý sẽ dùng, không gửi màn hình.
func (a *App) TryAssistantAI() (string, error) {
	c, err := withKey(a.ctx, assistantConfig(store.CurrentSettings()))
	if err != nil {
		return "", err
	}
	chat, err := ai.NewChat(c, nil)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, tryTimeout)
	defer cancel()
	u, err := assistant.TryChat(ctx, chat)
	budgetOf(store.CurrentSettings().Assistant).Record(u)
	if err != nil {
		return "", err
	}
	return assistantAPI(store.CurrentSettings()).Name, nil
}

func noteLines() string {
	list := store.AssistantNotes()
	if len(list) == 0 {
		return ""
	}
	return "- " + strings.Join(list, "\n- ")
}

// RememberForAssistant ghi một điều do chính người dùng gõ; ForgetForAssistant xoá.
func (a *App) RememberForAssistant(text string) ([]string, error) {
	return store.AddAssistantNote(text)
}
func (a *App) ForgetForAssistant(text string) ([]string, error) {
	return store.RemoveAssistantNote(text)
}
