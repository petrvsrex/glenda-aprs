//go:build plan9

package main

// Plan 9 does not use Unix SIGHUP/SIGPIPE process signals.
func ignoreTerminalDisconnectSignals() {}
