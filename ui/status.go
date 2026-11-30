package ui

// Status names accepted wherever a component takes a status string:
// Alert, Message, Notification, Result, Badge.Status, Tag.Color and the
// Status of inputs (error, warning). They are untyped constants, so the
// plain strings keep working; the names give completion and catch typos
// at compile time.
//
//	ui.Alert(c, ui.StatusSuccess, "已保存")
//	ui.Input(c, &email).Status(ui.StatusError)
//
// Some components accept more values than these (Result also takes
// "403", "404" and "500"; Tag takes preset and hex colors); see each
// component's documentation.
const (
	StatusSuccess    = "success"
	StatusInfo       = "info"
	StatusWarning    = "warning"
	StatusError      = "error"
	StatusProcessing = "processing" // Badge.Status and Tag.Color
)
