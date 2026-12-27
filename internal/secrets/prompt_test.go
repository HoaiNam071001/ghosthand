package secrets

import (
	"context"
	"testing"
)

func TestNoPrompt(t *testing.T) {
	ctx := context.Background()
	if !mayPrompt(ctx) || mayPrompt(NoPrompt(ctx)) {
		t.Error("chỉ lời gọi chạy nền mới bị cấm bật hộp hỏi")
	}
}
