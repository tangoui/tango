// Package vt is the terminal emulator core of ui/terminal: it turns the
// bytes a program writes into screen state, and the keys and text the
// user types into the bytes the program reads. Of the ui packages it only
// uses ui/input, for key events, and it can be tested on its own.
//
// [Terminal] is the emulator: it feeds output through a [Parser] and
// applies the result to a [Screen], tracking the cursor, the modes, the
// title and which rows changed since the view last drew them.
//
// [Parser] implements the DEC ANSI parser state machine described by Paul
// Williams (vt100.net/emu/dec_ansi_parser), extended with UTF-8 decoding,
// ':' sub-parameters and BEL-terminated OSC strings. Runs of printable ASCII
// bypass the state machine and reach [Handler.PrintASCII] in one call.
//
// [Screen] holds the cell grid: the active rows plus a bounded scrollback,
// kept in one ring buffer of [Line] values so scrolling never copies
// cells. Each [Cell] stores a code point, a width and a 16-bit index into
// the screen's [StyleTable]. [Width] gives a character's cell width using
// xterm.js's rules and tables generated from the Unicode data files.
//
// [EncodeKey], [EncodeText] and [EncodePaste] encode keyboard input the
// way xterm.js does (legacy xterm sequences, bracketed paste).
//
// [Terminal.AppendState] emits a one-time replay prelude for a same-size
// [NewReplayTarget]. Use [Terminal.Write] for the prelude and for subsequent
// PTY bytes. Tango reserves DCS >1+z with a Base64 payload and ST terminator
// for version 1 replay chunks. An empty chunk ends the prelude. Ordinary
// terminals and completed replay targets ignore this private command.
// Hosts must supply the prelude from a trusted source before raw PTY output.
// An incompatible layout needs a new protocol version. Replay targets
// reject unknown versions before installing any state. The host may fall
// back to a fresh blank terminal and forward only subsequent PTY output.
// Replay preserves unfinished input and the frozen and live views during a
// synchronized output batch. [StateOptions] can limit retained history.
//
// Experimental: this package's API may change in any 0.x release (see
// docs/release.md, "API 稳定性").
package vt
