package speech

import (
	"context"
	"os/exec"
	"syscall"
)

// Giọng SAPI đầu tiên của tiếng đang dùng, không có thì giọng mặc định. Viết nhưng chưa chạy thử trên máy Windows thật.
const saySAPI = `[Console]::InputEncoding=[Text.Encoding]::UTF8;Add-Type -AssemblyName System.Speech;` +
	`$s=New-Object System.Speech.Synthesis.SpeechSynthesizer;` +
	`$v=$s.GetInstalledVoices()|Where-Object{$_.Enabled -and $_.VoiceInfo.Culture.TwoLetterISOLanguageName -eq $env:GH_LANG}|Select-Object -First 1;` +
	`if($v){$s.SelectVoice($v.VoiceInfo.Name)};$s.Speak([Console]::In.ReadToEnd())`

func sayCommand(ctx context.Context, lang string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", saySAPI)
	cmd.Env = append(cmd.Environ(), "GH_LANG="+lang)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd, nil
}
