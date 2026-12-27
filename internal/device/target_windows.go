package device

import (
	"errors"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procGetClassName     = user32.NewProc("GetClassNameW")
	procGetWindow        = user32.NewProc("GetWindow")
	procGetProcessTimes  = kernel32.NewProc("GetProcessTimes")
	advapi32             = syscall.NewLazyDLL("advapi32.dll")
	procOpenProcessToken = advapi32.NewProc("OpenProcessToken")
	procGetTokenInfo     = advapi32.NewProc("GetTokenInformation")
	procSidSubCount      = advapi32.NewProc("GetSidSubAuthorityCount")
	procSidSub           = advapi32.NewProc("GetSidSubAuthority")
)

func hitTarget(x, y int) (Target, error) {
	pt := uintptr(uint32(int32(x))) | uintptr(uint32(int32(y)))<<32 // POINT truyền theo giá trị (x64: một thanh ghi)
	h, _, _ := procWindowFromPoint.Call(pt)
	if h == 0 {
		return Target{System: SystemDesktop}, nil
	}
	if root, _, _ := procGetAncestor.Call(h, gaRoot); root != 0 {
		h = root
	}
	return windowTarget(h), nil
}

func frontTarget() (Target, error) {
	h, _, _ := procGetForegroundWindow.Call()
	if h == 0 {
		return Target{}, errors.New("không có cửa sổ nào đang ở trước")
	}
	return windowTarget(h), nil
}

func windowTarget(h uintptr) Target {
	const gwOwner = 4
	pid := windowPID(h)
	p := procOf(pid)
	owner, _, _ := procGetWindow.Call(h, gwOwner)
	t := Target{WindowID: uint64(h), PID: int(pid), Start: p.start, App: p.app, AppID: p.path, Title: windowTitle(h), Box: frameRect(h).rect(),
		Popup: owner != 0, Elevated: p.elevated}
	switch className(h) {
	case "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		t.System = SystemTaskbar
	case "Progman", "WorkerW":
		t.System = SystemDesktop
	case "#32768": // menu
		t.Popup = true
	}
	return t
}

func className(h uintptr) string {
	var buf [64]uint16
	n, _, _ := procGetClassName.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

type procFacts struct {
	start    int64
	app      string
	path     string
	elevated bool
}

var procCache = struct {
	sync.Mutex
	m map[uint32]procFacts
}{m: map[uint32]procFacts{}}

// procOf – tên + mức quyền của tiến trình, nhớ lại theo PID và lúc bắt đầu (PID dùng lại thì đọc lại).
func procOf(pid uint32) procFacts {
	const queryLimited = 0x1000
	h, _, _ := procOpenProcess.Call(queryLimited, 0, uintptr(pid))
	if h == 0 {
		path := processPath(pid)
		return procFacts{app: exeName(path), path: path}
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var born, exit, kern, user syscall.Filetime
	procGetProcessTimes.Call(h, uintptr(unsafe.Pointer(&born)), uintptr(unsafe.Pointer(&exit)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	start := born.Nanoseconds()
	procCache.Lock()
	defer procCache.Unlock()
	if p, ok := procCache.m[pid]; ok && p.start == start {
		return p
	}
	path := processPath(pid)
	p := procFacts{start: start, app: exeName(path), path: path}
	if mine, ok := ownIntegrity(); ok {
		level, denied := integrity(h)
		p.elevated = denied || level > mine // không cho mở token = tiến trình quyền cao hơn
	}
	if len(procCache.m) > 512 {
		clear(procCache.m)
	}
	procCache.m[pid] = p
	return p
}

var ownIntegrity = sync.OnceValues(func() (uint32, bool) {
	level, denied := integrity(^uintptr(0)) // GetCurrentProcess
	return level, !denied && level != 0
})

// integrity – mức toàn vẹn của tiến trình (0x2000 thường, 0x3000 quản trị); denied = hệ điều hành không cho xem.
func integrity(process uintptr) (level uint32, denied bool) {
	const tokenQuery, tokenIntegrityLevel = 0x8, 25
	var tok syscall.Handle
	if r, _, err := procOpenProcessToken.Call(process, tokenQuery, uintptr(unsafe.Pointer(&tok))); r == 0 {
		return 0, errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(tok)
	var label struct { // TOKEN_MANDATORY_LABEL + chỗ cho SID nằm ngay sau
		sid  uintptr
		attr uint32
		buf  [64]byte
	}
	var n uint32
	if r, _, _ := procGetTokenInfo.Call(uintptr(tok), tokenIntegrityLevel, uintptr(unsafe.Pointer(&label)), unsafe.Sizeof(label), uintptr(unsafe.Pointer(&n))); r == 0 {
		return 0, false
	}
	count, _, _ := procSidSubCount.Call(label.sid)
	if count == 0 {
		return 0, false
	}
	var c uint8
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&c)), count, 1)
	if c == 0 {
		return 0, false
	}
	sub, _, _ := procSidSub.Call(label.sid, uintptr(c-1))
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&level)), sub, 4)
	return level, false
}
