package aitest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"ghosthand/internal/ai"
)

// ScriptedChat trả lần lượt từng câu đã soạn và nhớ các tin nhắn đã nhận. Mỗi lượt cũng kiểm luật chung của các hãng: lời gọi tool
// nào cũng có đúng một kết quả ở tin nhắn ngay sau.
type ScriptedChat struct {
	Turns []Turn
	mu    sync.Mutex
	Got   [][]ai.Msg
	Sys   []string
	Tools [][]ai.Tool
}

type Turn struct {
	Reply ai.Reply
	Err   error
}

// Say – model chỉ nói.
func Say(text string) Turn { return Turn{Reply: ai.Reply{Text: text, Stop: ai.StopDone}} }

// Do – model gọi tool: tên, tham số JSON, tên, tham số…
func Do(nameArgs ...string) Turn {
	r := ai.Reply{Stop: ai.StopTools, Raw: json.RawMessage(`"raw"`), Usage: ai.Usage{In: 100, Out: 10}}
	for i := 0; i+1 < len(nameArgs); i += 2 {
		r.Calls = append(r.Calls, ai.Call{Name: nameArgs[i], Args: json.RawMessage(nameArgs[i+1])})
	}
	return Turn{Reply: r}
}

func (s *ScriptedChat) Chat(_ context.Context, sys string, tools []ai.Tool, msgs []ai.Msg) (ai.Reply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.Got)
	s.Got, s.Sys, s.Tools = append(s.Got, slices.Clone(msgs)), append(s.Sys, sys), append(s.Tools, tools)
	if err := Paired(msgs); err != nil {
		return ai.Reply{}, err
	}
	if n >= len(s.Turns) {
		return ai.Reply{}, fmt.Errorf("kịch bản giả chỉ có %d lượt", len(s.Turns))
	}
	t := s.Turns[n]
	t.Reply.Calls = slices.Clone(t.Reply.Calls)
	for i := range t.Reply.Calls {
		if t.Reply.Calls[i].ID == "" {
			t.Reply.Calls[i].ID = fmt.Sprintf("c%d-%d", n, i)
		}
	}
	return t.Reply, t.Err
}

// Paired – mỗi lời gọi có đúng một kết quả ở tin nhắn ngay sau, không có kết quả mồ côi, tin đầu là của người dùng.
func Paired(msgs []ai.Msg) error {
	if len(msgs) == 0 || msgs[0].Role != ai.RoleUser {
		return fmt.Errorf("tin nhắn đầu phải là của người dùng")
	}
	var want []string
	for i, m := range msgs {
		var got []string
		for _, r := range m.Results {
			got = append(got, r.ID)
		}
		if !slices.Equal(want, got) {
			return fmt.Errorf("tin %d: chờ kết quả %v, có %v", i, want, got)
		}
		want = nil
		for _, c := range m.Calls {
			want = append(want, c.ID)
		}
	}
	if len(want) > 0 {
		return fmt.Errorf("lời gọi %v chưa có kết quả", want)
	}
	return nil
}
