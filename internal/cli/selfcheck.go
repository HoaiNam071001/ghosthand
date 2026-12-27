package cli

import (
	"fmt"
	"io"

	"ghosthand/internal/doctor"
)

// `ghosthand self-check` (bước 76 C3): app tự mở cửa sổ mẫu rồi nhìn, tìm, bấm thật. Chuột sẽ tự di chuyển vài giây.

const selfCheckUsage = `  ghosthand self-check [--json]         thử thật: app mở một nút mẫu rồi tự nhìn, tìm, bấm (chuột tự chạy vài giây)`

func (c *Client) SelfCheck(asJSON bool, out, errOut io.Writer) int {
	if err := c.connect(errOut); err != nil {
		fmt.Fprintf(errOut, "Lỗi: %v\n", err)
		return ExitConnect
	}
	fmt.Fprintln(errOut, "Đang thử – đừng chạm chuột vài giây…")
	var cs []doctor.Check
	if err := c.do("POST", "/self-check", nil, &cs); err != nil {
		return askFailed(err, errOut)
	}
	return report(cs, asJSON, "Nhìn, tìm, bấm đều chạy.", out)
}
