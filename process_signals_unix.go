//go:build darwin || freebsd || netbsd || openbsd || linux

package main

import (
	"os/signal"
	"syscall"
)

// ignoreTerminalDisconnectSignals keeps the monitor alive when an interactive
// terminal or SSH session disappears. Writes to closed stdout/stderr then
// return errors instead of terminating the process through SIGPIPE.
func ignoreTerminalDisconnectSignals() {
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
}
