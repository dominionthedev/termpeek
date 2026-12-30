# termpeek

Use and *see* a real terminal, headlessly.

termpeek runs WezTerm on a virtual display and lets a script, or an AI agent,
drive it the way a person does: press keys, click cells, scroll, resize, then
read the screen as text or take a screenshot. Colours, fonts, ligatures, Nerd
Font icons and mouse handling are the emulator's own, not an approximation.

```sh
termpeek start -config ~/.config/wezterm/wezterm.lua -- nvim init.lua
termpeek press ':vsplit<CR>'
termpeek settle                 # wait for the screen to stop changing
termpeek click 3 3              # column 3, row 3
termpeek shot out.png
termpeek stop
```

## Commands

| | |
|---|---|
| `start [flags] [-- cmd...]` | open a terminal: `-cols -rows -font-size -config -cwd` |
| `press KEYS` | real key events in Vim notation: `<C-w>l`, `<Esc>:w<CR>` |
| `type TEXT` | write any text straight to the pty |
| `click COL ROW` | click a cell, 1-based; `-button`, `-count` go first |
| `scroll up\|down COL ROW [N]` | mouse wheel over a cell |
| `resize COLS ROWS` | |
| `shot FILE.png` | screenshot |
| `text [-escapes]` | the screen as text |
| `wait [-timeout D] REGEX` | block until the screen matches; prints it if it never does |
| `settle [-quiet D]` | block until the screen stops changing |
| `status`, `stop` | |

`-s NAME` before the command (or `$TERMPEEK_SESSION`) runs several at once.

Your own `wezterm.lua` is loaded first, then the parts that need a GPU, a
compositor or a window manager are overridden (opacity, decorations, padding,
cursor blink), so screenshots are repeatable.

## Install

Linux only. Needs `wezterm`, `Xvfb`, `xdotool` and ImageMagick's `import`:

```sh
apt install xvfb xdotool imagemagick libegl1   # wezterm: wezterm.org/install/linux
go build -o ~/.local/bin/termpeek .
```

## Why not...

- **VHS** renders a pre-written script to a video; you can't look at the screen
  and decide what to do next.
- **`tmux capture-pane`** gives text, but no pixels, and can't click.

## License

MIT
