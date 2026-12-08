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

`tab` switch pane · `j/k` move cursor/scroll · `]`/`[` next/prev file · `}`/`{` next/prev change ·
`f` toggle full file / hunks · `c` cycle context lines · `/` search · `n`/`p` next/prev match
(across all files; status shows "x of y in z files") · `esc` clear search · `h/l` horizontal scroll · `enter`/`z` collapse
folder · `<`/`>` resize list · `r` refresh · `?` help · `q` quit. Mouse wheel and clicks work too.

## Copying and commenting

The diff pane has a cursor line. `v` starts a line selection from it (or drag with the
mouse), `esc` drops it.

| key | does                                                                        |
|-----|-----------------------------------------------------------------------------|
| `v` | start / drop a line selection                                               |
| `y` | copy the selection as plain text — in the file list, copy the file path      |
| `Y` | copy it as a fenced diff block headed by its `path:start-end` reference      |
| `C` | write a comment on it and send comment + diff block to this session's agent  |

`y` copies to the system clipboard and, inside tmux, to the tmux paste buffer. Removed
lines are left out of a plain `y` — they aren't in the file any more — unless the
selection is nothing but removals.

`C` opens a prompt in the status bar; `enter` sends, `esc` abandons it. The agent
receives your comment followed by the selection as a ```` ```diff ```` block, pasted into
its prompt and submitted.

### Which agent

difftui looks for the agent in its *own tmux session* — the layout
[hydra](https://github.com/guimochila/hydra) creates, where a worktree's session holds a
shell, a `diff` window running difftui, and a window running the agent. It identifies the
agent pane from hydra's runtime state files, falling back to the pane's running command
(`claude`, `codex`, `aider`, …) when hydra isn't installed. Set `DIFFTUI_AGENT_PANE=%7` to
name the pane yourself.

## Flags

`--mode`, `--base`, `-n`, `--context`, `--full`, `--style` (any [chroma style](https://xyproto.github.io/splash/docs/)), `--no-mouse`.

Env: `DIFFTUI_AGENT_PANE` pins the tmux pane that `C` sends comments to.

For true colour in tmux, make sure your config has e.g.
`set -as terminal-features ",xterm-256color:RGB"`.
