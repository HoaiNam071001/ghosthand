package device

import (
	"errors"
	"fmt"
	"image"
	"log"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"ghosthand/internal/vision"
)

// Đọc chữ trên Windows bằng Tesseract 5 + gói vie (bước 40 O1) – OCR Windows không có tiếng Việt. Gọi C API của
// libtesseract-5.dll qua syscall (không cgo); DLL + mô hình kèm trong exe (ocr_tessbundle_windows.go). Một TessBaseAPI
// nạp mô hình một lần, dùng lại suốt phiên – không an toàn đa luồng nên khoá.

const (
	tessScale = 2  // chữ UI 11–14 px phải phóng ×2 mới đúng dấu (40 O0)
	tessPad   = 16 // lề trắng (px ảnh đã phóng)
	tessPSM   = 11 // sparse text: chữ rải rác trên giao diện, không theo đoạn
)

// tessMode – cách dùng một đối tượng Tesseract: gói ngôn ngữ, kiểu trang, lề ảnh, độ tin cậy tối thiểu, ký tự cấm.
type tessMode struct {
	lang, dpi, blacklist string
	psm, pad             int
	minConf              float64
}

var (
	tessText = tessMode{lang: "vie", dpi: "144", psm: tessPSM, pad: tessPad, minConf: tessMinConf} // ảnh chụp màn ~72–96 dpi × 2
	// con số đã cắt riêng (vision.FixNumbers): một dòng; ngoặc / gạch đứng chỉ là số 1 đọc nhầm
	tessNumber = tessMode{lang: "eng", dpi: "200", psm: 7, pad: vision.NumPad, minConf: 1, blacklist: "|[]{}!"}
)

// tessLanes – số đối tượng Tesseract chạy song song: lượt chính, lượt cửa sổ rộng, lượt ảnh xám (cỡ gốc rồi chữ to).
const tessLanes = 3

var tess struct {
	sync.Mutex
	once sync.Once
	apis [tessLanes]*tessAPI
	nums [tessLanes]*tessAPI // gói eng đọc lại con số; nil = nạp không được, giữ số của gói vie
	err  error
}

func loadTess() {
	for i := range tess.apis {
		if tess.apis[i], tess.err = newTessAPI(tessText); tess.err != nil {
			return
		}
	}
	for i := range tess.nums {
		var err error
		if tess.nums[i], err = newTessAPI(tessNumber); err != nil {
			tess.nums = [tessLanes]*tessAPI{}
			log.Printf("OCR: không nạp được gói eng, con số có thể đọc sai: %v", err)
			return
		}
	}
}

// readNumbers đọc từng miếng số, chia đều cho các đối tượng chạy song song.
func readNumbers(crops []vision.NumCrop) []vision.TextLine {
	out := make([]vision.TextLine, len(crops))
	var wg sync.WaitGroup
	for lane, api := range tess.nums {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := lane; i < len(crops); i += tessLanes {
				if ls, err := api.read(crops[i].Img, crops[i].Scale); err == nil && len(ls) > 0 {
					out[i] = ls[0]
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// tessRead đọc chữ bằng Tesseract; lỗi nạp (thiếu bộ kèm, DLL hỏng) trả lỗi để readText rơi về OCR Windows.
// Các lượt phụ chỉ bù cho lượt chính (chữ đậm cỡ vừa mà chuẩn hoá nền khoét rỗng) nên chạy song song để không chậm hơn lượt chính.
func tessRead(src image.Image) ([]vision.TextLine, error) {
	tess.Lock()
	defer tess.Unlock()
	tess.once.Do(loadTess)
	if tess.err != nil {
		return nil, tess.err
	}
	var main, wide, plain, big []vision.TextLine
	var mainErr error
	var wg sync.WaitGroup
	wg.Add(tessLanes)
	go func() {
		defer wg.Done()
		main, mainErr = tess.apis[0].read(vision.PrepOCR(src, tessScale, tessPad), tessScale)
	}()
	go func() {
		defer wg.Done()
		wide, _ = tess.apis[1].read(vision.PrepOCRWin(src, tessScale, tessPad, vision.PrepWinWide), tessScale)
	}()
	go func() {
		defer wg.Done()
		// chữ trắng đậm trên nền tối (“ĐÃ CHỌN: 4 MÓN”) đọc đúng ở ảnh xám cỡ gốc, không phóng không chuẩn hoá nền
		plain, _ = tess.apis[2].read(vision.ShrinkGray(src, 1, tessPad), 1)
		big, _ = tess.apis[2].read(vision.ShrinkGray(src, vision.BigTextScale, tessPad), vision.BigTextScale)
	}()
	wg.Wait()
	if mainErr != nil {
		return nil, mainErr
	}
	// chữ to trước: lượt xám cỡ gốc hay đọc “ĐANG CHỜ” thành “ĐANG CHè” – đủ chữ để chặn dòng đúng của lượt chữ to nếu gộp trước
	lines := vision.MergeBigLines(main, big)
	lines = vision.MergeWideLines(lines, wide)
	lines = vision.MergeWideLines(lines, plain)
	lines = vision.MergeAgreed(lines, big, wide, plain)
	if tess.nums[0] == nil {
		return lines, nil
	}
	return vision.FixNumbers(src, lines, [][]vision.TextLine{big, wide, plain}, readNumbers), nil
}

type tessAPI struct {
	mode   tessMode
	handle uintptr
	proc   map[string]uintptr
	keep   [][]byte // chuỗi C đã truyền vào DLL – giữ để GC không thu hồi
}

func newTessAPI(mode tessMode) (*tessAPI, error) {
	dir, err := tessBundleDir()
	if err != nil {
		return nil, err
	}
	lib, err := loadLibraryAt(filepath.Join(dir, "libtesseract-5.dll"))
	if err != nil {
		return nil, err
	}
	t := &tessAPI{mode: mode, proc: map[string]uintptr{}}
	for _, name := range []string{"TessBaseAPICreate", "TessBaseAPIInit3", "TessBaseAPISetVariable", "TessBaseAPISetPageSegMode",
		"TessBaseAPISetImage", "TessBaseAPIRecognize", "TessBaseAPIGetTsvText", "TessDeleteText", "TessBaseAPIClear"} {
		p, err := syscall.GetProcAddress(lib, name)
		if err != nil {
			return nil, fmt.Errorf("libtesseract thiếu %s: %w", name, err)
		}
		t.proc[name] = p
	}
	t.handle = t.call("TessBaseAPICreate")
	if t.handle == 0 {
		return nil, errors.New("không dựng được Tesseract")
	}
	// Init3 nhận thư mục chứa <gói>.traineddata (có dấu / cuối)
	if r := t.call("TessBaseAPIInit3", t.handle, t.cstr(dir+`\`), t.cstr(mode.lang)); r != 0 {
		return nil, fmt.Errorf("Tesseract không nạp được gói %s ở %s (mã %d)", mode.lang, dir, int32(r))
	}
	t.call("TessBaseAPISetPageSegMode", t.handle, uintptr(mode.psm))
	t.call("TessBaseAPISetVariable", t.handle, t.cstr("user_defined_dpi"), t.cstr(mode.dpi))
	t.call("TessBaseAPISetVariable", t.handle, t.cstr("debug_file"), t.cstr("NUL")) // không in cảnh báo ra stderr
	if mode.blacklist != "" {
		t.call("TessBaseAPISetVariable", t.handle, t.cstr("tessedit_char_blacklist"), t.cstr(mode.blacklist))
	}
	return t, nil
}

func (t *tessAPI) call(name string, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(t.proc[name], args...)
	return r
}

// read đọc ảnh g đã chuẩn bị ở tỷ lệ scale so với ảnh gốc (khung trả về theo px ảnh gốc).
func (t *tessAPI) read(g *image.Gray, scale float64) ([]vision.TextLine, error) {
	w, h := g.Rect.Dx(), g.Rect.Dy()
	if w <= 2*t.mode.pad || h <= 2*t.mode.pad {
		return nil, nil
	}
	t.call("TessBaseAPISetImage", t.handle, uintptr(unsafe.Pointer(&g.Pix[0])), uintptr(w), uintptr(h), 1, uintptr(g.Stride))
	defer t.call("TessBaseAPIClear", t.handle)
	r := t.call("TessBaseAPIRecognize", t.handle, 0)
	runtime.KeepAlive(g)
	if r != 0 {
		return nil, fmt.Errorf("Tesseract đọc lỗi (mã %d)", int32(r))
	}
	p := t.call("TessBaseAPIGetTsvText", t.handle, 0)
	if p == 0 {
		return nil, nil
	}
	defer t.call("TessDeleteText", p)
	return parseTessTSV(cString(p), scale, t.mode.pad, t.mode.minConf), nil
}

// loadLibraryAt nạp DLL theo đường dẫn tuyệt đối, DLL phụ thuộc tìm trong cùng thư mục (LOAD_WITH_ALTERED_SEARCH_PATH).
func loadLibraryAt(path string) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, _, e := kernel32.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(p)), 0, 0x00000008)
	if h == 0 {
		return 0, fmt.Errorf("không nạp được %s: %w", filepath.Base(path), e)
	}
	return syscall.Handle(h), nil
}

// cstr – chuỗi C kết thúc 0, giữ trong t.keep (chỉ dùng lúc dựng – vài chuỗi).
func (t *tessAPI) cstr(s string) uintptr {
	b := append([]byte(s), 0)
	t.keep = append(t.keep, b)
	return uintptr(unsafe.Pointer(&b[0]))
}

// cString chép chuỗi C (UTF-8, kết thúc 0) do DLL cấp – qua lstrlenA + RtlMoveMemory để không đổi uintptr → unsafe.Pointer (go vet).
func cString(p uintptr) string {
	n, _, _ := kernel32.NewProc("lstrlenA").Call(p)
	if n == 0 {
		return ""
	}
	buf := make([]byte, n)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, n)
	return string(buf)
}
