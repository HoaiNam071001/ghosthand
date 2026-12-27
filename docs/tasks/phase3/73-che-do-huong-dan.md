# 73. Vẽ chỉ dẫn lên màn hình + chế độ Hướng dẫn

- [x] **73. Chế độ Hướng dẫn** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – AI (hoặc kịch bản) **khoanh vào chỗ cần bấm** kèm lời, người dùng tự bấm. Dùng khi việc nhạy cảm, khi dạy người khác, hoặc khi chỉ muốn xem AI định làm gì.
  - **DeskDive làm:** lớp vẽ trong suốt, chuột bấm xuyên qua, không lọt vào ảnh chụp; khoanh tròn / khung / mũi tên / nhãn, tối đa 16 hình; hình tự mất khi rê tới hoặc khi được xoá; ở chế độ Guide thì **không thao tác nào được chạy**.
  - **Thứ tự:** C1 → C2 → C3 (dùng được từ kịch bản) → C4–C5 (AI) → C6.
  - [x] C1. **Phần thuần** gói mới `internal/annotate/annotate.go`:
    ```go
    type Shape struct {
        Kind  string `json:"kind"` // circle | box | arrow | label
        Box   model.Rect `json:"box"` // toạ độ chuột tuyệt đối; arrow: từ góc này tới góc kia
        Text  string `json:"text,omitempty"` // ≤ 80 ký tự, bỏ ký tự điều khiển
        Step  int    `json:"step,omitempty"` // số thứ tự trong vòng tròn
        Until string `json:"until,omitempty"` // "" = tới khi xoá | hover | click
    }
    func Layout(shapes []Shape, displays []Display) ([]Placed, error)
    ```
    `Layout` lo: tối đa 16 hình; nhãn không tràn mép, không đè lên hình khác (thử 4 phía); chia hình theo màn; màu theo accent của app, viền trắng ngoài để thấy trên nền tối lẫn sáng.
  - [x] C2. **Lớp vẽ** `annotate_darwin.go` / `annotate_windows.go`, chép khuôn `internal/runborder`: macOS NSPanel non-activating, `ignoresMouseEvents`, `CanJoinAllSpaces | FullScreenAuxiliary`, `sharingType None`, một panel mỗi màn hình, vẽ bằng CAShapeLayer; Windows cửa sổ layered + transparent, `WDA_EXCLUDEFROMCAPTURE`, vẽ GDI+ / DIB premultiplied trên thread message-loop riêng.
    - Tiêu đề `ghosthand-annotate`. Phải thêm vào **đủ ba chỗ** đang bỏ qua `ghosthand-border`, thiếu một chỗ là AI không bấm được hoặc ảnh có hình vẽ: `target_darwin.go` (`self_owner_at`), `capture_darwin.go` (`excludingWindows` – ScreenCaptureKit không tôn trọng `sharingType`), `winfloat_darwin.go` (`is_border`); cộng `HitTarget` của 69. Gom tên vào một hằng `overlayTitles` dùng chung thay vì chép chuỗi lần thứ tư; test kiểm hằng đó có mặt trong mã C.
    - API: `Show([]Placed)`, `Clear()`. Đổi bố trí màn hình → `Clear` (toạ độ cũ không còn đúng), không cố dời.
    - `until: hover` cần vị trí chuột: hỏi `device.Location()` mỗi 100 ms **chỉ khi** có hình loại này; `click` dùng `PhysButton` của 67, rơi vào trong khung nới 8 px.
  - [x] C3. **Node mới `guide` (*Chỉ chỗ cho người dùng*)** – làm theo skill `add-node-type`: tìm chỗ bằng đúng các cách của node tìm có sẵn (ảnh / chữ / phần tử / toạ độ), vẽ `circle` + lời, rồi chờ: *người dùng bấm vào chỗ đó* / *bấm Xong trên thanh mini* / *thứ gì đó hiện ra* (dùng lại điều kiện chờ của `waitImage`). Cổng `success` / `timeout`. Có `secret`? Không: lời nhắn không cho chèn `{{secret}}`.
    - Lợi ngay không cần AI: người dùng soạn kịch bản **dạy việc** cho người khác. Thêm một mẫu trong `internal/samples` ("Hướng dẫn bật phụ đề", chạy trên trang HTML mẫu).
    - Nhớ trường mới → `script.Compact` + `Shrink`, `types.ts`, `nodes.json` + bản en, policy class (70 C1), ngân sách chữ dòng node ≤ 330 byte.
  - [x] C4. **AI chỉ chỗ:** không thêm tool – AI dùng `run_step` / `run_script` với node `guide`. Mức AI thêm **Hướng dẫn** giữa *Chỉ soạn* và *Hỏi trước* (`store.AIRunGuide = "guide"`): lượt AI chạy được node đọc / chờ / `guide`, mọi node thao tác trả `guide_only`: "app đang ở chế độ Hướng dẫn: dùng node `guide` để chỉ chỗ". Kiểm ở `Guard` (70 C2) **và** chặn lần nữa ở một `device.Input` rỗng (`DenyInput`, mọi hàm trả lỗi, trừ nhả) – chế độ này hứa là không bấm gì nên cần hai lớp.
    - `RunMode()`, `aiLevel.ts`, `AiLevelRow`, `AiRunSettings.tsx`, `server.go` primer (một cụm từ) phải biết mức mới; giá trị lạ từ bản app cũ hơn → coi như *Hỏi trước*.
  - [x] C5. **Xem AI định bấm đâu:** thẻ duyệt (70 C5) vẽ `box` quanh điểm sắp bấm trong lúc chờ; chạy khô (70 C6) vẽ lần lượt `Step` 1, 2, 3. Chỉ là gọi `annotate.Show`, làm sau C2.
  - [x] C6. **Dọn:** hết lượt chạy, F8, thoát app, app lỗi → `Clear`. Đang ghi thao tác → không vẽ. Hình còn sót trên màn hình mà bấm xuyên được là lỗi khó hiểu nhất với người dùng: `defer Clear()` ở `exec` + hẹn tự xoá sau 10 phút.
  - [x] C7. **Test:** `Layout` theo bảng (nhãn ở 4 góc màn, 2 màn khác scale, 17 hình → lỗi, chữ dài cắt); node `guide` với chuột giả: bấm trong khung → success, ngoài khung → tiếp tục chờ; mức Hướng dẫn: kịch bản có `click` → không sự kiện nào ra `Input` giả; ảnh chụp thật không có hình vẽ (`GHOSTHAND_REAL=1`, như test viền của 58).
  - **Đã chốt** (2026-12-27): (a) có node `guide`. (b) Quyết định cũ "không huy hiệu ở con trỏ" – *không đụng tới*: hình vẽ chỉ hiện khi kịch bản / AI yêu cầu.
  - Kiểm tra tay: 2 màn hình khác scale, app toàn màn hình, theme sáng / tối; bấm xuyên qua hình được; chụp màn hình của AI không thấy hình; Windows 125 %; tắt app giữa chừng không còn hình sót.
  - Xong khi: C1–C4, C6, C7 xong; C5 cùng 70.
  - **Làm khác plan (2026-12-27):**
    - Hình chỉ có `circle` (kèm lời) và `box`; bỏ `arrow`, `label`, `until` vì không nơi nào dùng – "bấm vào đó thì xong" do engine lo (`engine/guide.go`), không phải lớp vẽ.
    - Vẽ bằng một ảnh dựng sẵn trong Go (`raster.go`) cho cả hai hệ điều hành; phần hệ điều hành chỉ dán ảnh lên cửa sổ trong suốt.
    - Tên cửa sổ dùng tiền tố chung `device.OverlayPrefix` (`ghosthand-`), không phải danh sách.
    - Node lỗi đi cổng `fail` như node khác, không có cổng `timeout` riêng: không thấy chỗ → `not_found`; hết giờ / Bỏ qua → `timeout` (Bỏ qua có `detail.skipped`).
    - `run_step` từ chối node `guide`: chờ người có thể vài phút, `run_step` chỉ chờ 30 s → dùng `run_script` + `wait_run`.
    - Lượt chỉ có node `guide` + node chờ (hoặc mức Hướng dẫn): người dùng chạm chuột / phím không tính là chen tay, chỉ Esc còn tạm dừng.
    - Khi ghi thao tác thì không chạy kịch bản nên không cần chặn vẽ riêng.
  - **Để sau:** hình đứng yên khi trang cuộn; `runborder` và `annotate` trên Windows còn hai bản mã cửa sổ gần giống nhau – gộp khi làm trên máy Windows.
