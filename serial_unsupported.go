//go:build !darwin && !plan9 && !netbsd && !freebsd && !linux && !openbsd

package main

import (
	"fmt"
	"io"
)

func openSerial(_ string, _ SerialConfig) (io.ReadWriteCloser, error) {
	return nil, fmt.Errorf("serial backend is implemented for macOS, Linux, FreeBSD, NetBSD, OpenBSD and Plan 9/9front; current target is unsupported")
}
