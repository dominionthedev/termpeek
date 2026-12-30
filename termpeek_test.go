package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

// Drives a real terminal end to end; skipped where one can't run, except
// in CI, where a skip would hide a broken install behind a green check.
func TestSession(t *testing.T) {
	for _, bin := range []string{"Xvfb", "wezterm-gui", "xdotool", "import"} {
		if _, err := exec.LookPath(bin); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatal("needs", bin)
			}
			t.Skip("needs", bin)
		}
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	s, err := start(startOpts{name: "test", cols: 80, rows: 24, cmd: []string{"bash", "--norc"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	if s, err = load("test"); err != nil || !s.running() {
		t.Fatalf("can't reattach: %v", err)
	}

	see := func(pattern string) {
		t.Helper()
		if err := s.waitFor(regexp.MustCompile(pattern), 5*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	do(s.press("echo $((6*7))<CR>"))
	see(`(?m)^42$`)
	do(s.paste("echo héllo→\n"))
	see(`(?m)^héllo→$`)

	// Ask for SGR mouse reports: the shell echoes what the click sends.
	do(s.press("clear; printf '\\033[?1000h\\033[?1006h'; cat -v<CR>"))
	do(s.settle(200*time.Millisecond, 5*time.Second))
	do(s.click(7, 5, 1, 1))
	see(`\[<0;7;5M`)
	if s.click(81, 1, 1, 1) == nil {
		t.Error("click outside the screen was accepted")
	}

	do(s.resize(100, 30))
	png := filepath.Join(t.TempDir(), "s.png")
	do(s.shot(png))
	if fi, err := os.Stat(png); err != nil || fi.Size() == 0 {
		t.Errorf("no screenshot: %v", err)
	}
	s.stop()
	if s.running() {
		t.Error("still running after stop")
	}
}
