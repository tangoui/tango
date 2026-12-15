// Package reactive implements the per-window dependency graph for signals.
//
// A graph and its dependency edges belong to one goroutine. Source writes
// and Post can run on any goroutine. Each graph reads its own snapshots of
// shared sources and refreshes them when it drains its inbox.
package reactive
