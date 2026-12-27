// Quay một màn hình ra mp4 (rec_darwin.m). Mọi hàm gọi được từ bất kỳ luồng nào.
#include <stddef.h>

int   rec_supported(void);
void *rec_open(const char *path, double x, double y, int maxw, int fps, double delay); // NULL: không tạo được file
int   rec_start(void *r, double x, double y, const int *hide, int n); // bắt đầu / quay tiếp / đổi app phải giấu; 0 = được
void  rec_blank(void *r, int on);  // thay hình bằng màu đen
void  rec_pause(void *r);          // ngừng lấy hình, giữ file mở
int   rec_failed(void *r);         // 1: hệ điều hành đã ngắt (rút màn hình, người dùng bấm dừng chia sẻ…), 2: không ghi được file
int   rec_close(void *r);          // chốt file, trả số khung hình đã ghi; < 0: hỏng
