package speech

import (
	"context"
	"os/exec"
	"strings"
	"sync"
)

var voices = sync.OnceValue(func() string {
	out, _ := exec.Command("/usr/bin/say", "-v", "?").Output()
	return string(out)
})

// voiceOf – giọng đầu tiên của tiếng lang trong danh sách `say -v ?` ("Linh   vi_VN   # …"); "" = giọng mặc định.
func voiceOf(list, lang string) string {
	for _, l := range strings.Split(list, "\n") {
		head, _, _ := strings.Cut(l, "#")
		if f := strings.Fields(head); len(f) > 1 && strings.HasPrefix(f[len(f)-1], lang+"_") {
			return strings.Join(f[:len(f)-1], " ")
		}
	}
	return ""
}

func sayCommand(ctx context.Context, lang string) (*exec.Cmd, error) {
	args := []string{"-f", "-"}
	if lang != "en" { // tiếng Anh: giọng người dùng chọn trong System Settings hay hơn giọng đầu danh sách
		if v := voiceOf(voices(), lang); v != "" {
			args = append(args, "-v", v)
		}
	}
	return exec.CommandContext(ctx, "/usr/bin/say", args...), nil
}
