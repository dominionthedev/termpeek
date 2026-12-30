package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// session is everything needed to reattach to a running terminal from a
// later invocation; it is persisted as <dir>/session.json.
type session struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	Display string `json:"display"`
	XvfbPID int    `json:"xvfb_pid"`
	TermPID int    `json:"term_pid"`
	Window  string `json:"window"`
	Socket  string `json:"socket"`
}

type startOpts struct {
	name, config, cwd string
	cols, rows        int
	fontSize          float64
	cmd               []string
}

func sessionDir(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("invalid session name %q", name)
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "termpeek", name), nil
}

func load(name string) (*session, error) {
	dir, err := sessionDir(name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		return nil, fmt.Errorf("no session %q (start one with: termpeek start)", name)
	}
	s := &session{}
	return s, json.Unmarshal(raw, s)
}

// alive also checks the executable name, so a recycled pid is never
// mistaken for (or killed as) one of ours.
func alive(pid int, exe string) bool {
	if pid <= 0 {
		return false
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	return err == nil && strings.Contains(string(bytes.SplitN(raw, []byte{0}, 2)[0]), exe)
}

func (s *session) running() bool {
	return alive(s.TermPID, "wezterm") && alive(s.XvfbPID, "Xvfb")
}

func (s *session) env() []string {
	return append(os.Environ(),
		"DISPLAY="+s.Display,
		"WEZTERM_UNIX_SOCKET="+s.Socket,
		"XDG_RUNTIME_DIR="+filepath.Join(s.Dir, "run"),
	)
}

func (s *session) output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = s.env()
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(errb.String()))
	}
	return string(out), nil
}

// configFor layers what a headless capture needs on top of the user's own
// wezterm config: their font, colours and features survive; anything that
// needs a GPU, a compositor or a window manager doesn't.
func configFor(o startOpts) string {
	base := "local ok, c = true, wezterm.config_builder()\n"
	if o.config != "" {
		base = fmt.Sprintf("local ok, c = pcall(dofile, %q)\nif not ok then error(c) end\n", o.config)
	}
	font := ""
	if o.fontSize > 0 {
		font = fmt.Sprintf("c.font_size = %g\n", o.fontSize)
	}
	return "local wezterm = require('wezterm')\n" + base + fmt.Sprintf(`c.front_end = 'Software'
c.window_background_opacity = 1.0
c.window_decorations = 'NONE'
c.window_padding = { left = 0, right = 0, top = 0, bottom = 0 }
c.enable_tab_bar = false
c.enable_wayland = false
c.check_for_updates = false
c.automatically_reload_config = false
c.window_close_confirmation = 'NeverPrompt'
c.exit_behavior = 'Hold'
c.adjust_window_size_when_changing_font_size = false
c.cursor_blink_rate = 0
c.default_cwd = nil
c.initial_cols = %d
c.initial_rows = %d
%sreturn c
`, o.cols, o.rows, font)
}

func start(o startOpts) (_ *session, err error) {
	for _, bin := range []string{"Xvfb", "wezterm-gui", "wezterm", "xdotool", "import"} {
		if _, e := exec.LookPath(bin); e != nil {
			return nil, fmt.Errorf("missing dependency: %s", bin)
		}
	}
	dir, err := sessionDir(o.name)
	if err != nil {
		return nil, err
	}
	if old, e := load(o.name); e == nil {
		if old.running() {
			return nil, fmt.Errorf("session %q is already running", o.name)
		}
		old.stop()
	}
	if err = os.MkdirAll(filepath.Join(dir, "run"), 0o700); err != nil {
		return nil, err
	}
	s := &session{Name: o.name, Dir: dir}
	defer func() {
		if err != nil {
			s.stop()
		}
	}()

	if err = s.startXvfb(); err != nil {
		return nil, err
	}
	if err = s.startTerm(o); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return s, os.WriteFile(filepath.Join(dir, "session.json"), raw, 0o600)
}

func (s *session) startXvfb() error {
	// -displayfd lets the server pick a free display number itself,
	// rather than us probing for one and racing somebody else.
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	cmd := exec.Command("Xvfb", "-displayfd", "3", "-screen", "0", "5120x2880x24", "-nolisten", "tcp")
	cmd.ExtraFiles = []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	w.Close()
	if err != nil {
		return err
	}
	s.XvfbPID = cmd.Process.Pid
	go cmd.Wait()
	line := make([]byte, 16)
	n, err := r.Read(line)
	if err != nil && !errors.Is(err, io.EOF) || n == 0 {
		return errors.New("Xvfb did not start")
	}
	s.Display = ":" + strings.TrimSpace(string(line[:n]))
	return nil
}

func (s *session) startTerm(o startOpts) error {
	conf := filepath.Join(s.Dir, "wezterm.lua")
	if err := os.WriteFile(conf, []byte(configFor(o)), 0o600); err != nil {
		return err
	}
	logPath := filepath.Join(s.Dir, "wezterm.log")
	logf, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logf.Close()

	args := []string{"--config-file", conf, "start", "--always-new-process"}
	if o.cwd != "" {
		args = append(args, "--cwd", o.cwd)
	}
	cmd := exec.Command("wezterm-gui", append(append(args, "--"), o.cmd...)...)
	cmd.Env = s.env()
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.TermPID = cmd.Process.Pid
	go cmd.Wait()
	s.Socket = filepath.Join(s.Dir, "run", "wezterm", "gui-sock-"+strconv.Itoa(s.TermPID))

	ready := poll(20*time.Second, func() bool {
		if s.Window == "" {
			out, err := s.output("xdotool", "search", "--onlyvisible", "--class", "wezterm")
			if err != nil {
				return false
			}
			s.Window = strings.Fields(out)[0]
		}
		_, err := s.pane()
		return err == nil
	})
	if !ready {
		tail, _ := os.ReadFile(logPath)
		return fmt.Errorf("wezterm did not come up:\n%s", tail)
	}
	return nil
}

func (s *session) stop() {
	for _, p := range []struct {
		pid int
		exe string
	}{{s.TermPID, "wezterm"}, {s.XvfbPID, "Xvfb"}} {
		if !alive(p.pid, p.exe) {
			continue
		}
		syscall.Kill(p.pid, syscall.SIGTERM)
		if !poll(2*time.Second, func() bool { return !alive(p.pid, p.exe) }) {
			syscall.Kill(p.pid, syscall.SIGKILL)
		}
	}
	os.RemoveAll(s.Dir)
}

func poll(limit time.Duration, done func() bool) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if done() {
			return true
		}
	}
	return false
}
