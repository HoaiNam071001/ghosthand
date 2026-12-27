package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ghosthand/internal/mcphost"
)

// `ghosthand connect | disconnect <app>` (bước 76 C5): chỉ sửa file cấu hình của app AI, không cần mở Ghosthand.

const connectUsage = `  ghosthand connect <app> [--replace]   nối Ghosthand vào app AI (claude-desktop, claude-code, cursor, codex, gemini, opencode, copilot)
  ghosthand connect --list              xem các app AI trên máy đang nối tới đâu
  ghosthand disconnect <app>            gỡ ra, chỉ mục trỏ tới chính bản này
    --replace  thay mục đang trỏ tới bản Ghosthand khác`

type connectArgs struct {
	app     string
	remove  bool
	list    bool
	replace bool
}

func parseConnect(args []string) (connectArgs, error) {
	a := connectArgs{remove: args[0] == "disconnect"}
	for _, arg := range args[1:] {
		switch {
		case arg == "--help" || arg == "-h":
			return a, errHelp
		case arg == "--list" && !a.remove:
			a.list = true
		case arg == "--replace" && !a.remove:
			a.replace = true
		case strings.HasPrefix(arg, "-"):
			return a, fmt.Errorf("không biết cờ %s", arg)
		case a.app != "":
			return a, fmt.Errorf("thừa %q – chỉ một app mỗi lần", arg)
		default:
			a.app = arg
		}
	}
	if a.app == "" && !a.list {
		return a, errors.New("thiếu tên app AI – xem: ghosthand connect --list")
	}
	return a, nil
}

func connect(a connectArgs, out, errOut io.Writer) int {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe) // gọi qua liên kết trong PATH vẫn ghi đường dẫn thật của app
	}
	env, envErr := mcphost.System()
	if err = errors.Join(err, envErr); err != nil {
		fmt.Fprintf(errOut, "Lỗi: %v\n", err)
		return ExitFail
	}
	return connectIn(env, exe, a, out, errOut)
}

func connectIn(env mcphost.Env, exe string, a connectArgs, out, errOut io.Writer) int {
	if a.list {
		for _, in := range mcphost.List(env, exe) {
			fmt.Fprintf(out, "%-15s %-20s %s\n", in.ID, in.Name, stateText(in))
		}
		return ExitOK
	}
	var in mcphost.Info
	var err error
	if a.remove {
		in, err = mcphost.Disconnect(env, a.app, exe)
	} else {
		in, err = mcphost.Connect(env, a.app, exe, a.replace)
	}
	var other *mcphost.OtherError
	if errors.As(err, &other) && !a.remove {
		err = fmt.Errorf("%w – thêm --replace để thay", err)
	}
	if err != nil {
		fmt.Fprintf(errOut, "Lỗi: %v\n", err)
		return ExitFail
	}
	fmt.Fprintf(out, "%s: %s – thoát hẳn rồi mở lại app đó\n%s\n", in.Name, stateText(in), in.Path)
	return ExitOK
}

func stateText(in mcphost.Info) string {
	switch in.State {
	case mcphost.NotInstalled:
		return "không thấy trên máy"
	case mcphost.NotConnected:
		return "chưa nối"
	case mcphost.Connected:
		return "đã nối"
	case mcphost.Other:
		return "đang trỏ nơi khác: " + in.Target
	case mcphost.Missing:
		return "trỏ tới bản không còn: " + in.Target
	default:
		return "phải dán tay: " + in.Reason
	}
}
