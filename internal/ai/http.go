package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	errNetwork = errors.New("không gọi được AI")
	// errRefused – không có gì nghe ở địa chỉ đó (AI trên máy chưa mở, gõ sai cổng): thử lại chỉ bắt người dùng chờ.
	errRefused = errors.New("không có máy chủ nào chạy ở địa chỉ này – mở AI trên máy hoặc kiểm tra địa chỉ")
)

// refused – mã của hệ điều hành; Windows trả WSAECONNREFUSED (10061), Go không quy về ECONNREFUSED.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.Errno(10061))
}

// post gửi JSON, trả thân phản hồi. Lỗi mạng không kèm URL đầy đủ; mã ≠ 2xx → *Error kèm đoạn lời nhà cung cấp.
func post(ctx context.Context, hc *http.Client, url string, header map[string]string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Msg: "không tạo được request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return Send(ctx, hc, req)
}

// Send gửi request đã dựng sẵn (nhận giọng nói gửi multipart), đọc thân và đổi lỗi như post.
func Send(ctx context.Context, hc *http.Client, req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", "Ghosthand")
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap() // url.Error kèm URL đầy đủ – chỉ lấy lý do
		}
		if refused(err) {
			err = errRefused
		}
		return nil, fmt.Errorf("%w: %w", errNetwork, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, readMax))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: đứt giữa chừng: %w", errNetwork, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return nil, &Error{Status: resp.StatusCode, RetryAfter: time.Duration(secs) * time.Second, Msg: fmt.Sprintf("AI trả HTTP %s – %s", resp.Status, errorText(data))}
	}
	return data, nil
}

// errorText – lời lỗi gọn từ thân phản hồi ({"error":{"message":…}} của cả hai hãng, hoặc chữ thô).
func errorText(data []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	msg := strings.TrimSpace(string(data))
	if json.Unmarshal(data, &e) == nil && e.Error.Message != "" {
		msg = e.Error.Message
	}
	if r := []rune(msg); len(r) > 300 {
		msg = string(r[:300]) + "…"
	}
	return msg
}
