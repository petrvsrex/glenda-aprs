//go:build !darwin && !freebsd && !netbsd && !openbsd && !linux && !plan9

package main

func ignoreTerminalDisconnectSignals() {}
