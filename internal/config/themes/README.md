# Themes that come with heka

Most are from Helix, at commit
[`ffcec2e`](https://github.com/helix-editor/helix/tree/ffcec2edeb996a0169ca50e5d3e707cf1a1fb4b4/runtime/themes),
some of them changed since: their status lines have the background of the
editor, as `ui.statusline` sets no `bg`. A theme that sets one gets that. They are under the Mozilla Public License 2.0 in
`licenses/helix.LICENSE`, but for `everforest_dark` and `everforest_light`,
which are under the licence in `licenses/everforest.LICENSE`.

These are not from Helix:

- `default` is heka's own.
- `everforest_dark_hard`, `everforest_dark_soft`, `everforest_light_hard` and
  `everforest_light_soft` have the colours of Everforest, under
  `licenses/everforest.LICENSE`.
- `inkbones_dark`, `inkbones_light`, `zenbones`, `zenbones_light` and
  `seoulbones_light` are based on Zenbones, under `licenses/zenbones.LICENSE`.

Any other theme of Helix works when copied to `~/.config/heka/themes`. Before
adding one here, look at its licence: `modus_*` and `zenburn` are under the GPL,
which heka, as one program with them, would have to be as well.
