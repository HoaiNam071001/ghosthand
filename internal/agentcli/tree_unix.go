//go:build !windows

package agentcli

import (
	"os/exec"
	"syscall"
)

// startTree chạy cmd trong nhóm tiến trình riêng; kill giết cả nhóm (app AI + `ghosthand --mcp` nó mở).
func startTree(cmd *exec.Cmd) (kill func(), err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	return func() { _ = syscall.Kill(-pid, syscall.SIGKILL) }, nil
}
