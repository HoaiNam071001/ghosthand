# 75. Giọng nói – giữ phím để ra lệnh, nói "dừng" là dừng

- [ ] **75. Giọng nói** *(người dùng yêu cầu 2026-12-27, học từ DeskDive – [bảng đối chiếu](../../hoc-tu-deskdive.md))* – giữ một phím, nói lệnh, thả ra: chữ hiện để xem lại rồi trợ lý (74) làm. Làm **sau cùng**: chưa có 74 thì giọng nói không có gì để điều khiển.
  - **DeskDive làm:** chỉ nghe khi có từ gọi hoặc phím; câu đang nói dở không bao giờ gây thao tác; "dừng" xử lý ngay trên máy, không chờ mạng; chống nghe lại tiếng của chính mình; mặc định không lưu lời nói.
  - **Chia đợt:** A (C1–C4: giữ phím để nói) → B (C5–C6: nói để dừng, đọc trả lời) → C (C7: từ gọi). Dừng ở A nếu dùng thấy đủ.
  - [ ] C1. **Chọn cách nhận giọng – đo rồi mới quyết.** 30 câu lệnh tiếng Việt có dấu + tên app tiếng Anh, người dùng tự đọc; so tỉ lệ đúng lệnh, độ trễ, dung lượng:

    | Cách | Được | Mất |
    |---|---|---|
    | macOS `SFSpeechRecognizer` (`vi-VN`) | Không tải gì, có sẵn | Phải kiểm tiếng Việt có chạy **trên máy** không (`supportsOnDeviceRecognition`); không thì tiếng nói gửi lên Apple |
    | whisper.cpp kèm model tải về | Hai hệ như nhau, không cần mạng | Tải thêm vài trăm MB, tốn CPU |
    | API `/audio/transcriptions` kiểu OpenAI | Nhẹ, thường chính xác | Gửi tiếng nói lên mạng, tốn tiền |

    *Đề xuất:* interface `speech.STT` + làm API trước (ít code nhất, trỏ được tới server whisper trên máy mình qua `BaseURL`), thêm whisper.cpp nếu đo thấy đáng.
  - [ ] C2. **Thu âm** gói mới `internal/audio`: `Record(ctx) (<-chan []int16, error)` 16 kHz mono. macOS AVAudioEngine (cgo), Windows WASAPI qua `vcall` có sẵn; cân nhắc `malgo` (miniaudio) nếu CI build được cả hai hệ mà không thêm phiền – thử trước ở một nhánh. Micro **chỉ mở khi giữ phím**, đóng ngay khi thả; hết 60 s tự ngắt.
    - Quyền: `perm.Microphone` (`Privacy_Microphone`), `NSMicrophoneUsageDescription` trong Info.plist của bản build. Thiếu dòng Info.plist thì macOS **giết app** khi mở micro → thêm vào bước kiểm của `mac-build.sh`.
  - [ ] C3. **Giữ để nói:** phím tắt mới (mặc định *chưa đặt*, người dùng chọn) ở `hotkey.go`: nhấn → thu + thanh mini hiện sóng âm; thả → nhận chữ. Giữ < 300 ms bỏ qua. Cảm biến 67 không tính phím này là "nhường".
  - [ ] C4. **Xem trước khi làm:** chữ nhận được hiện trong ô của 74, tự gửi sau 1,5 s nếu không đụng vào; bấm / gõ vào thì chờ người dùng gửi. Lệnh có từ hậu quả lớn (`risk.Label`, 70 C4) → không tự gửi. Đang chạy việc khác → xếp thành câu nói thêm cho việc đó, không mở việc mới.
  - [ ] C5. **Nói "dừng":** chỉ trong lúc trợ lý đang chạy **và** người dùng bật *Nghe lệnh dừng* (mặc định tắt vì micro phải mở suốt lượt; chấm micro hiện trên thanh mini). Cửa sổ 1,5 s, nhận trên máy; khớp *dừng / dừng lại / thôi / stop* → `StopWith(StopByVoice)`. Không có bộ nhận trên máy → tính năng này tắt, không gửi âm thanh liên tục lên mạng. F8 và Esc đôi vẫn là đường chính: ồn ào thì nghe trượt.
  - [ ] C6. **Đọc trả lời** (tuỳ chọn, mặc định tắt): câu kết thúc + câu hỏi, bằng giọng của hệ (`AVSpeechSynthesizer` / SAPI, kiểm có giọng Việt không). Đang đọc thì bỏ âm thanh micro (không cần khử vọng thật); người dùng bấm phím nói → ngừng đọc ngay. Không đọc nội dung màn hình.
  - [ ] C7. **Từ gọi** ("Ghosthand ơi"): chỉ làm khi A–B dùng thật mỗi ngày. Bắt buộc nhận trên máy. Câu không có từ gọi: bỏ, không ghi, không gửi.
  - [ ] C8. **Riêng tư:** âm thanh chỉ ở bộ nhớ, không ghi file, không vào gói lỗi; chữ lệnh vào lịch sử trợ lý như lệnh gõ tay. Cài đặt nói rõ tiếng nói đi đâu theo cách đã chọn.
  - [ ] C9. **Test:** STT giả: thả phím → đúng một lệnh; câu trống / tiếng ồn → không lệnh; giữ 200 ms → bỏ; "xoá hết ảnh" → không tự gửi; dừng bằng lời trong lúc đang giữ chuột → nhả chuột (67 C6). Bộ 30 câu ở C1 để trong `testdata` chỉ khi người dùng đồng ý lưu giọng mình trong repo – *đề xuất không*, giữ ngoài repo.
  - **Chờ người dùng chốt:** có làm không, và cách nhận giọng (sau C1). *Đề xuất hoãn tới khi 74 dùng ổn.*
  - Chuẩn bị cho MCP: không. Kiểm tra tay: micro tắt hẳn khi thả phím (chấm cam của macOS mất); tai nghe Bluetooth; phòng ồn; Windows.
  - Xong khi: đợt A chạy hai hệ và ≥ 27 / 30 câu ra đúng lệnh.
