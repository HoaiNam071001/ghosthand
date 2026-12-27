package speech

import (
	"context"
	"os/exec"
	"strings"
)

// sayMax – câu trả lời dài thì chỉ đọc phần đầu.
const sayMax = 400

// System đọc bằng lệnh có sẵn của hệ điều hành. Chữ đi qua stdin: tham số lệnh hiện trong danh sách tiến trình.
type System struct{ Lang string } // vi | en

func (s System) Say(ctx context.Context, text string) error {
	if r := []rune(text); len(r) > sayMax {
		text = string(r[:sayMax])
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	cmd, err := sayCommand(ctx, s.Lang)
	if err != nil {
		return err
	}
	return run(cmd, text)
}

func run(cmd *exec.Cmd, text string) error {
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
