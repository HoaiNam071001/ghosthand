# 69. Kiểm tra đích ngay trước khi bấm / gõ

- [ ] **69. Kiểm tra đích** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – lúc tìm thấy nút thì nhớ nó thuộc **cửa sổ nào**; ngay trước khi nhấn chuột hoặc gõ phím thì hỏi lại hệ điều hành xem chỗ đó còn là cửa sổ ấy không. Khác thì không bấm.
  - **Vì sao:** giữa lúc tìm thấy và lúc nhấn có thời gian (chuột đi kiểu người, `moveSettle` 40 ms, `delayAfter`). Thông báo, hộp thoại hay app khác chen lên đúng lúc đó thì cú bấm rơi vào thứ khác. `onlyInWindow` (57) đã có nhưng phải tự bật từng node và chỉ kiểm **một lần ở đầu `runStep`**, chưa kiểm ngay lúc nhấn.
  - **Quan hệ với 66:** 66 C4 (bấm theo cửa sổ) và C5 (trả cửa sổ trúng thật) dùng chung `HitTarget` ở đây. Làm 66 C1–C3 trước; làm 69 C1 rồi quay lại 66 C4–C5 thì khỏi viết hai lần.
  - **Thứ tự:** C1 → C2 → C3 → C4 → C5 (gõ phím) → C6 (Windows quyền cao) → C7 (tên mơ hồ).
  - [x] C1. **Hỏi hệ điều hành** `internal/device/target.go` + `target_darwin.go` / `target_windows.go`:
    ```go
    // Target – cửa sổ nằm trên cùng ở một điểm. Start (lúc tiến trình bắt đầu) để PID dùng lại không bị nhận nhầm.
    type Target struct {
        WindowID uint32; PID int; Start int64
        App, AppID, Title string; Box model.Rect
        System string // "" | "dock" | "menubar" | "desktop" | "taskbar"
    }
    func HitTarget(x, y int) (Target, error)
    func FrontTarget() (Target, error)
    ```
    - macOS: `CGWindowListCopyWindowInfo(OnScreenOnly, 0)` duyệt từ trên xuống, lấy khung đầu tiên chứa điểm. Bỏ: cửa sổ "ghosthand-border" (và lớp vẽ của 73), alpha 0, layer trong suốt với chuột của hệ thống. `self_owner_at` ở `selfguard_darwin.go` đã làm gần đúng việc này → tách phần duyệt danh sách ra dùng chung, đừng viết bản thứ hai. Layer Dock = 20, thanh menu = 24 / 25 → điền `System`. Thời điểm bắt đầu: `proc_pidinfo(PROC_PIDTBSDINFO).pbi_start_tvsec`.
    - Windows: `WindowFromPoint` → `GetAncestor(GA_ROOT)`; `Shell_TrayWnd` → `taskbar`, `Progman` / `WorkerW` → `desktop`; `GetProcessTimes` cho `Start`. Toạ độ phải là pixel vật lý (app đã khai DPI-aware – kiểm ở 125 %).
  - [x] C2. **So sánh** (thuần, có test) `internal/engine/target.go`:
    ```go
    type targetVerdict int // same | moved | changed | unknown
    func compareTarget(pinned, now device.Target) targetVerdict
    ```
    Cùng `WindowID + PID + Start` → `same`; cùng cửa sổ nhưng khung dời → `moved`; khác cửa sổ → `changed`, trừ khi là con / popup của cùng PID (menu xổ, hộp chọn) → `same`; đọc lỗi → `unknown`. `System` khác "" **được phép**, chỉ cần không đổi so với lúc ghim (Dock vẫn bấm được, khác DeskDive).
  - [x] C3. **Ghim ở đâu:**
    - Node tìm (`waitImage`, `clickImage`, `findAll`, `element*`): ngay khi có kết quả, `HitTarget(tâm kết quả)` → lưu `output.window = {app, title}` + bản đầy đủ trong bộ nhớ engine theo `NodeID` (`e.pins map[string]device.Target`, **không** ghi vào lịch sử). Node chuột lấy điểm từ `{{nX.output…}}` / `imageSource: node` → dùng ghim của nX.
    - `click` theo toạ độ cứng: ghim ngay **trước khi bắt đầu di chuột**; bắt được trường hợp cửa sổ chen lên trong lúc chuột đang đi.
    - Có `onlyInWindow` → dùng luôn cửa sổ đã khớp ở `guardWindow` làm ghim.
    - `resume_run` / `run_step`: ghim không qua được lần chạy khác → `output.window` trong Seed chỉ dùng so app + tiêu đề.
  - [x] C4. **Kiểm ngay trước khi nhấn:** một hàm `e.beforePress(ctx, x, y, pin) error` gọi ở **mọi** chỗ nhấn xuống: `click`, `pointAt` + `StepHold`, `StepDouble`, đầu `drag` / `StepPath`, `wheel`. Đặt sau `moveSettle`, sát `Toggle(down)`; cùng chỗ với kiểm con trỏ của [67 C7](67-nhuong-quyen-that.md). Không kiểm khi nhả.
    - `changed` → không nhấn, lỗi mã mới `target_changed`, `detail: {expected:{app,title}, got:{app,title}, x, y}`.
    - `moved` với điểm lấy từ node tìm → cộng độ dời của khung rồi đi tới điểm mới **một lần**, kiểm lại; vẫn lệch → `target_changed`. Toạ độ cứng thì không tự bù.
    - `unknown` → bấm như cũ + `output.targetCheck: "unavailable"`.
    - Kéo thả: đích thả kiểm bằng app chứ không bằng cửa sổ (kéo file từ Finder sang app khác là hợp lệ).
    - Lượt AI: luôn bật. Lượt người dùng: chỉ kiểm khi node có `onlyInWindow` hoặc bật Cài đặt → Khi chạy → *Kiểm tra cửa sổ trước khi bấm*. Nhiều kịch bản game / bấm liên tục dựa vào việc bấm bất kể cửa sổ nào ở đó.
    - Đo chi phí: `HitTarget` > 5 ms ở p95 thì node bấm lặp (`clicks` > 10) chỉ kiểm nhịp đầu và mỗi 200 ms.
  - [x] C5. **Gõ phím:** `typeText` / `pressKeys` ghim `FrontTarget()` lúc bắt đầu; `typeKeys` kiểm lại mỗi 100 ms (dùng chung nhịp dò với [68 C1](68-o-mat-khau.md) để không hỏi hệ thống hai lần). Cửa sổ trước đổi → dừng gõ, `target_changed` với `typed: N`. Phím tắt tự làm đổi cửa sổ (Cmd+Tab, Cmd+Space, Win) chỉ kiểm trước phím đầu.
    - **Xuống dòng khi gõ:** ở ô chat (Messenger, Zalo, Slack) Enter là **gửi**, nên chữ nhiều dòng gõ từng phím có thể bị gửi đi từng đoạn. Thử trước xem `TypeStr("\n")` hiện ra phím gì ở hai hệ. Lượt AI + chữ có xuống dòng + gõ từng phím: ô của trang web / Electron → Shift+Enter; ô nhiều dòng của app thường → Enter; không rõ loại ô → dán thay vì gõ. Thêm `output.newline` cho biết đã dùng cách nào. Lượt người dùng giữ như cũ.
  - [x] C6. **Windows – cửa sổ chạy quyền quản trị:** app thường không gửi được phím / chuột vào cửa sổ quyền cao hơn, mà `SendInput` vẫn báo thành công. So `TokenIntegrityLevel` của tiến trình đích với của mình (`OpenProcessToken` + `GetTokenInformation`) → lỗi `elevated_target`, `fix`: "Mở Ghosthand bằng *Run as administrator*, hoặc chạy app kia không cần quyền cao". Kiểm cho mọi nguồn chạy: đây là thất bại chắc chắn, không phải suy đoán.
  - [x] C7. **Tên cửa sổ mơ hồ:** `model.RankWindows(ws, query) (best []WindowInfo)` xếp: đúng id > đúng cả tiêu đề > đúng tên app > tiêu đề kết thúc bằng > chứa. Bậc cao nhất có hơn một cửa sổ → lỗi liệt kê ≤ 5 (`app – "tiêu đề" #id`). Dùng ở `mcpsrv` `area()`, `appFor()`. `MatchWindow` của node giữ cách cũ (lấy cửa sổ trên cùng) để kịch bản đang chạy không đổi kết quả; chỉ thêm `detail.ambiguous` khi có nhiều cái khớp. `screenshot window` nhận thêm dạng `#id`.
  - [x] C8. **Test:** `compareTarget` theo bảng (PID dùng lại, popup cùng PID, dời khung, Dock); engine với `HitTarget` giả đổi cửa sổ giữa lúc chuột đang đi → **không** có sự kiện nhấn; cửa sổ dời 50 px → bấm đúng điểm mới; gõ 20 ký tự, cửa sổ đổi ở ký tự 8 → dừng; lượt người dùng không bật → hành vi như cũ (khoá bằng test so chuỗi sự kiện).
  - **Đã làm (2026-12-27), chỗ khác thiết kế:**
    - C1: `target_darwin.go` thay hẳn `selfguard_darwin.go`. Lúc làm thấy **lỗi có sẵn**: Dock của macOS có cửa sổ trong suốt phủ cả màn (layer 20) nên `OwnWindowAt` luôn trả "Dock" → phần chặn AI tự bấm vào cửa sổ Ghosthand không chặn được gì. Giờ chỉ tính là Dock khi điểm nằm ở dải Dock. Đo trên máy thật: `HitTarget` p50 0,35 ms, p95 0,95 ms → kiểm mỗi lần nhấn, không cần giãn nhịp.
    - C2–C4: `engine/target.go` (so sánh, lỗi) + `engine/targetcheck.go` (ghim, kiểm). Kiểm nằm trong `ready()` nên mọi chỗ nhấn đều qua; `click` kiểm thêm một lần trước `focusUnderCursor` để không đưa nhầm cửa sổ chen ngang lên. Không có trạng thái `unknown` riêng: hỏi lỗi thì ghi `targetCheck`.
    - Node tìm được ghim: `waitImage`, `clickImage`. `findAll` / `elementRead` thì ghim lúc bắt đầu di chuột (các mục của findAll có thể ở nhiều cửa sổ). `onlyInWindow` chỉ ghi app → cửa sổ nào của app cũng được.
    - Kéo / vẽ mà cửa sổ dời → báo lỗi (`moved: true`), không dời theo, vì điểm thả không dời theo được. **Không kiểm đích thả:** ảnh kéo của macOS là một cửa sổ riêng nằm ngay dưới chuột, kiểm sẽ báo nhầm.
    - C5: so theo app (PID), không theo cửa sổ – hộp gợi ý của ô nhập cũng là cửa sổ. `pressKeys` không ghim: phím tắt / dãy phím thường cố ý đổi app. Chữ nhiều dòng ở lượt AI: luôn **dán** (không dò loại ô), `output.newline = "paste"`; xuống dòng ở cuối chữ coi là Enter cố ý; node đặt rõ `typeMode: keys` thì giữ nguyên.
    - C6: chỉ kiểm biên dịch, chưa chạy trên Windows.
    - C7: tên app khớp nhiều cửa sổ cũng liệt kê, gửi lại `window: "#id"`. Đọc phần tử thì nhiều cửa sổ của **cùng một app** không tính là mơ hồ. Chưa thêm `detail.ambiguous` cho node Cửa sổ (node chạy thành công không có `detail`).
  - **Đã chốt (2026-12-27):** kiểm tra ở lượt người dùng tự chạy – *đề xuất tắt mặc định*, gợi ý bật ngay trong lỗi khi thấy cú bấm rơi vào app khác.
  - Chuẩn bị cho MCP: mã `target_changed`, `elevated_target` vào `topic=debug` (một dòng mỗi mã, cắt câu cũ tương ứng để giữ ngân sách); output `window` thay cho phần 66 C5.
  - Kiểm tra tay: AI bấm một nút, trong lúc chuột đi thì mở app khác đè lên → không bấm, lỗi nói đúng tên hai app; kéo cửa sổ đi 100 px giữa chờ ảnh và bấm → vẫn trúng nút; bấm icon Dock / thanh menu / khay Windows được; menu xổ xuống bấm được; Task Manager (quyền cao) trên Windows → `elevated_target`; hai cửa sổ Chrome cùng tên → lỗi liệt kê.
  - Xong khi: C1–C5 + C7–C8 xong; C6 thử trên Windows thật.
