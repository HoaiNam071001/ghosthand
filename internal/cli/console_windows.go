package cli

import (
	"os"
	"os/exec"
	"syscall"
)

// exe Windows build dạng GUI (không có console) – gắn vào console của terminal đang gọi để in được chữ.
// Chạy từ Explorer (không có console cha) thì bỏ qua. Luồng đã chuyển ra file / pipe (`doctor --json > a.txt`) thì giữ
// nguyên: ghi đè bằng console là file trống. Phải xem trước khi gắn.
func AttachConsole() {
	keepIn, keepOut, keepErr := redirected(os.Stdin), redirected(os.Stdout), redirected(os.Stderr)
	const attachParent = ^uintptr(0) // ATTACH_PARENT_PROCESS = (DWORD)-1
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")
	if ok, _, _ := proc.Call(attachParent); ok == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		if !keepOut {
			os.Stdout = f
		}
		if !keepErr {
			os.Stderr = f
		}
	}
	if keepIn {
		return
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = f
	}
}

// redirected – luồng đang trỏ vào file hoặc pipe, không phải console hay handle trống của exe GUI.
func redirected(f *os.File) bool {
	if f == nil {
		return false
	}
	t, err := syscall.GetFileType(syscall.Handle(f.Fd()))
	return err == nil && (t == syscall.FILE_TYPE_DISK || t == syscall.FILE_TYPE_PIPE)
}

func detach(cmd *exec.Cmd) {
	const detachedProcess, newGroup = 0x00000008, 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | newGroup}
}
