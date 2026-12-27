# 71. Kết quả có bằng chứng – đã tác dụng, chưa chắc, hay không

- [ ] **71. Kết quả có bằng chứng** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – sau mỗi thao tác ở lượt AI, app tự nói **có thấy tác dụng không** và dựa vào đâu, để AI không báo "xong" khi chưa có gì xảy ra; làm đi làm lại vô ích thì dừng.
  - **Vì sao:** node chuột "thành công" nghĩa là đã nhấn, không phải nút đã ăn. `screenUnchanged` (56 A3) chỉ hiện khi node **sau** lỗi; node chuột là node cuối thì không ai biết. `stuck` chỉ đếm lỗi giống nhau, không đếm thành công vô ích.
  - **DeskDive làm:** Confirmed / Contradicted / Uncertain từ dấu hiệu rẻ (cửa sổ, focus, clipboard, điểm ảnh quanh chỗ bấm), model nhìn ảnh chỉ là phương án cuối; 3 thao tác không tiến triển thì dừng, thao tác y hệt lần thứ 4 thì chặn.
  - **Thứ tự:** C1–C3 → C4 → C5 → C6.
  - [x] C1. **Kiểu:** `model.StepResult` thêm
    ```go
    Effect *Effect `json:"effect,omitempty"` // chỉ lượt AI
    type Effect struct {
        Verdict string  `json:"verdict"`           // seen | none | unsure
        By      []string `json:"by,omitempty"`     // window, focus, value, pixels, clipboard, url
        Pct     float64 `json:"pct,omitempty"`     // % điểm ảnh đổi quanh chỗ bấm
        Sent    string  `json:"sent,omitempty"`    // "partial" khi bị ngắt giữa chừng (67) – kèm số ký tự / số nhịp đã gửi
    }
    ```
    Tên `effect` chứ không phải `verified`: app chỉ thấy màn hình đổi, **không** biết việc đã thành công. Ghi rõ câu này trong mô tả để AI không hiểu quá.
  - [x] C2. **Đo** ở file mới `internal/engine/effect.go`, thay phần chụp của `clickwatch.go` (giữ `screenUnchanged` để không đổi hành vi AI đang dựa vào):
    - Trước: `FrontTarget()` (69), danh sách id cửa sổ, ảnh nhỏ toàn màn (`markClick` đang chụp sẵn) + ảnh vùng 160×120 quanh điểm bấm; ô đang focus nếu node gõ chữ.
    - Sau: hỏi lặp ở 60 / 150 / 350 / 800 ms, **dừng ngay khi thấy dấu hiệu**; tổng chờ ≤ 800 ms và trừ vào `delayAfter` (không làm lượt chạy chậm thêm khi node đã có `delayAfter`).
    - `seen`: cửa sổ mới / đóng / đổi tiêu đề, focus sang phần tử khác, giá trị ô chứa chữ vừa gõ, clipboard đổi sau Cmd/Ctrl+C, vùng quanh điểm bấm đổi > 1 %. Phải loại **hiệu ứng rê chuột**: chuột vừa tới thì nút đã đổi màu → ảnh "trước" chụp sau `moveSettle`, sát lúc nhấn, không chụp trước khi dời chuột.
    - `none`: không dấu hiệu nào **và** toàn màn đổi ≤ `unchangedPct`. Còn lại (màn hình có video, đồng hồ, chỉ đổi ở xa) → `unsure`.
    - Ô mật khẩu (68): không đọc giá trị, `unsure`.
    - Node web: dùng `navigated` / `popup` / thay đổi DOM đã có, không chụp ảnh.
  - [x] C3. **Chỗ hiện:** `traceView` thêm `effect` cho node chuột / phím; `none` ở node **cuối** → kết quả có `hint: "cú bấm cuối không làm màn hình đổi – đừng báo xong khi chưa kiểm"`. Lịch sử chạy: chấm xám *Không thấy thay đổi* cạnh node. Lượt người dùng: không đo (tốn thời gian chụp).
  - [x] C4. **Không tiến triển thì dừng** `internal/mcpsrv/progress.go`, cạnh `stuck.go`, chỉ cho `run_step` và cụm thao tác (72):
    - Đếm theo nháp: 3 thao tác liên tiếp `none` → lần gọi thứ 4 trả lỗi `no_progress` kèm danh sách 3 việc đã làm, **không chạy**. Một lần `seen` hoặc một lần AI gọi `screenshot` / `describe_screen` sau đó thì đếm lại từ 0 (AI đã nhìn lại = đang đổi cách).
    - Thao tác y hệt (loại, app đích, điểm lệch ≤ 0,8 % cạnh màn, cùng chữ / phím) 3 lần liền → lần 4 trả `repeat_blocked`. Không tính `scroll`, `key` mũi tên / Tab / Page Down: lặp là bình thường.
    - **Không** áp trong `run_script`: vòng lặp bấm *Tiếp* 100 lần là chủ ý của kịch bản. Ở đó chỉ đếm và thêm `hint` khi node trong vòng lặp có ≥ 5 lần `none` liền.
  - [ ] C5. **Không gửi lại ảnh y hệt:** `screenshot`, `run_step`, `wait_run`: nhớ dHash 64 bit + `vision.Thumb` của ảnh cuối **đã gửi cho phiên client đó** (theo `clientName` + vùng chụp). Không đổi (≤ 0,2 %) → trả chữ `{"image":"unchanged","since":"14:03:22"}` thay vì ảnh. AI cần ảnh thật thì gọi `screenshot` lần nữa: lần xin thứ hai liên tiếp luôn gửi (AI có thể đã mất ảnh cũ khi rút gọn hội thoại). Không cần tham số mới, không tốn ngân sách chữ.
    - Đo trước / sau trên một lượt soạn 10 node: số ảnh, tổng byte. Ghi vào đây; tiết kiệm < 20 % thì bỏ mục này.
  - [x] C6. **Ảnh vừa đủ:** `run_step` hiện gửi PNG **cả màn hình chính** dù thao tác ở màn phụ. Đổi sang cửa sổ đích (69) khi biết nó, cả màn hình có con trỏ khi không biết; kèm `area` để quy đổi toạ độ. JPEG q80 khi PNG > 700 KB (thử chữ nhỏ còn đọc được trước khi chốt mức nén).
  - [x] C7. **Test:** màn hình giả: nút đổi màu khi rê chuột rồi đứng yên sau khi bấm → `none`; cửa sổ mới sau 300 ms → `seen by window`, chờ không quá 350 ms; video chạy góc màn → `unsure`; 3 `none` → `no_progress`, xem ảnh xong gọi lại được; vòng `run_script` 100 lần bấm không bị chặn; ảnh y hệt bị bỏ lần đầu, lần xin thứ hai có ảnh.
  - **Đã làm khác với bản kế hoạch trên** (2026-12-27):
    - Đo trên máy thật: chụp vùng nhỏ cũng mất ~100 ms như cả màn (135 ms), đọc danh sách cửa sổ ~75 ms. Nên mỗi lần nhìn chỉ chụp cả màn một lần rồi cắt vùng ra so, song song với đọc cửa sổ.
    - Không đọc giá trị ô chữ (`value`), dùng phần đổi của chính ô đang gõ. Con trỏ chữ nháy không bị tính là chữ.
    - Từ lần chạy thứ 6 của cùng node thì chỉ đo trong `delayAfter`: vòng lặp bấm nhanh không chậm đi.
    - Bỏ `sent`: `error.detail.typed` đã có số ký tự khi bị ngắt giữa chừng.
    - `repeat_blocked` chỉ tính các lần **không** thấy tác dụng (bấm nút + bốn lần là bình thường); xem lại màn hình thì đếm lại.
    - Node web chỉ báo `seen` khi trang chuyển / mở tab mới; không thì không kết luận.
  - **C6 xong** (`mcpsrv/stepshot.go`): ảnh sau `run_step` chỉ còn cửa sổ vừa thao tác (thêm lề 24 px), ghi rõ vùng và cách xin cả màn. Vẫn gửi cả màn hình khi có cửa sổ mới hiện ra, chỗ bấm nằm ngoài cửa sổ trước, cửa sổ quá nhỏ hoặc chiếm > 75 % màn. **Không nén JPEG**: ảnh đã thu về ≤ 1280 px, 7 ảnh thật đo được đều ≤ 331 KB (ngưỡng plan là 700 KB), nén không bớt token mà làm mờ chữ nhỏ.
  - **C5 chưa làm, mới có ít số đo** (2026-12-27): nhật ký các phiên soạn cũ của dự án chỉ có 7 ảnh, 0 cặp giống hệt, 2 cặp gần giống (≤ 0,2 %). Ngưỡng 0,2 % của plan nguy hiểm: một ô tick đổi trạng thái còn nhỏ hơn thế, báo *không đổi* là sai. Chỉ nên bỏ ảnh giống hệt, mà loại này đo được 0. Cần một lượt soạn ~10 node thật; vẫn < 20 % thì bỏ hẳn mục này.
  - Chuẩn bị cho MCP: `effect` mô tả một dòng trong `topic=debug`, đổi chỗ câu `screenUnchanged` cũ. Mã `no_progress`, `repeat_blocked` tự giải thích trong lời lỗi, không cần thêm vào primer.
  - Kiểm tra tay: nhờ AI bấm vào chỗ trống 4 lần → bị chặn lần 4 kèm lý do; bấm nút mở hộp thoại → `seen`; soạn 5 node trong app đứng yên → số ảnh giảm; đang mở YouTube → không báo `seen` bừa.
  - Xong khi: C1–C4 + C7 xong; C5–C6 theo số đo.
