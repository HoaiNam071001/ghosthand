package mcphost

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const backupSuffix = ".ghosthand-bak"

var errBusy = errors.New("file đang bị app khác ghi liên tục – đóng app đó rồi thử lại")

// beforeReplace – test chen vào giữa lúc đọc và lúc thay file.
var beforeReplace = func() {}

// editFile đọc file, đổi nội dung bằng edit rồi thay cả file (ghi tạm + đổi tên). App AI đang chạy có thể ghi cùng lúc
// (Claude Code ghi ~/.claude.json liên tục) → đọc lại ngay trước khi thay, khác thì làm lại, tối đa 3 lần.
func editFile(path string, edit func([]byte) ([]byte, error)) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // thay chính liên kết thì mất liên kết của người dùng
	}
	for range 3 {
		old, mode, err := readConfig(path)
		if err != nil {
			return err
		}
		out, err := edit(old)
		if err != nil {
			return err
		}
		if bytes.Equal(old, out) {
			return nil
		}
		if err := backup(path, old, mode); err != nil {
			return err
		}
		done, err := replace(path, old, out, mode)
		if done || err != nil {
			return err
		}
	}
	return errBusy
}

// readConfig – chưa có file = nội dung rỗng (nil), quyền riêng tư vì cấu hình app AI hay chứa khoá.
func readConfig(path string) ([]byte, fs.FileMode, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0o600, nil
	}
	if err != nil {
		return nil, 0, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, 0, err
	}
	return b, st.Mode().Perm(), nil
}

// backup – chỉ lần đầu: bản trước khi Ghosthand đụng vào.
func backup(path string, b []byte, mode fs.FileMode) error {
	if b == nil {
		return os.MkdirAll(filepath.Dir(path), 0o755)
	}
	f, err := os.OpenFile(path+backupSuffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("không tạo được bản sao lưu: %w", err)
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

// replace – false = file vừa bị đổi, phải làm lại từ đầu.
func replace(path string, old, out []byte, mode fs.FileMode) (bool, error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name()) // đổi tên xong thì không còn gì để xoá
	_, err = f.Write(out)
	if err = errors.Join(err, f.Close(), os.Chmod(f.Name(), mode)); err != nil {
		return false, err
	}
	beforeReplace()
	if now, _, err := readConfig(path); err != nil || !bytes.Equal(now, old) || (now == nil) != (old == nil) {
		return false, err
	}
	return true, os.Rename(f.Name(), path)
}
