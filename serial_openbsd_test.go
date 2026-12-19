//go:build openbsd

package main

import (
	"syscall"
	"testing"
)

func TestOpenBSDBaud(t *testing.T) {
	tests := []struct {
		rate int
		want uint32
	}{
		{50, uint32(syscall.B50)},
		{9600, uint32(syscall.B9600)},
		{19200, uint32(syscall.B19200)},
		{38400, uint32(syscall.B38400)},
		{57600, uint32(syscall.B57600)},
		{115200, uint32(syscall.B115200)},
		{230400, uint32(syscall.B230400)},
	}

	for _, tt := range tests {
		got, ok := openbsdBaud(tt.rate)
		if !ok {
			t.Errorf("openbsdBaud(%d): reported unsupported", tt.rate)
			continue
		}
		if got != tt.want {
			t.Errorf("openbsdBaud(%d) = %#x, want %#x", tt.rate, got, tt.want)
		}
	}

	if _, ok := openbsdBaud(12345); ok {
		t.Fatal("openbsdBaud(12345) unexpectedly supported")
	}
}

func TestOpenBSDCharSize(t *testing.T) {
	tests := []struct {
		bits int
		want uint32
	}{
		{5, 0x00000000},
		{6, 0x00000100},
		{7, 0x00000200},
		{8, 0x00000300},
	}

	for _, tt := range tests {
		if got := openbsdCharSize(tt.bits); got != tt.want {
			t.Errorf("openbsdCharSize(%d) = %#x, want %#x", tt.bits, got, tt.want)
		}
	}
}
