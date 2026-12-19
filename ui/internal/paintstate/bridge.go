// Package paintstate connects internal paint consumers across package boundaries.
package paintstate

// EqualOp is installed by paint. It compares recorded commands for the shadow.
var EqualOp func(a, b any) bool

// Transformed is installed by ui. It reads the current node transform.
var Transformed func(context any) bool

// TranslateOp is installed by paint. It translates the coordinates of a
// recorded command by dx and dy in logical pixels.
var TranslateOp func(op any, dx, dy float32) any
