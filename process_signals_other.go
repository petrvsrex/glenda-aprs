//go:build !darwin && !freebsd && !netbsd && !linux && !plan9

package main

func ignoreTerminalDisconnectSignals() {}
