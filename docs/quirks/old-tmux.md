# The screen is jumbled inside older tmux

## Symptom

Scrolling leaves fragments of rows in the wrong places, and each
move adds more. Resizing the pane clears it until the next move. Seen with
tmux 2.7, the version on RHEL 8.

## Cause

heka draws through ultraviolet, which chooses control sequences from the
name in `TERM` alone. For `tmux*` and `screen*` it uses two that older tmux
silently ignores:

| Sequence | Does | In tmux |
|---|---|---|
| HPA, ``CSI n ` `` | move to column n | from 2.9 |
| SD, `CSI n T` | scroll down n lines | not in 2.7 to 3.0; in 3.4 |

Two more are for the underlines of errors and warnings. They do not jumble the
screen, but 2.7 reads them wrong:

| Sequence | Does | In tmux 2.7 |
|---|---|---|
| `CSI 4:3 m` | curly underline | ignored, so there is no underline |
| `CSI 58;2;r;g;b m` | colour of the underline | 58 is ignored, and the rest are attributes: 2 is dim, 5 blinks, 7 reverses |

The renderer only redraws what it believes has changed, so a lost sequence is
never put right.

`TERM=xterm-256color` is not a full workaround: it stops HPA but not SD.

## What heka does

`internal/term/compat.go` rewrites what the renderer sends, for every
terminal:

- HPA becomes CHA, `CSI n G`, which does the same.
- SD becomes n of RI, `ESC M`, as the renderer itself sends to a terminal it
  believes lacks SD. This relies on the cursor being on the top line of the
  scroll region, where the renderer puts it.

- `4:3` becomes `4;4:3`: a plain underline, and then the curly one where that is
  known.
- `58;2;r;g;b` becomes `58:2::r:g:b`, which 2.7 ignores as a whole.

There is no detection or setting: `TERM` does not give a version, and over
`ssh` it is all there is to go on.

## Checking

`TestRendererOutputIsCompatible` runs the real renderer and fails if either
sequence gets through. After updating ultraviolet, also compare
`tmux capture-pane -p` between tmux 2.7 (it builds from its release tarball)
and a new tmux, after scrolling a file up and down by lines and by half pages.

## When it can go

When ultraviolet stops sending both to `tmux*` and `screen*`. It still sends
them in `v0.0.0-20261204153200-39a299002c94`.
