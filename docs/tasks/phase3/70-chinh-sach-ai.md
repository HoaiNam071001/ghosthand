# 70. Chính sách AI – app cấm, app riêng tư, thao tác phải duyệt

- [x] **70. Chính sách AI** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – người dùng khai một lần: AI không được đụng app nào, không được **nhìn** app nào, việc gì phải hỏi. App tự nhận ra cú bấm hậu quả lớn (Gửi, Thanh toán, Xoá) và đưa thẻ duyệt.
  - **Vì sao:** công tắc AI 4 mức chỉ quyết *cả lượt*. Ở mức *Tự chạy*, `script.DangerOps` hỏi theo **loại node** (xoá file, buộc thoát, chạy lệnh…) nên `click` vào nút "Thanh toán" chạy thẳng.
  - **DeskDive làm:** luật Cấm > Phải duyệt > Cho qua, áp ngay trước mỗi thao tác; bấm thì xét app dưới con trỏ, kéo xét hai đầu, phím xét app đang trước; app có luật mà không đọc được danh tính thì chặn; duyệt xong còn so lại màn hình rồi mới bấm.
  - **Cần trước:** [67](67-nhuong-quyen-that.md) (biết cú bấm duyệt là của người thật), [69](69-kiem-tra-dich.md) (`HitTarget`, `FrontTarget`).
  - **Thứ tự:** C1–C2 (luật + chặn) → C3 (không cho nhìn) → C4–C5 (nhận ra rủi ro + thẻ duyệt) → C6 (từng bước / chạy khô) → C7–C8.
  - [x] C1. **Luật thuần** gói mới `internal/policy` (không import `device`, `engine`):
    ```go
    type Rules struct {
        DenyApps  []string `json:"denyApps,omitempty"`  // AI không bấm / gõ / mở
        OnlyApps  []string `json:"onlyApps,omitempty"`  // khác rỗng = chỉ được các app này
        HideApps  []string `json:"hideApps,omitempty"`  // AI không được nhìn (ảnh, OCR, cây phần tử)
        DenyHosts []string `json:"denyHosts,omitempty"` // trang web cấm; "bank.vn" gồm cả *.bank.vn
        OnlyHosts []string `json:"onlyHosts,omitempty"`
        Deny, Ask []Class  `json:"…"`
    }
    type Class string // click drag scroll key text hold window open url shell file clipboard mcp
    type Action struct { Class Class; Apps []AppID; Host string; Risk risk.Level; Label string }
    type Verdict struct { Do Do; Rule string } // Allow | Ask | Deny, kèm luật nào quyết
    func (r Rules) Decide(a Action) Verdict
    ```
    - So app: macOS theo `AppID` (bundle id) đúng từng chữ, chấp nhận nhập tên app rồi UI đổi ra bundle id; Windows theo tên file exe không phân biệt hoa thường. Không so theo tiêu đề (tiêu đề do trang web đặt được).
    - Có `DenyApps` / `OnlyApps` mà không biết app đích → Deny. Không có luật nào → Allow, không tốn lần dò nào.
    - Bảng node → `Class` đặt ở `internal/policy/classify.go`, test bắt buộc **mọi** loại trong `model.StepTypes` có mặt (loại mới mà quên khai thì test đỏ).
  - [x] C2. **Chặn ở engine:** `engine.Options.Guard func(ctx, policy.Action) error` (nil = lượt người dùng / hẹn giờ – không áp). Gọi: đầu `runStep` cho node không dùng chuột (`open`, `app`, `window`, `shell`, `file`, `http`, `mcpTool`); và trong `beforePress` (69 C4) cho chuột, `checkEntry` (68 C4) cho phím.
    - Kéo thả xét cả app ở điểm đầu và điểm cuối. Phím xét `FrontTarget`.
    - `open` URL / node web: lấy host sau khi thay biến; node web so host của **trang đang mở** lúc bấm, không phải URL lúc đầu (trang có thể chuyển hướng). Trình duyệt thường: host đọc được từ ô địa chỉ qua `internal/browser` thì so, không đọc được mà có `OnlyHosts` → Deny.
    - Lỗi mã mới `policy_denied`, `detail: {rule, app|host}`, thông điệp nói rõ luật ở đâu để người dùng sửa, và "đừng thử cách khác" để AI không đi vòng.
    - Node con (`Gọi kịch bản`), `mcpTool`, `shell` mở app hộ: shell không kiểm được bên trong lệnh → khi có `DenyApps` / `OnlyApps`, `shell` tự lên mức Ask. Nói rõ giới hạn này trong UI.
  - [x] C3. **Không cho nhìn** (`HideApps`): một điểm chặn chung `internal/app/aiview.go` bọc `mcpBackend.Capture`, `ReadText`, `Elements`, `FindImage`, `Windows` và ảnh lúc node của lượt AI.
    - macOS: đưa cửa sổ của app ẩn vào `excludingWindows` sẵn có trong `capture_clean` (ScreenCaptureKit vẽ phần phía sau). Windows: tô đen khung cửa sổ **phần nhìn thấy** theo thứ tự chồng (hàm `device.Redact` của 68 C7).
    - Xin đích danh app ẩn (`describe_screen window=…`, `elements app=…`) → `policy_denied`. `list_windows` vẫn liệt kê nhưng tiêu đề = "(ẩn)": AI cần biết có cửa sổ che chỗ đó.
    - `read_web_outline`, `TabShot`: host thuộc `DenyHosts` → từ chối.
    - Gói báo lỗi và lịch sử của lượt AI dùng ảnh đã che (che lúc chụp, không che lúc xuất).
  - [x] C4. **Nhận ra rủi ro** gói mới `internal/risk` (thuần):
    ```go
    type Level int // Routine | High
    func Label(s string) (Level, string)          // nhãn nút → mức + từ khớp
    func Keys(mods []string, key, os string) Level
    ```
    - Từ (so theo **từ nguyên**, bỏ dấu + chữ thường qua `textop` sẵn có, có danh sách loại trừ): *xoá, huỷ đơn, gỡ cài đặt, đặt lại, định dạng, gửi, đăng, chia sẻ công khai, thanh toán, mua, đặt hàng, đặt mua, chuyển khoản, chuyển tiền, rút tiền, nạp tiền, ký, duyệt, phê duyệt, xác nhận giao dịch, đăng xuất, khoá tài khoản* / *delete, remove, erase, uninstall, reset, format, send, submit, post, publish, pay, buy, purchase, order, checkout, transfer, withdraw, sign, approve, confirm payment, log out, deactivate*.
    - Bỏ dấu gây nhầm: "gửi" ↔ "gui", "đăng" (đăng nhập / đăng ký) ↔ "đăng bài", "mua" ↔ "mùa", "ký" ↔ "kỳ". → So **có dấu** trước; bản không dấu chỉ dùng khi nhãn không có dấu nào; loại trừ `đăng nhập`, `đăng ký`, `gửi lại mã`, `send feedback`… Test bảng ≥ 60 nhãn, lấy từ các mẫu trong `internal/samples` để đo báo nhầm.
    - Nhãn lấy theo thứ tự: tên phần tử ở điểm bấm (`element.At`) → chữ mà node tìm đã khớp (`findText`, selector) → OCR vùng 160×48 quanh điểm bấm. Cả ba không có → `Routine` + `output.risk: "unknown"`.
    - Phím: Cmd/Ctrl+Enter, Cmd/Ctrl+Delete, Shift+Delete, Alt+F4, Cmd+Q → High. Enter đơn → High chỉ khi phần tử focus nằm trong app nhắn tin / form mà node trước là gõ chữ? **Không làm** ở bản đầu: nhầm quá nhiều; ghi là giới hạn đã biết.
    - Chữ gõ qua terminal: app đích là Terminal / iTerm / PowerShell / cmd và chữ có xuống dòng → High.
    - Gõ `{{secret.x}}` vào ô thường ở lượt AI (68 C4) → High.
  - [x] C5. **Thẻ duyệt đáng tin:** `Options.Approve func(ctx, Approval) error`, phía app ở `internal/app/approveapi.go` (event `ai:approve`, method `AnswerApprove(id, answer)`), dùng lại hàng chờ của `aiGate`.
    ```go
    type Approval struct { ID, Script, Ref, What, Label, App, Window string; Chars int; Shot string; Remember bool }
    ```
    - Hiện trên thanh mini (`askBar`), **không** gọi `showMain` (cửa sổ to che mất app đích). Nội dung: "Bấm **Thanh toán** trong *Shopee – Chrome*", ảnh cắt 320×120 quanh điểm bấm. Chữ sắp gõ chỉ hiện **số ký tự**, có nút *Xem*; ký tự vô hình / đảo chiều in ra dạng `\u202e`.
    - Nút: *Cho lần này* / *Luôn cho ở kịch bản này* / *Không*. "Luôn" gắn `runHash` + `Ref` + nhãn (hết khi đóng app, như 56 A1). `run_step` không có "Luôn".
    - Chống bấm nhầm và tự bấm: nút sáng sau 400 ms; phía Go chỉ nhận câu trả lời khi có `PhysButton` / `PhysKey` từ cảm biến 67 trong 1 s trước đó. AI không thể tự duyệt: `SelfGuardInput` đã chặn bấm vào cửa sổ app, đây là lớp thứ hai. Không có cảm biến (thiếu quyền) → chỉ dựa `SelfGuardInput`.
    - Sau khi duyệt: chụp lại vùng 160×120 quanh điểm bấm, so `vision.DiffPercent` với ảnh trong thẻ + chạy lại `compareTarget`; khác quá 5 % → `target_changed`, không bấm. Người dùng bấm nút trên thanh mini nên app đích mất focus → `ws.Focus` trả lại trước khi so.
    - 90 s không trả lời → từ chối, mã `approval_timeout`. Không có người ngồi máy là việc bình thường ở mức *Tự chạy*.
    - `DangerOps` giữ nguyên (hỏi trước lượt chạy); C5 hỏi **lúc sắp bấm** cho thứ chỉ biết khi chạy. Node đã nằm trong `DangerOps` được đồng ý thì không hỏi lần hai.
  - [x] C6. **Từng bước / chạy khô cho lượt AI:** thanh mini, chip mức AI thêm *Từng bước*: mọi thao tác đều qua C5. Dùng `StepMode` sẵn có của engine, mở cho `SourceAI`. `run_script dryRun` = `simulate_script` + kiểm đích thật (tìm ảnh / phần tử trên màn hình đang có, vẽ chỗ **sẽ** bấm bằng lớp vẽ của [73](73-che-do-huong-dan.md)) mà không bấm. Chỉ làm sau 73.
  - [x] C7. **Lưu + UI:** `Settings.AIPolicy policy.Rules` ở file mới `internal/store/aipolicy.go`; `syncPolicy` = **không đồng bộ** (cùng nhóm quyền AI). MCP không có tool đọc / sửa luật; `get_preferences` chỉ báo `policy: true`.
    - `components/settings/AiPolicySettings.tsx`: ba danh sách app (chọn từ app đang chạy / đã cài, có icon), danh sách trang, bảng loại thao tác × (Cho / Hỏi / Cấm), công tắc *Hỏi khi AI sắp bấm nút hậu quả lớn*. Gợi ý một chạm: *Ẩn app riêng tư* (điền trình quản lý mật khẩu + Tin nhắn nếu thấy đã cài).
    - Luật chỉ siết từ phía người dùng; đổi luật khi AI đang chạy → áp ngay ở thao tác kế.
  - [x] C8. **Test:** `Decide` theo bảng (Cấm thắng Cho, thiếu danh tính, kéo hai đầu, host con); engine: nút "Thanh toán" → gọi Approve trước khi có sự kiện nhấn, từ chối → không nhấn, duyệt rồi ảnh đổi → không nhấn; câu trả lời không kèm sự kiện vật lý bị bỏ; app ẩn không lọt vào ảnh lẫn chữ (so pixel vùng che); nhả phím không bao giờ qua `Guard`.
  - **Đã làm khác với bản kế hoạch trên** (2026-12-27):
    - Luật app lưu cả bundle id lẫn tên (`policy.App`), app gõ tay thì Go tra bundle id lúc lưu. `HideApps` kéo theo cấm thao tác: không cho nhìn mà vẫn bấm được là bấm mò.
    - Không có `Options.Guard`: engine giữ `Options.Policy` và tự xét, vì app đích / trang / nhãn nút chỉ biết sát lúc nhấn (`policypress.go`); node không dùng chuột xét ở `policystep.go`.
    - Thẻ duyệt đi chung đường *Hỏi người dùng* (`AskQuestion.Kind = approve`), không thêm event / API riêng. `Luôn cho` nhớ theo nội dung kịch bản + node + luật + app + trang + nhãn, tới khi đóng app.
    - Che app ẩn: macOS 14+ bỏ cửa sổ khỏi ảnh, máy khác tô đen phần nhìn thấy (`internal/aiview`).
  - **Giới hạn đã biết:** nút chỉ có hình thì không nhận ra; Enter đơn không hỏi; menu ngữ cảnh có thể đóng khi app đích mất focus lúc duyệt (→ `target_changed`, không bấm nhầm); duyệt từ xa qua phần mềm điều khiển máy không được nhận; thông báo hệ thống của app ẩn không che; lệnh shell không xem được bên trong nên chỉ có thể hỏi.
  - **Người dùng đã chốt (2026-12-27, theo đề xuất):** (a) Ở mức *Tự chạy*, thao tác High vẫn hỏi – *đề xuất có, bật sẵn* (cùng tinh thần "thao tác nguy hiểm vẫn hỏi" đang có), tắt được bằng công tắc C7. Bạn đang để mức *Tự chạy* nên sẽ thấy thẻ này. (b) Áp luật cho cả hẹn giờ / CLI – *đề xuất không*. (c) Giới hạn: nhãn đọc sai hoặc nút chỉ có icon thì không nhận ra; đây là lưới đỡ, không phải tường.
  - Chuẩn bị cho MCP: mã `policy_denied`, `approval_timeout`, trạng thái `current.doing = "approving"`; primer rút câu "App có thể chỉ cho soạn…" để chèn "`policy_denied` = người dùng cấm, đừng đi vòng".
  - Kiểm tra tay: cấm app Ghi chú → AI `open`, bấm Dock, Cmd+Tab rồi gõ đều bị chặn; ẩn 1Password → `screenshot` không thấy, `describe_screen` không có chữ; AI bấm Gửi trên Messenger → thẻ hiện, bấm *Cho lần này* thì gửi đúng một lần; kéo cửa sổ đi khi thẻ đang mở → không bấm nhầm.
  - Xong khi: C1–C5, C7, C8 xong. C6 sau 73.
  - **C6 làm khác plan (2026-12-27):** *Từng bước* là công tắc ở *Giới hạn AI* (đặt mọi loại thao tác chưa cấm thành *Hỏi*), không phải mức thứ sáu trên thanh mini và không dùng `StepMode` – thẻ duyệt đã dừng đúng trước mỗi việc, thêm mức nữa thì thanh mini không đủ chỗ. Chạy khô có nhìn màn hình là `simulate_script look=true` (`engine/simlook.go`), không thêm `run_script dryRun` vì hai tool cùng một việc; AI không được phép nhìn màn hình thì `look` bị từ chối; tìm bằng AI vision và toạ độ theo cửa sổ báo "chưa biết". Số thứ tự hiện 12 giây rồi tự mất, có lượt đang chạy thì không vẽ.
