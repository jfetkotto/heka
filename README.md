# heka

**R**une **u**ses **n**o **e**lectron.

A selection-first modal text editor for the terminal, written in Go and
inspired by [Helix](https://helix-editor.com) and
[Mitos](https://github.com/mitos-editor/mitos).

It is at an early stage: it opens, edits and saves files, but has no syntax
highlighting, configuration or language servers yet. See the
[roadmap](docs/roadmap.md).

```sh
go run . file ...
```

The keys are much like those of Helix. `:w` writes and `:q` quits.
