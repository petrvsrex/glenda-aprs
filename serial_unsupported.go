//go:build !darwin && !plan9 && !netbsd && !freebsd

package main

import (
	"fmt"
	"io"
)

func openSerial(name string, cfg SerialConfig) (io.ReadWriteCloser, error) {
	return nil, fmt.Errorf("serial backend is implemented for macOS, FreeBSD, NetBSD and Plan 9/9front; current target is unsupported")
}
