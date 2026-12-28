# 77. Thanh overlay / thanh mini thu gọn

- [x] **77. Thanh gọn, mở khi cần** *(người dùng yêu cầu 2026-12-28)* – thanh đặt điểm / vùng, thanh Xem trước và thanh mini lúc chạy chỉ hiện nút thật cần trên một hàng / cột; nút mở / thu cho phần còn lại.
  - [x] C1. Overlay: thu gọn = công cụ đang chọn (Xem trước: Chạy + nút tốc độ bấm xoay vòng) + ⋯ + Xong; xem riêng node = node + Chọn lại + ⋯ + Xong.
  - [x] C2. Thanh mini: thu gọn = 320×36, nút chỉ icon (người dùng yêu cầu gọn nhất có thể 2026-12-28), vòng tiến độ + tiêu đề + Tạm dừng + Dừng + mũi tên. Vẫn hiện khi cần: Giữ dừng, chạy node kế, chấm chụp màn hình, nhãn *Đang quay*. Chip mức AI + dòng chi tiết chỉ khi mở. Thẻ hỏi, ghi macro, giọng nói giữ cỡ cũ.
  - [x] C3. Nhớ trạng thái mở / thu trên máy (localStorage), mặc định thu.
  - [x] C4. Sửa kèm: thanh ngang bị giới hạn nửa bề rộng màn hình nên gãy hàng sớm (`w-max`).

## Chuẩn bị cho MCP

Không đụng.

## Kiểm tra tay

Xem [checks.md](../checks.md) mục 77.
