# 68. Ô mật khẩu – AI không gõ, người tự nhập

- [x] **68. Ô mật khẩu** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – trước khi gõ, app biết ô đang nhận phím có phải ô mật khẩu không; phải thì lượt AI dừng lại và **nhờ người dùng tự nhập**, ảnh gửi cho AI không có phần đó.
  - **Vì sao:** hiện chỉ có câu nhắc trong `debugTips` ("KHÔNG cho node tự điền mật khẩu"). AI quên, hoặc con trỏ nhảy sang ô mật khẩu giữa lúc gõ, thì chữ vẫn vào ô đó. `element.subroleRoles["AXSecureTextField"]` còn đổi vai trò thành `textbox`, nên cây phần tử không cho AI biết đó là ô mật khẩu.
  - **DeskDive làm:** hỏi hệ điều hành ở **mỗi lần gõ**, ba kết quả rõ / được bảo vệ / không biết; đã biết là ô mật khẩu thì nhớ tới khi có lần đọc mới nói khác (hết giờ đọc không được coi là "an toàn"); nhả phím không bao giờ bị chặn.
  - **Thứ tự:** C1 → C2 → C3 → C4 (chặn được) → C5 (bàn giao) → C6–C7 (ảnh, cây phần tử).
  - [x] C1. **Đo trước:** thời gian một lần dò trên 5 app (Safari, Chrome, app Electron, Cài đặt hệ thống, Terminal) – ghi p50 / p95 vào đây. p95 < 3 ms → dò mỗi ký tự; chậm hơn → dò tối đa mỗi 100 ms và ngay khi cửa sổ trước đổi.
    - Đã đo (2026-12-27, macOS, hộp mật khẩu hệ thống đang focus): p50 0,13 ms, p95 0,24 ms → dò mỗi ký tự. Còn đo Safari, Chrome, Electron, Cài đặt hệ thống, Terminal: đưa app ra trước rồi `GHOSTHAND_REAL=1 go test ./internal/device -run TestRealEntryProbe -v`.
  - [x] C2. **Kiểu chung** `internal/device/entry.go`:
    ```go
    type EntryState int
    const (EntryUnknown EntryState = iota; EntryClear; EntryProtected)
    type Entry struct { State EntryState; App string; PID int; WindowID uint32 } // không mang nhãn / nội dung ô
    type EntryProbe func() Entry

    // EntryMemory – nhớ cửa sổ đang có ô mật khẩu. Unknown không xoá được Protected; chỉ Clear đọc sau mới xoá.
    type EntryMemory struct{ … }
    func (m *EntryMemory) Resolve(e Entry) Entry
    ```
    Test bảng cho `EntryMemory`: Protected → Unknown = vẫn Protected; Protected → Clear = Clear; đổi cửa sổ = xét lại từ đầu; quay lại cửa sổ cũ = vẫn nhớ.
  - [x] C3. **Đọc từ hệ điều hành:**
    - macOS `entry_darwin.go`: `AXUIElementCreateSystemWide` → `kAXFocusedUIElementAttribute` → `kAXSubroleAttribute == kAXSecureTextFieldSubrole`; đặt `AXUIElementSetMessagingTimeout(el, 0.15)` để app treo không kéo cả lần chạy. Kèm `IsSecureEventInputEnabled()` (Carbon).
    - Hai nguồn mâu thuẫn: Secure Input **bật** mà ô đang focus đọc được rõ là ô thường – hay gặp khi Terminal bật *Secure Keyboard Entry* hoặc trình quản lý mật khẩu quên tắt. Chọn: AX trả lời rõ thì theo AX; AX không trả lời + Secure Input bật → Protected; AX không trả lời + tắt → Unknown.
    - Chrome / Electron chỉ dựng cây khi được bật truy cập: gọi `ax_enable` có sẵn một lần cho pid trước khi dò; vẫn không đọc được thì dựa vào Secure Input (Chrome bật nó ở ô mật khẩu – kiểm lại ở C1).
    - Windows `entry_windows.go`: dùng `onCOM` + `vcall` có sẵn: `IUIAutomation::GetFocusedElement` → `GetCurrentPropertyValueEx(UIA_IsPasswordPropertyId = 30019, ignoreDefault = TRUE)`; giá trị trả về là đối tượng *NotSupported* (so bằng `CheckNotSupported`) → Unknown, không phải Clear. Đọc phần tử focus lần nữa sau khi đọc thuộc tính, khác nhau → Unknown.
  - [x] C4. **Chặn khi gõ:** file mới `internal/engine/entryguard.go`:
    ```go
    // checkEntry – trước mỗi ký tự / phím in được / dán. Trả lỗi protected_entry nếu ô đang nhận phím là ô mật khẩu.
    func (e *Engine) checkEntry(ctx context.Context, what entryUse) error // entryText | entryPaste | entryKey
    ```
    Gọi ở `typing.go` (`typeKeys` từng ký tự, `pasteText` ngay trước Cmd/Ctrl+V, `runningIME`) và `keys.go` (`pressKeys` chỉ với phím in được; Tab, Enter, Esc, mũi tên, phím tắt có Cmd / Ctrl vẫn cho qua). Truyền qua `engine.Options.Entry` (nil = không kiểm) từ `session.Deps.EntryProbe`; bản giả ở `device/devicetest`.
    - `protected_entry`: mã mới ở `model/flow.go` + `errCode`; `detail`: `{app, window, typed: <số ký tự đã gõ>}` – **không** kèm chữ định gõ.
    - Luật theo nguồn chạy:

      | Nguồn | Chữ thường vào ô mật khẩu | `{{secret.x}}` vào ô mật khẩu |
      |---|---|---|
      | Người dùng bấm Chạy, hẹn giờ, CLI, API | Cho (như hiện nay) | Cho |
      | AI chạy kịch bản đã lưu | Chặn → bàn giao | Cho nếu ô `text` chỉ gồm đúng một `{{secret.x}}` và người dùng đã đồng ý cho kịch bản này |
      | AI `run_step` / kịch bản tạm | Chặn → bàn giao | Chặn → bàn giao |

      `Unknown` thì cho gõ nhưng ghi `output.entry = "unknown"`: chặn luôn sẽ làm hỏng app vẽ tay / game, là phần lớn việc Ghosthand đang làm.
    - Kịch bản có `{{secret}}` vào ô thường ở lượt AI: `secrets.Refs` có sẵn cho biết node dùng bí mật; đây là đường AI có thể làm lộ (gõ vào ô chat rồi chụp màn hình) → lượt AI + ô `Clear` + chữ có bí mật: thêm vào danh sách phải duyệt ở [70 C4](70-chinh-sach-ai.md).
  - [x] C5. **Bàn giao:** gặp `protected_entry` ở lượt AI thì engine tự hỏi qua `Options.Ask` (đường của node Hỏi người dùng, 56 D1): "**AI đang tới ô mật khẩu ở <app>.** Bạn tự nhập rồi bấm *Xong*." Hai nút *Xong* / *Bỏ qua*.
    - Trong lúc chờ: trạng thái mới `session.DoingHandoff`; cảm biến 67 **không** tính phím của người dùng là "nhường" (họ đang làm đúng việc được nhờ); `screenshot` / `describe_screen` trả lỗi "người dùng đang nhập mật khẩu".
    - *Xong* → node coi như thành công, `output: {handedOff: true}`, chạy tiếp node sau. *Bỏ qua* / hết 5 phút → lỗi `protected_entry`, đi cổng fail.
    - Thanh mini lấy focus khi hiện thẻ → phải trả focus về cửa sổ có ô mật khẩu (`ws.Focus` như `stageRun`), nếu không người dùng gõ vào Ghosthand. `AskCard` không có ô nhập ở chế độ này, `autoFocus` tắt.
    - Lượt không có người (hẹn giờ) không vào nhánh này vì bảng C4 cho qua.
  - [x] C6. **Cây phần tử:** thêm `Secret bool` vào `element.Node` (giống `web/outline.go` đã có). macOS đọc subrole có sẵn trong `ax_walk_el`; Windows thêm 30019 vào cache request ở `uiaInit`. `Secret` thì `Value` = "" ngay ở tầng `device`, dòng in ra có đuôi `(mật khẩu)`; `elementRead` trên ô đó → `protected_entry`. Trên macOS hệ thống vốn trả dấu chấm thay vì mật khẩu, nên phần này chủ yếu để AI **biết** đó là ô mật khẩu.
  - [x] C7. **Ảnh:** `Capture` của `mcpBackend` và ảnh lúc node (`engine/shots.go`): đang Protected → tô đen khung ô (`Box` của phần tử focus, nới 4 px); không biết khung → tô cả cửa sổ. Làm ở một hàm chung `device.Redact(img, area, boxes)`; `describe_screen` OCR trên ảnh đã tô. Kết quả tool có `hidden: ["ô mật khẩu"]` để AI không tưởng là lỗi.
    - Kết quả C1 (2026-12-27, đo trong chính app; tiến trình test không có quyền Accessibility nên đo ở đó là sai):

      | App | p50 | p95 | Đọc ra |
      |---|---|---|---|
      | Finder | 1,8 ms | 8 ms | ô thường |
      | Cài đặt hệ thống | 1,5 ms | 8,7 ms | ô thường |
      | Terminal | 1,6 ms | 5–8 ms | ô thường |
      | Safari | 2,9 ms | 11 ms | ô thường |
      | VS Code (Electron) | 1,4 ms | 7–8 ms | không rõ |
      | Chrome, ô mật khẩu | 1,4 ms | 6–10 ms | ô mật khẩu |
      | Chrome vừa mở, ô thường | 0,9 ms | 4–9 ms | không rõ |

      p95 quá 3 ms nhưng **vẫn dò mỗi ký tự**: trung bình dưới 3 ms một ký tự, còn dò thưa 100 ms có thể để lọt vài ký tự vào ô mật khẩu.
    - Kết quả C8 trên Chrome thật: AI gõ "abc123" lúc đang đứng ở ô mật khẩu → trang nhận 0 ký tự, thẻ *AI đang nhờ bạn* hiện ra; bấm *Xong* → `handedOff: true`.
  - [x] C8. **Test:** engine với probe giả: ô đổi sang mật khẩu ở ký tự thứ 4 của 10 → đúng 3 ký tự ra bàn phím, lỗi `typed: 3`; dán → không có Cmd+V; Tab / Enter vẫn đi; nhả Shift vẫn đi; bảng nguồn chạy ở C4; bàn giao Xong / Bỏ qua / hết giờ. Test đọc thật: trang `internal/samples` có `<input type=password>` mở bằng Chrome, chạy với `GHOSTHAND_REAL=1`.
  - **Đã làm khác bản thiết kế:** (1) `detail` chỉ có `{app, typed}`, bỏ tên cửa sổ (tiêu đề có thể chứa thông tin riêng, AI không cần). (2) Mức *Tự chạy* không hỏi ai nên không tính là "đã đồng ý": `{{secret.x}}` vào ô mật khẩu vẫn bàn giao – xem lại cùng 70 C4. (3) Chặn thêm ba đường không qua gõ phím: phím tắt dán (Cmd / Ctrl+V), `elementAction setValue`, `webType` chạy nền; `webKey` chạy nền chưa chặn. (4) `Redact` nằm ở `internal/vision` cạnh `DrawMarks`. (5) Thẻ nhờ nhập không lấy focus ngay từ đầu; bấm xong mới đưa cửa sổ cũ lên lại. (6) Windows: không cần `CheckNotSupported`, giá trị không phải bool là không biết.
  - **Đã chốt 2026-12-27 (theo đề xuất):** (a) AI chạy kịch bản đã lưu được gõ `{{secret.x}}` vào ô mật khẩu sau khi bạn đồng ý – *đề xuất có*, vì AI không thấy giá trị và nếu cấm hẳn thì kịch bản đăng nhập app desktop không chạy qua AI được. (b) `Unknown` cho qua – *đề xuất có*.
  - Chuẩn bị cho MCP: không tool mới. `debugTips` thay câu dài về mật khẩu bằng một câu ngắn "gặp `protected_entry` = app đang nhờ người dùng nhập; gọi `wait_run`". Thêm một đoạn vào Hướng dẫn (chương về biến / bí mật): AI làm gì khi gặp ô mật khẩu.
  - Kiểm tra tay: AI chạy `type` vào ô mật khẩu ở Safari, Chrome, app Electron, hộp Đăng nhập Windows → không ký tự nào vào, thẻ hiện, tự nhập, Xong, AI đi tiếp; ảnh AI nhận có ô đen; Terminal bật Secure Keyboard Entry vẫn gõ lệnh được; kịch bản đăng nhập người dùng tự bấm Chạy không đổi gì.
  - Xong khi: C2–C6 + C8 xong ở cả hai hệ, C7 ở macOS + Windows.
