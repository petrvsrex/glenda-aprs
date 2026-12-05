//go:build linux

package main

import "testing"

func TestLinuxBaud(t *testing.T) {
	tests := []struct {
		rate int
		want uint32
	}{
		{50, 0x0001},
		{9600, 0x000D},
		{19200, 0x000E},
		{38400, 0x000F},
		{57600, 0x1001},
		{115200, 0x1002},
		{230400, 0x1003},
	}

	for _, tt := range tests {
		got, ok := linuxBaud(tt.rate)
		if !ok {
			t.Errorf("linuxBaud(%d): reported unsupported", tt.rate)
			continue
		}
		if got != tt.want {
			t.Errorf("linuxBaud(%d) = %#x, want %#x", tt.rate, got, tt.want)
		}
	}

	if _, ok := linuxBaud(12345); ok {
		t.Fatal("linuxBaud(12345) unexpectedly supported")
	}
}

func TestLinuxCharSize(t *testing.T) {
	tests := []struct {
		bits int
		want uint32
	}{
		{5, linuxCS5},
		{6, linuxCS6},
		{7, linuxCS7},
		{8, linuxCS8},
	}

	for _, tt := range tests {
		if got := linuxCharSize(tt.bits); got != tt.want {
			t.Errorf("linuxCharSize(%d) = %#x, want %#x", tt.bits, got, tt.want)
		}
	}
}
