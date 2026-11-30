# Differences from xterm.js

The M2 Vim and tmux reference captures omit client-side dynamic color,
XTGETTCAP, and XTVERSION replies. The corresponding replay cases filter
those replies when comparing the original snapshots. TestOSCColors and
TestXTermVersionAndTermcap check their wire formats separately.

The Neovim capture uses a headless xterm.js bridge that answers the
initial Kitty query to enable Neovim's enhanced input path. The reference
snapshot generator itself omits Kitty, OSC color and XTGETTCAP replies
and replies to DECRQSS SGR, which Tango ignores. The Neovim replay checks
the screen and the shared replies. The Kitty, color and terminal
capability unit tests check the additional Tango replies directly.

The replay reference is headless xterm.js 6.0.0 with
`@xterm/addon-unicode-graphemes` 0.4.0 (Unicode version `15-graphemes`);
see `../../internal/refgen/README.md`. These are the places where
`vt.Terminal` deliberately does something else. The replay samples avoid
them, so `TestReplay` stays exact; unit tests in `terminal_test.go` and
`screen_test.go` pin Tango's behaviour.

Found while building the replay test (2026-11-14). Columns: what xterm.js
does, what Tango does, and why.

## Sequences

| # | Case | xterm.js | Tango | Reason |
|---|---|---|---|---|
| 1 | Cursor position report (`CSI 6 n`) while a wrap is pending, e.g. after filling an 80-column row | Column `cols+1` (`ESC [ y ; 81 R`), outside the screen | Column `cols` (`ESC [ y ; 80 R`) | xterm.js leaks its internal "x == cols" pending-wrap state. The cursor is drawn on, and DEC defines it as being on, the last column; xterm reports that column. A reply outside the screen can confuse programs that use CPR to measure the screen. |
| 2 | Colon RGB with exactly three values, `38:2:r:g:b` | Reads it as `38:2:cs:r:g` with blue missing: `38:2:1:2:3` is RGB(2,3,0) | RGB(r,g,b); `38:2:cs:r:g:b` (six or more parts) and `38:2::r:g:b` are read as in xterm.js | ITU T.416 puts a color space id first, but programs emit the short form too, and Ghostty (`src/terminal/sgr.zig`: three colons mean r:g:b, four mean cs:r:g:b), foot and WezTerm (both accept the colon form with or without the color space) read it as r:g:b by counting the parts. xterm.js's reading turns ordinary colors into wrong ones. |

Sequences xterm.js answers that M1 does not implement at all (DA2
`CSI > c`, DECSTBM, the alternate screen and the other M2 features) are
kept out of the samples rather than listed here; they arrive with their
milestones.

## Character widths and grapheme clusters

Tango's widths come from Unicode 15.1 with xterm.js's per-code-point
rules (`width_table.go`, `internal/widthgen`). Comparing `vt.Width` with
the reference for every code point led to three fixes in Tango, which
now matches it: U+00AD SOFT HYPHEN is width 1, U+2028/U+2029 (and
unassigned U+2065) are width 1, and the regional indicators
U+1F1E6–U+1F1FF are width 1 each. What remains:

| # | Case | xterm.js (graphemes addon) | Tango | Reason |
|---|---|---|---|---|
| 5 | Format characters whose Grapheme_Cluster_Break is Control: U+061C, U+180E, U+200B, U+200E–U+200F, U+202A–U+202E, U+2060–U+2064, U+2066–U+206F, U+FEFF after text, U+FFF9–U+FFFB, U+13430–U+13440, U+1BCA0–U+1BCA3, U+1D173–U+1D17A, U+E0001 | A cell of width 1 of their own even right after a character (the graphemes provider gives every non-joining code point at least width 1) | Width 0, joined to the character printed just before them; only with nothing to join (after a control or control sequence, see below) do they take a cell, as in xterm.js | They are invisible format controls; xterm.js's own unicode11 provider, wcwidth and other terminals give them no cell. A zero-width space taking a column breaks alignment of text that contains it. |
| 6 | Characters assigned or changed in Unicode 14.0–15.1 | Widths from the addon's older tables: new wide characters (U+2FFC–U+2FFF, U+31EF, U+1AFF0–U+1AFFE, U+1B11F–U+1B122, U+1B132, U+1B155, U+1F6DC–U+1F6DF, U+1F7F0, U+1F979, U+1F9CC, U+1FA75–U+1FA88, U+1FAA9–U+1FAF8) are 1; new combining marks and format characters (U+0890–U+0891, U+0898–U+089F, U+08CA–U+08D2, U+0C3C, U+0ECE, U+180F, U+1AC1–U+1ACE, U+1DFA, U+10EFD–U+10EFF, U+10F82–U+10F85, U+11070, U+11073–U+11074, U+110C2, U+11241, U+11F00–U+11F01, U+11F36–U+11F42, U+13447–U+13455, U+1CF00–U+1CF46, U+1E08F, U+1E2AE, U+1E4EC–U+1E4EF) are 1 | Unicode 15.1: wide characters 2, marks 0 | Ruling R4: Tango follows Unicode 15.1 data with xterm.js's rules; the addon's data is older than its name suggests. |

M2 adds streaming grapheme segmentation and primary-buffer column reflow.
`TestGraphemeStreamingColumns` covers emoji and script clusters.
`reflow_history.ops` compares shrink and grow against headless xterm.js.

Matched after review: a zero-width code point joins
only the character printed immediately before it; after a control, an
escape or control sequence (including SGR and cursor movement) or at the
start of a row it takes a cell of its own (two for U+FE0F), and U+FEFF is
dropped, all as in xterm.js (`marks.vt`). SGR color values above 255 wrap
modulo 256 and unknown color kinds skip a fixed number of parameters, as
in xterm.js (`sgr.vt`).

To re-check widths after changing `widthgen`, compare `vt.Width` with the
reference's `unicodeService.wcwidth` and `charProperties(cp, 0)` for every
code point (a throwaway script; the list above is its output, grouped).
