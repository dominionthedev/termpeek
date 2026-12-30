package main

import (
	"fmt"
	"strings"
)

// step is one xdotool action: either literal text or a key chord.
type step struct {
	text string
	key  string
}

var named = map[string]string{
	"cr": "Return", "enter": "Return", "return": "Return",
	"esc": "Escape", "tab": "Tab", "space": "space", "bs": "BackSpace",
	"del": "Delete", "up": "Up", "down": "Down", "left": "Left", "right": "Right",
	"home": "Home", "end": "End", "pageup": "Prior", "pagedown": "Next",
	"insert": "Insert", "lt": "less", "bar": "bar", "bslash": "backslash",
}

var mods = map[string]string{"c": "ctrl", "s": "shift", "a": "alt", "m": "alt", "d": "super"}

// punctuation needs its X keysym name inside a chord ("ctrl+backslash").
var keysyms = map[string]string{
	"\\": "backslash", "/": "slash", "[": "bracketleft", "]": "bracketright",
	"-": "minus", "=": "equal", ",": "comma", ".": "period", ";": "semicolon",
	"'": "apostrophe", "`": "grave", " ": "space", "^": "asciicircum", "@": "at",
}

// parseKeys turns Vim notation ("<C-w>l:Foo<CR>") into ordered steps.
// A "<" that doesn't open a recognised key is typed literally.
func parseKeys(s string) []step {
	var out []step
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			out = append(out, step{text: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if end := strings.IndexByte(s[i+1:], '>'); end > 0 {
				if k, err := chord(s[i+1 : i+1+end]); err == nil {
					flush()
					out = append(out, step{key: k})
					i += end + 2
					continue
				}
			}
		}
		lit.WriteByte(s[i])
		i++
	}
	flush()
	return out
}

func chord(s string) (string, error) {
	var parts []string
	for len(s) > 2 && s[1] == '-' {
		m, ok := mods[strings.ToLower(s[:1])]
		if !ok {
			return "", fmt.Errorf("unknown modifier %q", s[:1])
		}
		parts = append(parts, m)
		s = s[2:]
	}
	low := strings.ToLower(s)
	switch {
	case named[low] != "":
		parts = append(parts, named[low])
	case len(low) >= 2 && low[0] == 'f' && strings.Trim(low[1:], "0123456789") == "":
		parts = append(parts, "F"+low[1:])
	case len(s) == 1 && len(parts) > 0:
		if k, ok := keysyms[s]; ok {
			s = k
		}
		parts = append(parts, s)
	default:
		return "", fmt.Errorf("unknown key %q", s)
	}
	return strings.Join(parts, "+"), nil
}
