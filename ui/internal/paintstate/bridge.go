// Package paintstate connects internal paint consumers across package boundaries.
package paintstate

// EqualOp is installed by paint. It compares recorded commands for the shadow.
var EqualOp func(a, b any) bool

// Transformed is installed by ui. It reads the current node transform.
var Transformed func(context any) bool
