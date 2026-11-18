# difftui

A terminal git diff viewer built for tmux. File list on the left (grouped by folder),
syntax-highlighted diff on the right with add/remove shown as background colours.

```sh
go install github.com/hassaanakram/difftui@latest   # or: go build -o difftui .
difftui                 # diff against the base branch
difftui --mode push     # what you'd push
difftui --mode commits -n 3
```

## Modes (switch at runtime with `1`–`4`, or `m` to switch to the next mode)

| key | mode        | compares                                                         |
|-----|-------------|------------------------------------------------------------------|
| `1` | base        | merge-base with base branch → working tree (incl. uncommitted)   |
| `2` | commits     | `HEAD~N` → `HEAD`; `+`/`-` changes N                             |
| `3` | push        | upstream (`@{u}`, or `origin/<branch>`) → working tree           |
| `4` | uncommitted | `HEAD` → working tree                                            |

Working-tree modes include untracked files. The base branch is auto-detected
(`origin/HEAD`, then `origin/main`, `origin/master`, `main`, `master`, …) or set with `--base`.

## Keys

`tab` switch pane · `j/k` move/scroll · `]`/`[` next/prev file · `}`/`{` next/prev change ·
`f` toggle full file / hunks · `c` cycle context lines · `/` search · `n`/`p` next/prev match
(across all files; status shows "x of y in z files") · `esc` clear search · `h/l` horizontal scroll · `enter`/`z` collapse
folder · `<`/`>` resize list · `r` refresh · `?` help · `q` quit. Mouse wheel and clicks work too.

## Flags

`--mode`, `--base`, `-n`, `--context`, `--full`, `--style` (any [chroma style](https://xyproto.github.io/splash/docs/)), `--no-mouse`.

For true colour in tmux, make sure your config has e.g.
`set -as terminal-features ",xterm-256color:RGB"`.
