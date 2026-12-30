// termpeek drives a real terminal emulator on a virtual display, so a
// script (or an AI agent) can use a TUI the way a person does and see
// exactly what a person would see.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const usage = `termpeek - use and see a real terminal, headlessly

usage: termpeek [-s session] <command> [args]

  start [flags] [-- cmd...]   open wezterm on a virtual display
        -cols N -rows N       size in cells (default 140x40)
        -font-size N          larger = sharper screenshots
        -config FILE          start from this wezterm.lua
        -cwd DIR
  press KEYS                  real key events, Vim notation: '<Esc>:w<CR>'
  type TEXT                   write any text straight to the pty
  click [flags] COL ROW       click a cell, 1-based (-button 3, -count 2)
  scroll up|down COL ROW [N]  mouse wheel over a cell
  resize COLS ROWS
  shot FILE.png               screenshot
  text [-escapes]             what is on screen, as text
  wait [-timeout D] REGEX     block until the screen matches
  settle [-quiet D]           block until the screen stops changing
  status | stop
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "termpeek:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	name := os.Getenv("TERMPEEK_SESSION")
	if name == "" {
		name = "default"
	}
	if len(args) >= 2 && args[0] == "-s" {
		name, args = args[1], args[2:]
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)

	if cmd == "start" {
		o := startOpts{name: name}
		fs.IntVar(&o.cols, "cols", 140, "columns")
		fs.IntVar(&o.rows, "rows", 40, "rows")
		fs.Float64Var(&o.fontSize, "font-size", 0, "font size")
		fs.StringVar(&o.config, "config", "", "base wezterm.lua")
		fs.StringVar(&o.cwd, "cwd", "", "working directory")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if o.cmd = fs.Args(); len(o.cmd) == 0 {
			sh := os.Getenv("SHELL")
			if sh == "" {
				sh = "/bin/sh"
			}
			o.cmd = []string{sh}
		}
		for _, p := range []*string{&o.config, &o.cwd} {
			if *p != "" {
				abs, err := filepath.Abs(*p)
				if err != nil {
					return err
				}
				*p = abs
			}
		}
		s, err := start(o)
		if err != nil {
			return err
		}
		fmt.Printf("session %q on display %s\n", s.Name, s.Display)
		return nil
	}

	s, err := load(name)
	if err != nil {
		return err
	}
	if cmd == "stop" {
		s.stop()
		return nil
	}
	if !s.running() {
		return fmt.Errorf("session %q has died; run: termpeek -s %s stop", name, name)
	}

	button := fs.Int("button", 1, "mouse button")
	count := fs.Int("count", 1, "click count")
	escapes := fs.Bool("escapes", false, "keep colour escapes")
	timeout := fs.Duration("timeout", 10*time.Second, "give up after")
	quiet := fs.Duration("quiet", 400*time.Millisecond, "how long unchanged counts as settled")
	// press/type take their argument verbatim: it may well start with "-".
	if cmd != "press" && cmd != "type" {
		if err := fs.Parse(args); err != nil {
			return err
		}
		args = fs.Args()
	}
	need := func(n int) error {
		if len(args) < n {
			return fmt.Errorf("%s: missing arguments (see termpeek help)", cmd)
		}
		return nil
	}
	ints := func(ss []string) ([]int, error) {
		var out []int
		for _, a := range ss {
			n, err := strconv.Atoi(a)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a number", cmd, a)
			}
			out = append(out, n)
		}
		return out, nil
	}

	switch cmd {
	case "press", "type", "shot", "wait":
		if err := need(1); err != nil {
			return err
		}
	case "click", "resize":
		if err := need(2); err != nil {
			return err
		}
	case "scroll":
		if err := need(3); err != nil {
			return err
		}
	}

	switch cmd {
	case "press":
		return s.press(strings.Join(args, " "))
	case "type":
		return s.paste(strings.Join(args, " "))
	case "click":
		n, err := ints(args[:2])
		if err != nil {
			return err
		}
		return s.click(n[0], n[1], *button, *count)
	case "scroll":
		wheel := map[string]int{"up": 4, "down": 5}[args[0]]
		if wheel == 0 {
			return fmt.Errorf("scroll: want up or down, got %q", args[0])
		}
		n, err := ints(args[1:])
		if err != nil {
			return err
		}
		if len(n) < 3 {
			n = append(n, 3)
		}
		return s.click(n[0], n[1], wheel, n[2])
	case "resize":
		n, err := ints(args[:2])
		if err != nil {
			return err
		}
		if n[0] < 1 || n[1] < 1 {
			return fmt.Errorf("resize: size must be positive")
		}
		return s.resize(n[0], n[1])
	case "shot":
		return s.shot(args[0])
	case "text":
		t, err := s.text(*escapes)
		fmt.Print(t)
		return err
	case "wait":
		re, err := regexp.Compile(args[0])
		if err != nil {
			return err
		}
		return s.waitFor(re, *timeout)
	case "settle":
		return s.settle(*quiet, *timeout)
	case "status":
		p, err := s.pane()
		if err != nil {
			return err
		}
		fmt.Printf("session %q: %dx%d cells, display %s, window %s\n", s.Name, p.Size.Cols, p.Size.Rows, s.Display, s.Window)
		return nil
	}
	return fmt.Errorf("unknown command %q (see termpeek help)", cmd)
}
