package assistant

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"ghosthand/internal/ai"
)

// MCPBox – tool của Ghosthand qua phiên MCP trong tiến trình (mcpsrv.InProcess): không có bộ tool thứ hai, nên hỏi quyền, tool bị tắt,
// nhật ký, ô mật khẩu, Giới hạn AI… giống hệt AI nối từ ngoài.
type MCPBox struct{ S *mcp.ClientSession }

func (b MCPBox) Tools(ctx context.Context) ([]ai.Tool, error) {
	list, err := b.S.ListTools(ctx, nil)
	if err != nil {
		return nil, err
	}
	out := make([]ai.Tool, 0, len(list.Tools))
	for _, t := range list.Tools {
		schema, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, err
		}
		out = append(out, ai.Tool{Name: t.Name, Desc: t.Description, Schema: schema})
	}
	return out, nil
}

func (b MCPBox) Call(ctx context.Context, name string, args json.RawMessage) (ai.Result, error) {
	r, err := b.S.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return ai.Result{}, err
	}
	out := ai.Result{IsError: r.IsError}
	var text []string
	for _, c := range r.Content {
		switch v := c.(type) {
		case *mcp.TextContent:
			text = append(text, v.Text)
		case *mcp.ImageContent:
			out.Images = append(out.Images, v.Data)
		}
	}
	out.Text = strings.Join(text, "\n")
	return out, nil
}
