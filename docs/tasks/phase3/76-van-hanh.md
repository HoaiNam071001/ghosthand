# 76. Vận hành – tự khám, nối / gỡ app AI, xem lại lượt chạy

- [x] **76. Vận hành** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – một lệnh biết máy đã sẵn sàng chưa và sửa thế nào; một nút nối Ghosthand vào app AI đang cài và gỡ ra sạch; xem lại được AI đã làm gì. Sáu mục độc lập, làm lẻ được.
  - **A. Tự khám**
  - [x] C1. **Gói `internal/doctor`:** gom thứ đang nằm rải (`perm.Check`, `envcheck`, trạng thái API / MCP, OCR, đồng bộ) thành một danh sách:
    ```go
    type Check struct { ID, Name string; State State /* ok|warn|fail|skip */; Msg, Fix string; Ms int64 }
    func Run(ctx context.Context, d Deps) []Check // mỗi mục trần 3 s, chạy song song trừ nhóm đụng màn hình
    ```
    Mục: quyền (cả quyền chỉ có trên giấy: chụp thử 8×8 xem có toàn đen không); cảm biến 67 tạo được không; OCR đọc được chữ mẫu; đọc cây của app đang trước; cổng API + file `api.json`; MCP trả `initialize`; exe trong cấu hình client có còn tồn tại không; phiên bản mới; ổ đĩa còn chỗ; Windows: DPI-aware, chạy quyền admin hay không.
    - Mục chụp / đọc cây chạy **lần lượt**: ScreenCaptureKit gọi song song dễ lỗi (đã gặp khi thử DeskDive).
    - Làm khác plan: chụp thử **cả màn hình** rồi xem lưới 32×32 điểm, vì góc 8×8 đen thật trên nền tối là chuyện thường. Chưa có quyền thì không chụp (macOS sẽ bật hộp thoại). Cảm biến 67 nằm trong mục *Môi trường*. Lời báo không nêu tên app vì AI cũng đọc danh sách này. Mục đồng bộ bỏ: trạng thái đã có ở tab Đồng bộ và `sync_status`.
    - Sửa kèm: cảnh báo *hộp thoại đang mở* gửi cho AI còn lộ tiêu đề cửa sổ của app bị ẩn (70 C3) → đọc cửa sổ qua `eyes`.
  - [x] C2. **Ba lối vào:** `ghosthand doctor [--json]` (qua API local như lệnh `run`; app chưa mở thì chạy phần không cần app và nói rõ; mã thoát 0 / 1), nút *Kiểm tra tất cả* ở Cài đặt → Quyền, và `check_permissions` của MCP trả thêm các mục fail (không thêm tool). Lệnh mới phải vào `cli.IsCommand` + `usage`.
    - Quyền macOS gắn theo app: `doctor` chạy từ Terminal mà tự hỏi quyền sẽ ra quyền **của Terminal** → luôn hỏi qua app.
  - [x] C3. **Tự thử nhìn – tìm – bấm:** `ghosthand self-check` mở một cửa sổ mẫu của chính app có nút ở chỗ ngẫu nhiên, chạy kịch bản *tìm chữ → bấm → chờ chữ đổi*, đóng. Đường thật từ đầu tới cuối, dùng được trên CI Windows. Cần cho riêng lượt này bỏ `SelfGuardInput`; cờ chỉ đặt được trong Go, không lộ qua API.
    - Làm khác plan: engine chạy thẳng bằng thiết bị thật, **không qua session** (session thu cửa sổ về thanh mini trước khi chạy), nên cũng không cần cờ bỏ `SelfGuardInput`: lượt AI vẫn bị chặn như cũ, không có tool MCP nào gọi được lệnh này. Bốn dòng kết quả: mở cửa sổ, nhìn thấy, bấm trúng (nút tự báo đã nhận cú bấm, không chỉ dựa vào chữ), thấy chữ đổi. Xong thì trả chuột và cửa sổ về như cũ.
    - Thử thật 2026-12-27 lộ hai lỗi, đã sửa: danh sách cửa sổ bỏ cửa sổ luôn ở trên cùng / của chính app nên không tìm ra cửa sổ mẫu (→ `device.OwnWindow`); macOS nuốt cú bấm đầu vào cửa sổ chưa active (→ bấm trước một cái vào chỗ trống). Sau sửa: hai lượt liền đủ bốn dòng ✓.
    - CI: job `try` trong *Build Windows* chạy `doctor` + `self-check` trên máy Windows của GitHub, chưa chặn build khi hỏng.
  - **B. Nối / gỡ app AI**
  - [x] C4. **Gói `internal/mcphost`** (tách khỏi `mcpsrv/clients.go`): mỗi app một `Host{ID, Name, Detect(), Path(), Connect(entry), Disconnect(entry), State()}`:

    | App | File | Dạng |
    |---|---|---|
    | Claude Desktop | `claude_desktop_config.json` (đã có) | JSON `mcpServers` |
    | Claude Code | `~/.claude.json` | JSON `mcpServers` |
    | Cursor | `~/.cursor/mcp.json` | JSON `mcpServers` |
    | Codex | `~/.codex/config.toml` | TOML `[mcp_servers.ghosthand]` |
    | Gemini CLI | `~/.gemini/settings.json` | JSON `mcpServers` |
    | OpenCode | `~/.config/opencode/opencode.json` | JSON, khoá khác – kiểm tài liệu |
    | GitHub Copilot CLI | `~/.copilot/mcp-config.json` (theo `COPILOT_HOME`) | JSON `mcpServers` |

    Đường dẫn lấy từ DeskDive 0.5.2 và `ClientConfigs`; tra lại tài liệu từng app lúc làm vì hay đổi.
    - Quy tắc ghi: giữ BOM và quyền file; ghi tạm rồi đổi tên (`store.WriteFileAtomic`; đường dẫn là symlink thì ghi vào đích thật); sao lưu `.ghosthand-bak` lần đầu; JSON hỏng / có comment → **không ghi**, đưa đoạn để dán tay.
    - **Sửa điểm yếu của `AddToClaudeDesktop`:** đang đọc vào `map` rồi ghi lại nên xáo thứ tự khoá của người dùng, và số lớn có thể đổi dạng. Đổi sang chèn / xoá đúng một mục trên văn bản gốc (JSON: tìm vị trí bằng `json.Decoder` + `InputOffset`; TOML: thêm / bỏ đúng một khối).
    - `Connect`: đã có mục `ghosthand` trỏ exe khác → báo "đang trỏ tới …, thay không?", không ghi đè lặng lẽ. `Disconnect`: chỉ xoá mục trỏ tới **chính exe này**; mục người dùng sửa tay để yên.
    - `~/.claude.json` do Claude Code đang chạy ghi liên tục → đọc lại ngay trước khi đổi tên, khác thì làm lại (≤ 3 lần). Nếu có lệnh `claude` thì ưu tiên gọi `claude mcp add / remove`.
    - Làm khác plan: **không gọi `claude mcp add`** – app giao diện không có PATH của terminal và lệnh không cho biết mục cũ trỏ đâu; đọc lại file trước khi thay đã đủ an toàn. OpenCode bản 1 để server ở `mcp.<tên>`, bản 2 ở `mcp.servers.<tên>`: file đã có server thì theo đúng dạng đang dùng, chưa có gì thì không đoán, đưa đoạn dán tay. App chạy từ `.dmg` / thư mục tạm của macOS → từ chối nối. Trỏ lại bản này thì chỉ đổi `command` + `args`, giữ `env` người dùng tự thêm. Bỏ luôn việc dọn mục tên cũ `autoclicker` (đã quá hạn 2026-12-21).
  - [x] C5. **UI + CLI:** Cài đặt → AI → *Kết nối*: danh sách app tìm thấy, chấm trạng thái (chưa nối / đã nối / trỏ sai chỗ), nút *Nối* / *Gỡ*; `ghosthand connect <app>` / `disconnect <app>` / `connect --list`. App dời chỗ (mục trỏ exe không còn) → `doctor` báo, một nút sửa. Xong thì nhắc mở lại app AI đó.
  - **C. Xem lại lượt chạy**
  - [x] C6. **Dòng thời gian của lượt AI** (rẻ, làm trước video): Lịch sử → lượt AI → danh sách mốc: thao tác, `effect` (71), ảnh nhỏ trước / sau vùng bấm có chấm đỏ, lúc nhường / duyệt / bị chặn kèm lý do. Dữ liệu ở `internal/store/runevents.go`, JSONL `{seq, at, kind, node, …}`; mất sự kiện thì ghi dòng `gap` chứ không im lặng. **Không** ghi chữ đã gõ (chỉ số ký tự), phím, tiêu đề của app ẩn (70 C3).
    - Làm khác plan: không gắn vào từng lượt trong Lịch sử mà là **một nhật ký chung theo ngày** (*Lịch sử chạy → AI đã làm*), vì phần lớn việc AI làm là thử từng node, vốn không vào Lịch sử. File ở `ai-log/<ngày>.jsonl` (`internal/store/ailog.go`), giữ 7 ngày, có nút *Xoá*.
    - Ảnh trước / sau lấy từ hai lần chụp mà 71 vốn đã làm, không chụp thêm. Node gõ và bấm vào ô mật khẩu thì không có ảnh; URL chỉ ghi tên miền.
  - [x] C7. **Quay màn hình lượt AI** (tuỳ chọn, mặc định **tắt**): macOS `SCStream` + `AVAssetWriter`; Windows Graphics Capture + Media Foundation (công lớn hơn nhiều → làm macOS trước, Windows để bước riêng). 10 hình / giây, ≤ 1280 px, tự xoá sau 7 ngày, trần 2 GB.
    - Che khi đang ở ô mật khẩu (68) và app ẩn (70): thay khung hình bằng **màu đen**, giữ nguyên thời gian; không rõ có phải ô mật khẩu không thì cũng đen. Nhãn "đang quay" luôn hiện trên thanh mini.
    - Ghi vào `.part.mp4` cùng thư mục rồi đổi tên; app tắt đột ngột → lần mở sau dọn file dở. Hết chỗ → ngừng quay, **không** dừng lượt chạy.
    - Làm khác plan (2026-12-27, người dùng bảo làm hết): mỗi **việc** một file, không phải mỗi lượt; giữa hai lượt thì ngừng lấy hình, 2 phút không có lượt nào mới chốt file. Lúc AI nhường, chờ duyệt, chờ nhập mật khẩu cũng ngừng, vì khi đó người dùng đang dùng máy.
    - App ẩn thì **bỏ hẳn khỏi hình** (bộ lọc của ScreenCaptureKit) thay vì tô đen; không biết phải giấu gì thì đen. Cửa sổ của chính Ghosthand cũng không có trong hình (viền nhấp nháy làm file nặng).
    - Chỉ đen khi **đúng là** ô mật khẩu, không đen khi *không rõ*: đo trong app thật thấy VS Code và Chrome vừa mở luôn trả *không rõ*, đen thì mất cả video; ô mật khẩu của Chrome vẫn nhận ra nhờ Secure Input. Khung hình chờ 450 ms mới vào file nên lần dò trễ (200 ms) không để lọt.
    - Thử thật: bật máy quay mất ~0,2 s, 15 s ≈ 1 MB ở 1280×830; đoạn ở ô mật khẩu đen hoàn toàn, Calculator bị ẩn không có trong hình, thoát app giữa chừng vẫn chốt được file.
    - Windows chưa có (Graphics Capture + Media Foundation) → công tắc chỉ hiện trên macOS.
  - **D. Nhật ký**
  - [x] C8. **Log file xoay vòng** `logs/ghosthand.log` 2 MB × 3: khởi động, lỗi, tự khám, lượt chạy (id, nguồn, kết quả, mã lỗi). Mọi dòng qua một hàm `redact` (bí mật, `Bearer …`, khoá API, thư mục nhà → `~`). Kèm vào *Xuất gói lỗi* (56 D2) với một ô chọn. Nút *Mở thư mục nhật ký*.
    - Thêm ngoài plan: vết sập của Go vào `crash.log`, lần mở sau cất sang `.1` và ghi một dòng. Không đọc kho bí mật để che từng dòng (macOS sẽ hỏi Keychain mỗi lần); lúc xuất gói lỗi thì che lại bằng giá trị thật.
  - **E. App khác treo không kéo Ghosthand treo theo**
  - [x] C10. **Đọc cây phần tử có trần thời gian cứng.** Windows: mọi lệnh UIA đi qua **một** luồng COM (`onCOM`), một app treo là mọi lần đọc sau đứng theo. DeskDive đọc trong tiến trình phụ rồi giết khi quá giờ (`docs/windows.md`, `src/subprocess/windows.rs`; họ đo lần đọc 89 phần tử mất 250–300 ms, nên trần 250 ms quá thấp và phải nâng lên 1,5 s). Làm hai nấc: (1) `onCOM` có hạn 3 s, quá thì bỏ luồng đó, dựng luồng COM mới, lỗi `timeout` nêu tên app; (2) chỉ khi (1) vẫn hỏng: `ghosthand --uia-helper` + Job Object `KILL_ON_JOB_CLOSE`. macOS: mỗi lời gọi AX đã có trần 1 s nhưng **cả cây** thì chưa → thêm trần tổng 3 s, trả phần đã đọc + `truncated`.
    - Test: app mẫu cố ý treo luồng UI 30 s → đọc app đó lỗi sau ≤ 3 s, đọc app khác ngay sau đó vẫn được.
    - Đã làm (nấc 1, `internal/device/lane.go`): Windows hỏi cửa sổ có trả lời không trong 1 s (`SendMessageTimeout`) **trước** khi gọi UIA, nên app treo báo lỗi sau ~1 s; luồng COM chỉ là chốt chặn cuối: đọc một phần tử 3 s, cả cây 10 s, OCR 30 s, quá thì bỏ luồng và dựng luồng mới. Không để hạn 3 s cho cả cây như plan vì trang rất nặng đọc hợp lệ cũng có thể lâu hơn, chưa đo được trên Windows.
    - macOS: lỗi thật tìm ra khi làm – hạn 1 s chỉ đặt cho phần tử app, các phần tử con chạy theo hạn chung 6 s (hoặc 0,15 s sau khi đọc ô đang gõ, nên cây lúc đủ lúc thiếu). Nay đặt cho từng phần tử; trần cả cây 2 s, tệ nhất ~3 s. App không trả lời → mã `timeout` nêu tên app.
    - Chưa làm: cờ `truncated` khi cây bị cắt vì hết giờ (`ElementReader` chỉ trả danh sách nút). Nấc 2 (tiến trình phụ) chỉ khi thử trên Windows thấy nấc 1 chưa đủ.
  - **F. Canh màn hình**
  - [x] C11. **Khi thấy X thì chạy / báo** (`src/daemon/watch.rs`): hẹn giờ của 22 chỉ theo đồng hồ; thêm nguồn kích hoạt theo màn hình: ảnh / chữ / phần tử hiện ra, cửa sổ mở (ý này đã ghi ở 26, chưa làm). Dùng lại điều kiện của `waitImage`, thêm kiểu vào `internal/schedule`; kịch bản kích hoạt chạy với nguồn `schedule`.
    - Nhẹ máy: nhịp 2 s, so ảnh nhỏ trước, **không đổi thì không tìm**. Kích hoạt khi chuyển từ *không thấy* → *thấy*; sau đó phải mất đi rồi hiện lại mới tính lần nữa, cộng khoảng nghỉ tối thiểu. Đang có lượt khác chạy → bỏ qua, ghi nhật ký. Mặc định chỉ *báo*; *chạy* là lựa chọn riêng.
    - Test: đồng hồ + màn hình giả: hiện liên tục 1 phút → đúng một lần; nhấp nháy trong khoảng nghỉ → một lần.
    - Đã làm: hộp *Tự chạy* có hai kiểu *Theo giờ* / *Khi thấy trên màn hình* (`model.Watch`): chữ trên màn hình chính, cửa sổ mở, hoặc **node chờ có sẵn trong kịch bản** (dùng luôn ảnh mẫu / vùng / phần tử đã chọn ở đó, khỏi làm lại giao diện chọn). Nhịp ở `schedule/watch.go`, nhìn ở `engine/sight.go`.
    - Làm khác plan: so ảnh **y hệt từng điểm** chứ không so ảnh thu nhỏ (chữ nhỏ hiện ra có thể lọt); bù lại nhìn chậm thì nghỉ gấp 10 lần. Đang chạy kịch bản khác thì không nhìn, chạy xong thứ đó còn đấy thì vẫn tính. Đọc trượt một lần chưa coi là mất. Màn hình tắt / khoá = không biết, không tính là mất. Cửa sổ Ghosthand bị bỏ khỏi ảnh vì chữ cần canh nằm sẵn trong hộp thoại.
    - Không canh được bằng AI vision (tốn tiền mỗi lần nhìn).
  - [x] C9. **Test:** `mcphost` với file mẫu: có BOM, có comment, thứ tự khoá lạ, số 64 bit, symlink, mục sửa tay, TOML có khối khác → nối rồi gỡ phải ra **đúng từng byte** file ban đầu; file đổi giữa chừng → không mất phần người khác ghi. `doctor` với deps giả: mục treo → `fail` sau 3 s, không kéo cả lệnh. `redact` theo bảng.
  - Chuẩn bị cho MCP: `check_permissions` thêm trường `doctor` (chỉ mục không ok). Method mới vào `ARCHITECTURE.md`.
  - Kiểm tra tay: tắt quyền Screen Recording → `doctor` chỉ đúng chỗ bật; nối / gỡ từng app thật trên máy, so file trước / sau bằng `diff`; app AI đó thấy tool; xem lại một lượt AI 20 bước.
  - Xong khi: A, B, C6, D xong ở hai hệ. C7 chỉ khi người dùng chọn.
