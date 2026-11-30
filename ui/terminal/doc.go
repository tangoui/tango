// Package terminal is a terminal component: it connects a [Conn], the
// program end of a terminal such as a pseudo-terminal, to the emulator in
// ui/terminal/vt.
//
// [Terminal] owns the emulator and a read loop that feeds the program's
// output into it. The view locks the emulator with [Terminal.Lock] to
// draw it, and sends keys and pastes with [Terminal.Send].
//
// Options.OnEvent receives shell-integration events in terminal write order
// with the VT lock held. For OSC 633, the command line arrives independently
// as EventCommandLine. Applications can track elapsed time between command
// start and end events. Prompt navigation uses retained primary-screen rows.
//
// OSC 52 writes are allowed by default and reads are denied by default.
// [Options] lets applications require confirmation or change either policy.
// Use [ViewW.OnPaste] to add local paste confirmation. Link clicks require a
// modifier and an application callback, which can call sys/shell.OpenURL.
//
// [ViewWithAuxKeys] adds mobile controls above the terminal. Ctrl+Tab and
// Ctrl+Shift+Tab transfer keyboard focus out of the terminal. Esc remains a
// terminal key. [ViewW.AnnounceOutput] controls polite output announcements.
//
// Experimental: this package's API may change in any 0.x release (see docs/release.md, "API 稳定性").
package terminal
