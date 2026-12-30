package main

import (
	"reflect"
	"testing"
)

func TestParseKeys(t *testing.T) {
	cases := map[string][]step{
		"<Esc>:Foo 1<CR>": {{key: "Escape"}, {text: ":Foo 1"}, {key: "Return"}},
		"<C-w>l":          {{key: "ctrl+w"}, {text: "l"}},
		"<C-S-Up><F12>":   {{key: "ctrl+shift+Up"}, {key: "F12"}},
		"<C-\\><C-n>":     {{key: "ctrl+backslash"}, {key: "ctrl+n"}},
		"a < b > c":       {{text: "a < b > c"}},
		"<lt>CR>":         {{key: "less"}, {text: "CR>"}},
		"<leader>f":       {{text: "<leader>f"}},
	}
	for in, want := range cases {
		if got := parseKeys(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v, want %+v", in, got, want)
		}
	}
}
