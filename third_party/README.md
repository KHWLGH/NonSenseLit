# Dependencies and Attribution

NonSenseLit is built in pure Go (`CGO_ENABLED=0`) with no HTML, JavaScript,
WebView, or Electron runtime.

## Upstream Foundation — ArcMD

NonSenseLit is derived from [ArcMD](https://github.com/Ciao1019/ArcMD), licensed
under the MIT License, Copyright (c) 2026 ArcMD contributors. The full copyright
and MIT license notice are preserved in the root [`LICENSE`](../LICENSE).

## Native Window & UI Runtime — MyGo

NonSenseLit uses the `github.com/egoist/mygo` revision pinned in `go.mod` for
native windows, GPU UI primitives, text shaping, and system input transport. Its
module cache stays untouched. The Markdown editor (`internal/editor`) and
document model (`internal/document`) are implemented in pure Go with no vendored
editor component or TeX engine.

[MyGo source](https://github.com/egoist/mygo)

## Math Fonts — KaTeX (SIL OFL 1.1 & MIT)

The native formula renderer (`internal/tex` and `internal/editor/math.go`)
embeds six unmodified KaTeX TrueType font faces from KaTeX commit
`9b2280dee4acb4da7d866dbaccad120b00949c27` in `internal/editor/fonts/`:

- `KaTeX_Main-Regular.ttf`
- `KaTeX_Main-Bold.ttf`
- `KaTeX_Math-Italic.ttf`
- `KaTeX_Math-BoldItalic.ttf`
- `KaTeX_AMS-Regular.ttf`
- `KaTeX_Size1-Regular.ttf`

These fonts are licensed under the SIL Open Font License 1.1, with copyright
and Reserved Font Names retained in [`katex/OFL.txt`](katex/OFL.txt) and inside
the font metadata. KaTeX's upstream MIT notice is also retained in
[`katex/LICENSE`](katex/LICENSE); its JavaScript renderer is not included.

[KaTeX source](https://github.com/KaTeX/KaTeX)

## Image Figures, Formula Presentation & Editing Reference — Textus (MIT)

The image figures and missing-image recovery cards (`internal/editor/images.go`)
and formula presentation (`internal/editor/math.go`) follow Textus's image view,
missing-image cards, unboxed display math, source panel, and live preview
design, under the MIT License, Copyright (c) 2026 CatVinci Studio. Inline math,
clipboard formats, link popovers, image resizing, bracket pairing, footnotes,
and reading controls also reference Textus's behavior, implemented natively in
Go against NonSenseLit's own document model. Formula presentation was checked
against Textus commit `21dc743b84c5c8f518cfdc95c9654fe31b61507e`. The full MIT
notice is in [`textus/LICENSE`](textus/LICENSE).

[Textus source](https://github.com/CatVinci-Studio/Textus)

## Hand-Drawn Text Annotations — Opensource UI (MIT)

The hand-drawn text annotations (`internal/editor/annotate.go`) port Opensource
UI's `AnnotatedText`, under the MIT License, Copyright (c) 2026 Bidyut Kundu.
Its SVG paths are kept; its turbulence filter is replaced by a seeded
displacement of flattened strokes drawn natively. The full MIT notice is in
[`opensourceui/LICENSE`](opensourceui/LICENSE).

[Opensource UI source](https://github.com/bidyut10/opensourceui)

## Icons — Lucide (ISC)

Interface icons are from [Lucide](https://lucide.dev), licensed under the ISC
License. Attribution appears in `internal/app/icons.go`.
