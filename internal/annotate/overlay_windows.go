package annotate

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"ghosthand/internal/model"
)

// Cửa sổ layered phủ vừa khung các hình, cùng kiểu với viền lúc chạy (runborder): click xuyên, không focus, không ở thanh tác vụ,
// không vào ảnh chụp; sống trên một luồng riêng có message loop.
var (
	user32  = syscall.NewLazyDLL("user32.dll")
	gdi32   = syscall.NewLazyDLL("gdi32.dll")
	kernel  = syscall.NewLazyDLL("kernel32.dll")
	pRegCls = user32.NewProc("RegisterClassExW")
	pCreate = user32.NewProc("CreateWindowExW")
	pDefWnd = user32.NewProc("DefWindowProcW")
	pGetMsg = user32.NewProc("GetMessageW")
	pDispat = user32.NewProc("DispatchMessageW")
	pPost   = user32.NewProc("PostMessageW")
	pShow   = user32.NewProc("ShowWindow")
	pSetPos = user32.NewProc("SetWindowPos")
	pULW    = user32.NewProc("UpdateLayeredWindow")
	pAffin  = user32.NewProc("SetWindowDisplayAffinity")
	pText   = user32.NewProc("DrawTextW")
	pCDC    = gdi32.NewProc("CreateCompatibleDC")
	pDelDC  = gdi32.NewProc("DeleteDC")
	pDIB    = gdi32.NewProc("CreateDIBSection")
	pFont   = gdi32.NewProc("CreateFontW")
	pSelect = gdi32.NewProc("SelectObject")
	pDelObj = gdi32.NewProc("DeleteObject")
	pColor  = gdi32.NewProc("SetTextColor")
	pBkMode = gdi32.NewProc("SetBkMode")
	pFlush  = gdi32.NewProc("GdiFlush")
	pModule = kernel.NewProc("GetModuleHandleW")
)

const (
	wsPopup = 0x80000000
	// LAYERED | TRANSPARENT | TOOLWINDOW | NOACTIVATE | TOPMOST
	wsExOverlay = 0x00080000 | 0x00000020 | 0x00000080 | 0x08000000 | 0x00000008
	wmApp       = 0x8000 + 1
	swHide      = 0
	swShowNA    = 8
	swpNoActiv  = 0x0010
	ulwAlpha    = 2
	wdaExclude  = 0x11
	// DT_CENTER | DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX | DT_END_ELLIPSIS
	dtLine = 0x1 | 0x4 | 0x20 | 0x800 | 0x8000
)

var (
	mu    sync.Mutex
	want  []Placed // rỗng = ẩn
	start sync.Once
	ready = make(chan struct{}) // đóng khi luồng cửa sổ tạo xong (hoặc thất bại)
	hwnd  uintptr
)

func show(placed []Placed) {
	mu.Lock()
	want = placed
	mu.Unlock()
	start.Do(func() { go loop() })
	<-ready
	if hwnd != 0 {
		pPost.Call(hwnd, wmApp, 0, 0)
	}
}

func hide() {
	mu.Lock()
	idle := len(want) == 0
	mu.Unlock()
	if !idle { // chưa từng vẽ thì khỏi dựng cửa sổ
		show(nil)
	}
}

type (
	point    struct{ X, Y int32 }
	size     struct{ W, H int32 }
	rect     struct{ L, T, R, B int32 }
	blend    struct{ Op, Flags, Alpha, Format byte }
	wndClass struct {
		Size, Style                        uint32
		WndProc                            uintptr
		ClsExtra, WndExtra                 int32
		Instance, Icon, Cursor, Background uintptr
		MenuName, ClassName                *uint16
		IconSm                             uintptr
	}
	msg struct {
		Hwnd    uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      point
	}
	bmi struct {
		Size         uint32
		W, H         int32
		Planes, Bits uint16
		Compression  uint32
		ImageSize    uint32
		XPpm, YPpm   int32
		Used, Imp    uint32
	}
)

func loop() {
	runtime.LockOSThread()
	inst, _, _ := pModule.Call(0)
	name, _ := syscall.UTF16PtrFromString(Title)
	cls := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), WndProc: syscall.NewCallback(wndProc), Instance: inst, ClassName: name}
	pRegCls.Call(uintptr(unsafe.Pointer(&cls)))
	h, _, _ := pCreate.Call(wsExOverlay, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), wsPopup, 0, 0, 1, 1, 0, 0, inst, 0)
	if h != 0 {
		pAffin.Call(h, wdaExclude)
		hwnd = h
	}
	close(ready)
	if h == 0 {
		return
	}
	var m msg
	for {
		if r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pDispat.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func wndProc(h, m, wp, lp uintptr) uintptr {
	if m == wmApp {
		mu.Lock()
		placed := want
		mu.Unlock()
		if len(placed) == 0 || !present(h, placed) {
			pShow.Call(h, swHide)
		}
		return 0
	}
	r, _, _ := pDefWnd.Call(h, m, wp, lp)
	return r
}

// present vẽ mọi hình vào một bitmap phủ vừa khung chung rồi đẩy lên cửa sổ.
func present(h uintptr, placed []Placed) bool {
	var all image.Rectangle
	for _, p := range placed {
		b := p.Bounds()
		all = all.Union(image.Rect(b.X, b.Y, b.X+b.W, b.Y+b.H))
	}
	w, ht := all.Dx(), all.Dy()
	if w <= 0 || ht <= 0 {
		return false
	}
	dc, _, _ := pCDC.Call(0)
	hdr := bmi{Size: 40, W: int32(w), H: -int32(ht), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bm, _, _ := pDIB.Call(dc, uintptr(unsafe.Pointer(&hdr)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	defer pDelDC.Call(dc)
	if bm == 0 || bits == nil {
		return false
	}
	defer pDelObj.Call(bm)
	old, _, _ := pSelect.Call(dc, bm)
	defer pSelect.Call(dc, old)
	buf := unsafe.Slice((*uint32)(bits), w*ht)
	clear(buf)
	for _, p := range placed {
		b := p.Bounds()
		stamp(buf, w, p.Render(1), b.X-all.Min.X, b.Y-all.Min.Y)
	}
	pColor.Call(dc, 0xFFFFFF)
	pBkMode.Call(dc, 1)
	for _, p := range placed {
		for _, t := range p.Texts() {
			t.Box.X, t.Box.Y = t.Box.X-all.Min.X, t.Box.Y-all.Min.Y
			drawText(dc, t)
		}
	}
	pFlush.Call()
	for i, c := range buf { // GDI ghi alpha = 0 ở chỗ có chữ; chữ luôn nằm trên nền đặc
		if c != 0 && c>>24 == 0 {
			buf[i] = c | 0xFF000000
		}
	}
	pos, sz, src := point{int32(all.Min.X), int32(all.Min.Y)}, size{int32(w), int32(ht)}, point{}
	bf := blend{Alpha: 255, Format: 1}
	pSetPos.Call(h, ^uintptr(0), uintptr(all.Min.X), uintptr(all.Min.Y), uintptr(w), uintptr(ht), swpNoActiv)
	pULW.Call(h, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&sz)), dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), ulwAlpha)
	pShow.Call(h, swShowNA)
	return true
}

// stamp chồng img (RGBA nhân alpha) lên buf (BGRA nhân alpha) tại (x, y).
func stamp(buf []uint32, w int, img *image.RGBA, x, y int) {
	for j := range img.Rect.Dy() {
		for i := range img.Rect.Dx() {
			s := img.Pix[j*img.Stride+i*4:]
			a := uint32(s[3])
			if a == 0 {
				continue
			}
			d := &buf[(y+j)*w+x+i]
			under := func(shift uint) uint32 { return (*d >> shift & 0xFF) * (255 - a) / 255 }
			*d = (a+under(24))<<24 | (uint32(s[0])+under(16))<<16 | (uint32(s[1])+under(8))<<8 | (uint32(s[2]) + under(0))
		}
	}
}

func drawText(dc uintptr, t Text) {
	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	const semibold, smooth, defaultCharset = 600, 4, 1 // ANTIALIASED_QUALITY: ClearType để lại viền màu trên nền trong suốt
	font, _, _ := pFont.Call(uintptr(-int32(t.Size)), 0, 0, 0, semibold, 0, 0, 0, defaultCharset, 0, 0, smooth, 0, uintptr(unsafe.Pointer(face)))
	if font == 0 {
		return
	}
	old, _, _ := pSelect.Call(dc, font)
	s, err := syscall.UTF16FromString(t.S)
	if err == nil {
		r := winRect(t.Box)
		pText.Call(dc, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&r)), dtLine)
	}
	pSelect.Call(dc, old)
	pDelObj.Call(font)
}

func winRect(b model.Rect) rect {
	return rect{int32(b.X), int32(b.Y), int32(b.X + b.W), int32(b.Y + b.H)}
}
