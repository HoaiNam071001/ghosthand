package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRedirected(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	nul, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer nul.Close()
	for name, c := range map[string]struct {
		f    *os.File
		want bool
	}{"file": {f, true}, "pipe": {w, true}, "NUL": {nul, false}, "nil": {nil, false}} {
		if got := redirected(c.f); got != c.want {
			t.Errorf("%s: redirected = %v, cần %v", name, got, c.want)
		}
	}
}
