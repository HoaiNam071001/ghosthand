package mcpsrv

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Gọi lại an toàn (72 C5): client MCP quá giờ hay gửi lại y nguyên lời gọi – run_step kèm id thì lần hai nhận kết quả lần đầu, không
// bấm / gõ thêm lần nữa.

const maxReplays = 32

type replay struct {
	draft, id string
	sum       [32]byte
	done      chan struct{}
	res       *mcp.CallToolResult // đọc sau khi done đóng
	err       error
}

type replays struct {
	mu    sync.Mutex
	calls []*replay // cũ trước
}

// claim – mine = true: lần đầu thấy id, nơi gọi chạy rồi finish; false: đã / đang có người chạy, chờ kết quả của họ.
func (r *replays) claim(draft string, in runStepIn) (call *replay, mine bool, err error) {
	b, err := json.Marshal([]any{in.Step, in.Steps})
	if err != nil {
		return nil, false, err
	}
	sum := sha256.Sum256(b)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		if c.draft != draft || c.id != in.ID {
			continue
		}
		if c.sum != sum {
			return nil, false, &codedErr{"id_conflict", fmt.Sprintf("id %q đã dùng cho nội dung khác – việc mới thì đặt id mới", in.ID)}
		}
		return c, false, nil
	}
	call = &replay{draft: draft, id: in.ID, sum: sum, done: make(chan struct{})}
	if r.calls = append(r.calls, call); len(r.calls) > maxReplays {
		r.calls = slices.Delete(r.calls, 0, 1)
	}
	return call, true, nil
}

// finish ghi kết quả; keep = false (chưa đụng máy: sai tham số, nháp bận…) thì quên id để gọi lại được.
func (r *replays) finish(call *replay, res *mcp.CallToolResult, err error, keep bool) {
	if res != nil {
		c := *res // bản riêng: middleware có thể bỏ ảnh khỏi kết quả đã trả
		c.Content = slices.Clone(res.Content)
		res = &c
	}
	call.res, call.err = res, err
	close(call.done)
	if !keep {
		r.mu.Lock()
		r.calls = slices.DeleteFunc(r.calls, func(c *replay) bool { return c == call })
		r.mu.Unlock()
	}
}

// forget – bỏ nháp thì các id của nó dùng lại được.
func (r *replays) forget(draft string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = slices.DeleteFunc(r.calls, func(c *replay) bool { return c.draft == draft })
}

func (c *replay) wait(ctx context.Context) (*mcp.CallToolResult, any, error) {
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-c.done:
	}
	if c.res == nil || c.err != nil {
		return nil, nil, c.err
	}
	res := *c.res
	res.Content = append(slices.Clone(c.res.Content), &mcp.TextContent{Text: fmt.Sprintf("id %q đã chạy trước đó – đây là kết quả cũ, không chạy lại.", c.id)})
	return &res, nil, nil
}
