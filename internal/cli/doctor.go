package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"ghosthand/internal/doctor"
	"ghosthand/internal/mcphost"
	"ghosthand/internal/store"
)

// `ghosthand doctor` (bước 76 C2): khám qua app đang mở – quyền macOS gắn theo app, chạy ngay trong Terminal thì ra quyền
// của Terminal. App chưa mở thì chỉ khám phần không cần app, không tự mở.

const doctorUsage = `  ghosthand doctor [--json]             kiểm tra máy đã sẵn sàng chưa: quyền, chụp màn hình, đọc chữ, cổng, app AI, ổ đĩa`

func parseDoctor(args []string) (asJSON bool, err error) {
	for _, a := range args[1:] {
		switch a {
		case "--json":
			asJSON = true
		case "--help", "-h":
			return false, errHelp
		default:
			return false, fmt.Errorf("không biết %q", a)
		}
	}
	return asJSON, nil
}

func (c *Client) Doctor(asJSON bool, out, errOut io.Writer) int {
	var cs []doctor.Check
	if c.try() {
		if err := c.do("GET", "/doctor", nil, &cs); err != nil {
			return askFailed(err, errOut)
		}
	} else {
		cs = offlineChecks()
	}
	return report(cs, asJSON, "Máy đã sẵn sàng.", out)
}

// askFailed – gọi app không được: app từ chối (1) hay không nối được (3).
func askFailed(err error, errOut io.Writer) int {
	fmt.Fprintf(errOut, "Lỗi: %v\n", err)
	var ae *apiError
	if errors.As(err, &ae) {
		return ExitFail
	}
	return ExitConnect
}

// report in danh sách mục, trả mã thoát; good = câu in khi không có gì phải xem.
func report(cs []doctor.Check, asJSON bool, good string, out io.Writer) int {
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(cs)
	} else {
		printChecks(out, cs, good)
	}
	if doctor.Failed(cs) {
		return ExitFail
	}
	return ExitOK
}

func offlineChecks() []doctor.Check {
	dir, _ := store.ConfigDir()
	rest := doctor.Run(context.Background(), []doctor.Probe{doctor.Hosts(systemHosts), doctor.Disk(dir)})
	return slices.Concat([]doctor.Check{{ID: "app", Name: "Ghosthand", State: doctor.Warn, Msg: "app chưa mở – chưa kiểm tra được quyền, chụp màn hình, đọc chữ", Fix: "mở Ghosthand rồi chạy lại lệnh này"}}, rest)
}

func systemHosts() ([]mcphost.Info, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	env, err := mcphost.System()
	return mcphost.List(env, exe), err
}

var stateMark = map[doctor.State]string{doctor.OK: "✓", doctor.Warn: "!", doctor.Fail: "✗", doctor.Skip: "–"}

func printChecks(out io.Writer, cs []doctor.Check, good string) {
	bad := 0
	for _, c := range cs {
		fmt.Fprintf(out, "%s %s", stateMark[c.State], c.Name)
		if c.Msg != "" {
			fmt.Fprintf(out, ": %s", c.Msg)
		}
		fmt.Fprintln(out)
		if c.State == doctor.Fail || c.State == doctor.Warn {
			bad++
			if c.Fix != "" {
				fmt.Fprintf(out, "    → %s\n", c.Fix)
			}
		}
	}
	if bad == 0 {
		fmt.Fprintf(out, "\n%s\n", good)
		return
	}
	fmt.Fprintf(out, "\n%d mục cần xem.\n", bad)
}
