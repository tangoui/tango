# go-text/typesetting v0.3.5

This internal copy uses the upstream BSD 3-Clause license in `LICENSE`.
`font` keeps the encoded TrueType outlines and variation data. It decodes
individual glyphs into bounded caches. CFF uses the upstream charstring
interpreter with a bounded instance cache.

The local `harfbuzz` and `shaping` packages use the local font types because
v0.3.5 binds them to a concrete `*font.Face`. They also need the upstream
private Unicode data package. OpenType tables, CFF, language, bidi and
segmenter still come from the module declared in `go.mod`.
