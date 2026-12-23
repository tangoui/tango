package corehook

// TrackNativeView marks a native view in a *ui.Context's current build.
// The returned predicate is valid on the UI thread after Frame, including
// when the view's scope was replayed or the whole tree was reused.
var TrackNativeView func(ctx any) func() bool
