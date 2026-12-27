# 67. Nhường quyền thật – cảm biến chuột / phím vật lý

- [x] **67. Nhường quyền thật** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – xem [bảng đối chiếu](../../hoc-tu-deskdive.md))* – người ngồi máy bấm phím, bấm chuột hay cuộn là AI **dừng tay ngay và nhả mọi thứ đang giữ**, không chỉ khi chuột bị dời chỗ.
  - **Vì sao:** `device.WatchTouch` chỉ so vị trí chuột mỗi 50 ms. Người dùng gõ phím hoặc bấm chuột mà không dời con trỏ thì AI không biết, hai bên gõ chồng vào nhau. Tạm dừng cũng chỉ có tác dụng ở `gate.wait`: đang `hold` 5 giây hay đang kéo thả thì nút chuột vẫn bị giữ tới hết.
  - **DeskDive làm:** một event tap chỉ nghe (macOS) / hook mức thấp (Windows) cho biết sự kiện do phần cứng hay do phần mềm tạo; chỉ báo *loại* sự kiện, không bao giờ báo phím nào; mất cảm biến thì coi như không an toàn và dừng.
  - **Thứ tự:** C1 (thử cho chắc giả định) → C2–C4 (cảm biến) → C5–C6 (nhả tay) → C7–C9 (UI, tài liệu).
  - [x] C1. **Thử nhanh, ghi kết quả vào file này trước khi viết code thật.** Viết `scripts/spike/physinput/main.go` (xoá sau khi xong), in `loại, pid nguồn, cờ injected` cho từng sự kiện khi (a) người bấm, (b) robotgo bấm / gõ / cuộn, (c) điều khiển từ xa. Cần trả lời:
    - macOS: sự kiện từ robotgo có `kCGEventSourceUnixProcessID` = pid của app không, chuột / phím thật có = 0 không (Karabiner, Logi Options cũng nên thử)? Tap `kCGEventTapOptionListenOnly` có chạy khi app chỉ có quyền Accessibility, chưa có Input Monitoring không? Chưa rõ → dùng `CGPreflightListenEventAccess()` kiểm và thêm mục quyền (C8).
    - Windows: `SetCursorPos` (`device/cursor_windows.go`) có sinh `WM_MOUSEMOVE` ở `WH_MOUSE_LL` không, có cờ `LLMHF_INJECTED` không? Nếu **không có cờ** thì di chuột của engine sẽ bị nhầm là người thật → bỏ qua sự kiện move có toạ độ trùng điểm `TrackingInput` vừa ghi (ring 16 điểm, sai số `engineMoveTol`).
    - **Kết quả (2026-12-27, macOS):** sự kiện robotgo (dời chuột, phím) mang `kCGEventSourceUnixProcessID` = pid của app nên lọc sạch; tap chỉ nghe tạo được (máy thử có cả Accessibility lẫn Input Monitoring – chỉ có Accessibility thì chưa thử). Sự kiện tay người thật chưa đo (lúc làm không có người ngồi máy) → `checks.md`. Windows chưa chạy thử; `SetCursorPos` tới hook mà không mang cờ thì bỏ qua khi toạ độ trùng đúng điểm engine vừa đặt (`TrackingInput.EngineAt`).
  - [x] C2. **Phần thuần, có test:** file mới `internal/device/physinput.go`:
    ```go
    type PhysKind int
    const (PhysMove PhysKind = iota; PhysButton; PhysScroll; PhysKey; PhysEsc)
    // PhysEvent – một sự kiện phần cứng. Không mang mã phím: chỗ dùng chỉ cần biết "có người chạm".
    type PhysEvent struct{ Kind PhysKind; X, Y int; At time.Time }
    // TouchFilter – gộp sự kiện thành "người dùng nhường / không". Move phải dời > 6 px trong 250 ms (rung bàn không tính).
    type TouchFilter struct{ from PhysEvent; /* … */ }
    func (f *TouchFilter) Feed(e PhysEvent) (touched bool, by string) // by: "mouse" | "button" | "scroll" | "key" | "esc"
    ```
    Nút chuột, cuộn, phím → `touched` ngay ở sự kiện đầu. Bỏ qua: phím chỉ là Shift / Ctrl / Alt / Cmd đứng một mình, phím tắt app đang giữ (F6 / F8 / F10 – lấy từ chỗ đăng ký ở `internal/app/hotkey.go`, đừng viết cứng). Test bảng: rung 3 px × 10 lần không tính; dời 7 px trong 200 ms tính; dời 7 px trong 2 s không tính; một phím tính ngay.
  - [x] C3. **macOS** `internal/device/physinput_darwin.go` + `.m` nhỏ (mẫu cgo: `runborder/border_darwin.go`): `CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionListenOnly, mask, cb, NULL)` trên thread riêng có `CFRunLoop`; mask = move, 3 loại dragged, down của trái / phải / khác, scrollWheel, keyDown.
    - Trong callback: `pid := CGEventGetIntegerValueField(e, kCGEventSourceUnixProcessID)`; `pid != 0` → bỏ (engine hoặc phần mềm khác). Callback chỉ ghi vào ring buffer C + đánh thức, **không gọi Go trực tiếp** (callback chậm thì macOS tự tắt tap).
    - keyDown: chỉ so `keycode == 53` để ra `PhysEsc`, còn lại `PhysKey`. Không lưu, không log mã phím. Bỏ `kCGKeyboardEventAutorepeat`.
    - `kCGEventTapDisabledByTimeout` / `ByUserInput`: bật lại một lần; lần hai trong 10 s → trả `ErrPhysLost`.
    - Đang ở ô mật khẩu, macOS bật Secure Input và tap **không nhận được phím** – chuột vẫn nhận. Ghi chú này vào comment; bước 68 xử lý phần mật khẩu.
  - [x] C4. **Windows** `internal/device/physinput_windows.go`: goroutine `runtime.LockOSThread` + message loop riêng (mẫu `runborder/border_windows.go` `loop`), `SetWindowsHookExW(WH_MOUSE_LL / WH_KEYBOARD_LL)`. Bỏ sự kiện có `LLMHF_INJECTED|LLMHF_LOWER_IL_INJECTED` (0x1|0x2) hay `LLKHF_INJECTED|LLKHF_LOWER_IL_INJECTED` (0x10|0x02). Hook phải trả trong vài ms: chỉ đẩy vào channel có đệm, đầy thì đặt cờ mất → `ErrPhysLost`. Luôn `CallNextHookEx`. Không dùng chung hook với gohook (`hotkey.go`): gohook không cho biết cờ injected.
    - Hàm chung hai hệ: `func WatchPhysical(ctx context.Context, on func(PhysEvent)) error` – chạy tới khi ctx xong; `ErrPhysUnsupported` khi không tạo được (thiếu quyền), `ErrPhysLost` khi mất giữa chừng.
  - [x] C5. **Nối vào lần chạy:** thêm `Physical func(ctx, on) error` vào `session.Deps` (`deps.go`, mặc định `device.WatchPhysical` trong `withDefaults`). `session.go` / `exec.go` đã dài → code mới ở `internal/session/handover.go`: chuyển `touched` sang đó, thêm `watchPhysical(ctx, eng, r)`.
    - Vẫn chạy song song `Deps.Touch` như cũ: đó là đường dự phòng khi thiếu quyền, và là cách duy nhất thấy người đang **điều khiển máy từ xa** (chuột của họ là sự kiện phần mềm).
    - Thay `eng.PauseTouched()` bằng `eng.PauseTouchedBy(by string)`; `Progress.PausedBy` giữ `"touch"`, thêm trường `TouchBy` (`mouse|button|scroll|key|esc|lost`) để UI cũ không vỡ. MCP `current.paused` có thêm `touchBy`.
    - `Still` (tự chạy tiếp sau 5 s) phải đếm lại từ **sự kiện vật lý cuối**, kể cả phím: người đang gõ mà chuột đứng yên thì không được chạy tiếp. Thêm `lastPhys atomic.Int64` cho hàm chờ đọc.
    - `esc` → tạm dừng **không** tự chạy tiếp (`SetResumeAt` không gọi); Esc lần hai trong 500 ms → `m.StopWith(StopByEsc)` (hằng mới `"esc"`, thêm nhãn ở lịch sử + i18n).
    - `ErrPhysLost` giữa lượt AI → tạm dừng `touchBy: "lost"`, không tự chạy tiếp, thanh mini ghi "Mất cảm biến chuột / phím". `ErrPhysUnsupported` lúc đầu → chạy như hiện nay + cảnh báo một lần trong `env` của `run_script`.
  - [x] C6. **Nhả tay ngay:** file mới `internal/device/held.go`:
    ```go
    // HeldInput – nhớ nút chuột / phím đang giữ để nhả hết khi nhường hoặc dừng.
    type HeldInput struct { Input; mu sync.Mutex; buttons, keys map[string]bool }
    func (h *HeldInput) ReleaseAll() []string // nhả ngược thứ tự nhấn, trả tên loại đã nhả
    ```
    Bọc ở `exec.go`: `SelfGuard(base)` → `HeldInput` → `TrackingInput`. Nhấn lên một nút không còn giữ thì bỏ qua (để `defer up` có sẵn trong `StepHold` vô hại sau `ReleaseAll`). `ReleaseAll` đi thẳng xuống `Input` gốc, không qua chốt nào của 68–70: **nhả không bao giờ bị chặn**.
    - Gọi khi: nhường, bấm Tạm dừng, dừng (F8 / góc / AI), engine panic (`defer` ở `exec`).
    - `StepHold`: thay `Sleep(HoldMs)` bằng vòng 50 ms có kiểm `gate.paused()`; bị tạm dừng thì nhả, chờ `gate.wait`, đưa chuột về điểm cũ, nhấn lại phần thời gian còn lại.
    - Kéo thả (`drag`, `StepPath`) và tổ hợp phím (`pressKeys`) bị ngắt giữa chừng thì **không làm tiếp được** (đã thả ở chỗ dở) → node lỗi mã mới `interrupted`, đi cổng fail. Thêm `ErrInterrupted` ở `model/flow.go`, `errCode`, `topic=debug`.
  - [x] C7. **Chuột bị dời giữa lúc đưa tới và lúc bấm:** ngay trước `Toggle(down)` / `Click` (chỗ `moveSettle`), lượt AI so `Location()` với điểm vừa đặt; lệch > `engineMoveTol` → không bấm, coi như nhường. Đây là khe hở người dùng dễ dính nhất (chuột đang đi thì họ chạm tay).
  - [x] C8. **UI:** `flow/runState.ts` `runTitle` thêm câu theo `touchBy` ("Bạn đang gõ phím – AI chờ, tự chạy tiếp sau 4 s"); i18n vi + en.
    - Sửa luôn chỗ dễ nhầm ở `MiniBar.tsx`: muốn bấm Tạm dừng thì phải dời chuột, dời chuột làm AI nhường trước, nút lúc đó đã đổi thành ▶ nên bấm vào lại **chạy tiếp**. Khi `pausedBy === 'touch'` hiện hai nút: *Giữ dừng* (App method mới `HoldPause`, bỏ hẹn chạy tiếp) và *Chạy tiếp*.
    - Bấm vào chính cửa sổ Ghosthand không tính là nhường thêm lần nữa (lọc theo `self_owner_at`, làm ở phía Go sau khi nhận sự kiện, không làm trong callback).
    - Cài đặt → AI: công tắc *Nhường khi tôi bấm phím* (mặc định bật); Cài đặt → Khi chạy: *Nhường cả khi chạy kịch bản của tôi* (mặc định **tắt** – nhiều người vừa chạy vừa dùng máy). Trường mới `MCPSettings.IgnoreKeys bool`, `Settings.TouchUserRuns bool` + `syncPolicy` false.
    - Nếu C1 cho thấy cần Input Monitoring: thêm `perm.InputMonitoring` (`Privacy_ListenEvent`, `CGRequestListenEventAccess`), nêu ở Cài đặt → Quyền là *tuỳ chọn, thiếu thì chỉ nhận ra khi chuột dời*.
  - [x] C9. **Test:** `handover_test.go` với `Physical` giả bơm sự kiện: phím → tạm dừng < 100 ms; phím liên tục 7 s → không chạy tiếp; Esc → không hẹn; Esc đôi → `stopped/esc`; mất cảm biến → tạm dừng. `held_test.go` với `devicetest`: tạm dừng giữa `hold` → thấy up trước khi chờ; giữa drag → up + `interrupted`; dừng khi đang giữ Shift → Shift nhả. Test chạy với `-race`.
  - **Khác plan khi làm:**
    - Đo dời chuột bằng **độ dời của từng sự kiện** (DX, DY), không bằng toạ độ: con trỏ đang được engine đưa đi nên toạ độ gồm cả phần của engine.
    - Bấm nút *Tạm dừng* (không phải chạm máy) giữa lúc kéo / vẽ: giữ nút chờ như trước, không thả – thả giữa chừng mới là hỏng việc. Chỉ chạm máy mới ra `interrupted`. *Giữ chuột* thì cả hai đều nhả rồi nhấn lại phần còn thiếu.
    - Rung nhẹ (≤ 6 px): cảm biến quyết, phần so vị trí chuột chỉ xét khi không có sự kiện vật lý nào trong 250 ms (điều khiển từ xa, thiếu quyền).
    - `Settings.TouchUserRuns` → `OverlaySettings.YieldUser` (Cài đặt → Khi chạy → Màn hình), dùng lại đường lưu có sẵn.
    - Không thêm quyền Input Monitoring vào danh sách quyền: thiếu cảm biến thì `run_script` / `check_permissions` cảnh báo `noTouchSensor`.
  - **Đã chốt** (2026-12-27, theo đề xuất): (a) Esc làm phím tạm dừng ở lượt AI – *đề xuất có*, chỉ lượt AI, Esc do kịch bản tự bấm không tính. (b) Nhường khi chạy kịch bản của mình – *đề xuất tắt mặc định*. (c) Quyết định cũ "đụng chuột tự chạy tiếp sau 5 s" – *giữ*, áp cho cả phím.
  - Chuẩn bị cho MCP: không tool mới; `current.paused.touchBy` + mã `interrupted` ghi vào `debugTips` (sửa câu "Người dùng cầm chuột…" thành "chạm chuột / phím…", không dài thêm).
  - Kiểm tra tay: AI đang gõ dài → bấm một phím → dừng ngay, chữ không chen; AI đang giữ chuột 5 s → chạm phím → nút nhả thật (thử trên thanh trượt); Esc đôi dừng hẳn; điều khiển từ xa dời chuột vẫn nhường; chạy 10 phút không có lần nhường nhầm; Windows 125 %.
  - Xong khi: C1–C7 + C9 xong, và chạy bộ mẫu thật (`TestRealSamples`) không có lần nhường nhầm nào do chính engine gây ra.
