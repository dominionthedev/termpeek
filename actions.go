package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

type pane struct {
	Size struct {
		Rows, Cols  int
		PixelWidth  int `json:"pixel_width"`
		PixelHeight int `json:"pixel_height"`
	} `json:"size"`
}

func (s *session) pane() (*pane, error) {
	out, err := s.output("wezterm", "cli", "--no-auto-start", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	var ps []pane
	if err := json.Unmarshal([]byte(out), &ps); err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, errors.New("terminal has no pane")
	}
	return &ps[0], nil
}

func (s *session) text(escapes bool) (string, error) {
	args := []string{"cli", "--no-auto-start", "get-text", "--pane-id", "0"}
	if escapes {
		args = append(args, "--escapes")
	}
	return s.output("wezterm", args...)
}

func (s *session) focus() error {
	_, err := s.output("xdotool", "windowfocus", "--sync", s.Window)
	return err
}

// press sends real X key events, so the terminal's own key encoding is
// part of what gets exercised.
func (s *session) press(keys string) error {
	if err := s.focus(); err != nil {
		return err
	}
	for _, st := range parseKeys(keys) {
		args := []string{"key", "--clearmodifiers", "--", st.key}
		if st.text != "" {
			args = []string{"type", "--delay", "8", "--", st.text}
		}
		if _, err := s.output("xdotool", args...); err != nil {
			return err
		}
	}
	return nil
}

// paste writes text straight to the pty: any Unicode, any length.
func (s *session) paste(text string) error {
	_, err := s.output("wezterm", "cli", "--no-auto-start", "send-text", "--no-paste", "--pane-id", "0", "--", text)
	return err
}

// click takes 1-based cell coordinates, matching what an editor reports.
func (s *session) click(col, row, button, count int) error {
	p, err := s.pane()
	if err != nil {
		return err
	}
	if col < 1 || row < 1 || col > p.Size.Cols || row > p.Size.Rows {
		return fmt.Errorf("cell %d,%d is outside the %dx%d screen", col, row, p.Size.Cols, p.Size.Rows)
	}
	if err := s.focus(); err != nil {
		return err
	}
	cw := float64(p.Size.PixelWidth) / float64(p.Size.Cols)
	ch := float64(p.Size.PixelHeight) / float64(p.Size.Rows)
	x := strconv.Itoa(int((float64(col) - 0.5) * cw))
	y := strconv.Itoa(int((float64(row) - 0.5) * ch))
	_, err = s.output("xdotool", "mousemove", "--window", s.Window, x, y,
		"sleep", "0.05", "click", "--repeat", strconv.Itoa(count), "--delay", "40", strconv.Itoa(button))
	return err
}

func (s *session) resize(cols, rows int) error {
	p, err := s.pane()
	if err != nil {
		return err
	}
	w := p.Size.PixelWidth / p.Size.Cols * cols
	h := p.Size.PixelHeight / p.Size.Rows * rows
	if _, err := s.output("xdotool", "windowsize", s.Window, strconv.Itoa(w), strconv.Itoa(h)); err != nil {
		return err
	}
	if !poll(5*time.Second, func() bool {
		p, err := s.pane()
		return err == nil && p.Size.Cols == cols && p.Size.Rows == rows
	}) {
		return errors.New("terminal did not take the new size")
	}
	return nil
}

func (s *session) shot(path string) error {
	cmd := exec.Command("import", "-window", s.Window, path)
	cmd.Env = s.env()
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("import: %w: %s", err, out)
	}
	return nil
}

func (s *session) waitFor(re *regexp.Regexp, limit time.Duration) error {
	var last string
	if poll(limit, func() bool {
		if t, err := s.text(false); err == nil {
			last = t
		}
		return re.MatchString(last)
	}) {
		return nil
	}
	return fmt.Errorf("timed out waiting for /%s/; screen was:\n%s", re, last)
}

// settle waits until the screen, colours included, stops changing.
func (s *session) settle(quiet, limit time.Duration) error {
	last, since := "\x00", time.Now()
	if poll(limit, func() bool {
		t, err := s.text(true)
		if err != nil || t != last {
			last, since = t, time.Now()
			return false
		}
		return time.Since(since) >= quiet
	}) {
		return nil
	}
	return errors.New("screen never settled")
}
