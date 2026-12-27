# Học từ DeskDive – bảng đối chiếu

Nguồn: repo `../deskdive` (Rust, bản 0.5.2, commit 14618ab), đọc 2026-12-27: đọc kỹ các module thao tác, an toàn, chính sách, kiểm chứng, giao thức; lướt phần còn lại (TUI, daemon, overlay, realtime, Linux, test) qua chú thích đầu file và tài liệu. Ghi ở đây để biết **ưu điểm nào của DeskDive vào bước nào**, cái nào cố ý không lấy. Chi tiết hiện thực nằm trong từng file bước. DeskDive phát hành theo MIT / Apache-2.0: học cách làm thì thoải mái, **chép nguyên đoạn code / danh sách từ** thì phải ghi nguồn + giữ dòng bản quyền MIT.

## Khác nhau gốc

- DeskDive: AI điều khiển **từng thao tác**, mạnh ở *an toàn lúc bấm* (nhận ra người thật, kiểm đích ngay trước khi bấm, ô mật khẩu, chính sách) và hội thoại / giọng nói. Không có kịch bản lưu lại để chạy lần sau.
- Ghosthand: **kịch bản flow** chạy lại không cần AI, 65 loại node, node web, biến, lịch sử, UI soạn. Giữ nguyên hướng này – mọi bước dưới đây phải kết thúc bằng kịch bản lưu được, không biến Ghosthand thành bản sao DeskDive.

## Ưu điểm → bước

| Ưu điểm của DeskDive | File DeskDive để đọc | Ghosthand đang có | Bước |
|---|---|---|---|
| Phân biệt người thật / máy bấm; phím hay nút chuột thật là nhường ngay | `src/desktop/macos/monitor.rs`, `src/desktop/win32/input.rs`, `src/control/owner/intervention.rs` | Chỉ so **vị trí** chuột mỗi 50 ms (`device.WatchTouch`) | [67](tasks/phase3/67-nhuong-quyen-that.md) |
| Nhả nút / phím đang giữ ngay khi nhường; giữ có trần thời gian | `src/control/hold.rs` | Tạm dừng chỉ có tác dụng ở `gate.wait` | [67](tasks/phase3/67-nhuong-quyen-that.md) |
| Esc tạm dừng, Esc hai lần dừng hẳn | `src/control/owner/intervention.rs` | F8, góc màn hình | [67](tasks/phase3/67-nhuong-quyen-that.md) |
| Không gõ vào ô mật khẩu; bàn giao cho người tự nhập | `src/desktop/macos/protected.rs`, `src/desktop/semantic/uia.rs`, `src/control/policy/entry.rs` | Chỉ có câu nhắc trong `debugTips` | [68](tasks/phase3/68-o-mat-khau.md) |
| Kiểm cửa sổ đích ngay trước khi bấm / gõ | `src/desktop/preflight.rs`, `src/desktop/win32/focus.rs` | `onlyInWindow` (tuỳ chọn, kiểm một lần đầu node) | [69](tasks/phase3/69-kiem-tra-dich.md) |
| Tên cửa sổ mơ hồ thì báo, không đoán | `src/desktop/focus.rs` | `area()` lấy cửa sổ khớp đầu tiên | [69](tasks/phase3/69-kiem-tra-dich.md) |
| Chính sách app / trang / loại thao tác; ẩn app riêng tư khỏi ảnh | `src/control/policy.rs`, `docs/configuration.md` | Công tắc AI 4 mức, `OffTools` | [70](tasks/phase3/70-chinh-sach-ai.md) |
| Nhận ra thao tác hậu quả lớn theo nhãn nút / phím; thẻ duyệt chỉ nhận bấm thật rồi kiểm lại màn hình | `src/control/gate.rs`, `src/control/owner/review.rs` | `script.DangerOps` (theo loại node) | [70](tasks/phase3/70-chinh-sach-ai.md) |
| Chạy từng bước / chạy khô | `src/control/gate.rs` (ExecutionMode) | `simulate_script`, StepMode của lượt người dùng | [70](tasks/phase3/70-chinh-sach-ai.md) |
| Kết quả có kiểm chứng (đúng / sai / chưa chắc) | `src/models/verify/mod.rs` | `screenUnchanged`, `verifyAction` của phần tử | [71](tasks/phase3/71-ket-qua-co-bang-chung.md) |
| Chặn lặp vô ích, thấy không tiến triển thì dừng | `src/control/gate.rs` (ProgressGuard, RepeatGuard) | `stuck` (3 lỗi giống nhau) | [71](tasks/phase3/71-ket-qua-co-bang-chung.md) |
| Không gửi lại ảnh khi màn hình không đổi | `docs/host-protocol.md` (`since_observation_id`) | Luôn gửi ảnh mới | [71](tasks/phase3/71-ket-qua-co-bang-chung.md) |
| Gọi một lần nhiều thao tác, vẫn có rào | `src/control/block.rs`, `docs/host-protocol.md` | `run_step` một node / lần; `run_script` cả kịch bản | [72](tasks/phase3/72-ai-chay-cum-thao-tac.md) |
| Vẽ chỉ dẫn lên màn hình; chế độ Hướng dẫn chỉ chỉ chỗ, không bấm | `docs/host-protocol.md` (annotations), `src/control/gate.rs` (Guide) | Viền màn hình (`internal/runborder`) | [73](tasks/phase3/73-che-do-huong-dan.md) |
| Ra lệnh bằng lời ngay trong app, vai trò model, trần chi phí, trí nhớ | `src/models/brain/*`, `src/context/*`, `src/config` | Node Hỏi AI (một câu hỏi – một câu trả lời) | [74](tasks/phase3/74-tro-ly-trong-app.md) |
| Mượn Claude / Codex đã cài làm bộ não, gõ lệnh ngay trong app | `src/shell/*`, `docs/configuration.md` (Foreground destination) | Chỉ chiều ngược lại (app AI gọi vào Ghosthand) | [74 C0](tasks/phase3/74-tro-ly-trong-app.md) |
| Câu lệnh quen làm ngay, không hỏi AI; tên tắt tự đặt | `src/control/instant.rs`, `src/config/aliases.rs` | Phím tắt, thư viện kịch bản | [74 C12](tasks/phase3/74-tro-ly-trong-app.md) |
| Canh màn hình, thấy điều kiện thì báo | `src/daemon/watch.rs` | Node chờ trong kịch bản, hẹn giờ theo đồng hồ | [76 F](tasks/phase3/76-van-hanh.md) |
| App khác treo thì chỉ lần đọc đó hỏng | `src/subprocess/windows.rs`, `docs/windows.md` | Một luồng COM chung, không có hạn | [76 E](tasks/phase3/76-van-hanh.md) |
| Xuống dòng đúng cách theo loại ô, không lỡ gửi tin | `docs/windows.md` (Text entry) | Gõ từng ký tự như nhau | [69 C5](tasks/phase3/69-kiem-tra-dich.md) |
| Giọng nói, từ gọi, nói "dừng" là dừng | `src/models/speech/*`, `docs/realtime.md` | Không | [75](tasks/phase3/75-giong-noi.md) |
| `doctor`, `self-check`, nối / gỡ nhiều app AI, quay lại lượt chạy, nhật ký sự kiện che dữ liệu | `src/cli/*`, `src/recording/*`, `docs/configuration.md` | Kiểm tra quyền, `AddToClaudeDesktop`, gói báo lỗi | [76](tasks/phase3/76-van-hanh.md) |

## Cố ý không lấy

- **Tiến trình nền (Owner / daemon) tách riêng:** Ghosthand là một app Wails có sẵn API local + MCP HTTP; thêm tiến trình thứ hai chỉ thêm chỗ hỏng.
- **Từ chối bấm Dock / thanh menu:** DeskDive coi đó là đích không kiểm được. Ghosthand cho phép, ghi rõ `system: dock | menubar` (69 C2).
- **Ép duyệt mọi lượt của người dùng:** kịch bản người dùng tự soạn, tự bấm Chạy không bị thêm hỏi han; rào mới chỉ áp cho lượt AI, trừ khi người dùng bật.
- **Linux:** chưa làm, xem lại khi có người cần ([decisions.md](tasks/decisions.md), 2026-12-27).
- **Realtime âm thanh hai chiều độ trễ thấp:** giọng nói làm kiểu bấm để nói trước (75).
- **Model điều khiển chuột 30 lần / giây và model chấm kết quả chạy trên máy** (`engine/dexter`, `engine/vlx`): họ kiểm trên card NVIDIA RTX 4090, không hợp máy Mac / laptop thường. Muốn thử model định vị chạy trên máy thì trỏ `BaseURL` ở 74 C9 tới một server kiểu OpenAI như `engine/grounder`.
- **Bộ đánh giá chính sách bên ngoài (lệnh ngoài ≤ 250 ms):** chưa ai cần; luật khai báo ở 70 đủ dùng.

## Chỗ Ghosthand đang hơn, đừng làm mất

Kịch bản chạy lại không cần AI; dừng khẩn cấp ở góc; chuột kiểu người; node web qua Chrome / Wisp; OCR tiếng Việt; `SelfGuardInput` (AI không bấm vào chính app); quyền theo hash nội dung; ngân sách chữ MCP có test.
