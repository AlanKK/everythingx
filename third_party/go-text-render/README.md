# go-text/render with vertical hinting

A copy of [go-text/render](https://github.com/go-text/render) v0.2.1, the library Fyne draws text with.
The root `go.mod` selects this copy with a `replace` directive.

Changes to upstream:

- `hint.go` aligns the baseline and letter heights to whole pixels. Text is sharp at 100% display scaling.
- `DrawShapedRunAt` in `render.go` calls `hint.go`.
- Upstream tests and test fonts are removed.

Delete this directory and the `replace` directive after upstream adds vertical hinting.
