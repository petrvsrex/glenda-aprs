//go:build linux

package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Linux termios control bits. These values are part of the Linux UAPI and are
// shared by the ARM, ARM64, 386 and amd64 targets supported by this project.
const (
	linuxCRTSCTS uint32 = 0x80000000

	linuxCS5 uint32 = 0x00000000
	linuxCS6 uint32 = 0x00000010
	linuxCS7 uint32 = 0x00000020
	linuxCS8 uint32 = 0x00000030

	linuxCSTOPB uint32 = 0x00000040
	linuxCREAD  uint32 = 0x00000080
	linuxPARENB uint32 = 0x00000100
	linuxPARODD uint32 = 0x00000200
	linuxCLOCAL uint32 = 0x00000800
)

func openSerial(name string, cfg SerialConfig) (io.ReadWriteCloser, error) {
	f, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial device %q: %w", name, err)
	}
	fail := func(err error) (io.ReadWriteCloser, error) {
		_ = f.Close()
		return nil, err
	}

	baud, ok := linuxBaud(cfg.Baud)
	if !ok {
		return fail(fmt.Errorf("unsupported Linux baud rate %d", cfg.Baud))
	}

	fd := f.Fd()
	var term syscall.Termios
	if err := linuxIoctl(fd, syscall.TCGETS, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("read serial settings: %w", err))
	}

	// Configure a raw 8-bit-capable serial stream. The baud rate is encoded in
	// c_cflag on Linux; Ispeed/Ospeed are also populated for the Go Termios ABI.
	term.Iflag = 0
	term.Oflag = 0
	term.Lflag = 0
	term.Cflag = linuxCREAD | linuxCLOCAL | linuxCharSize(cfg.DataBits) | baud
	if cfg.StopBits == 2 {
		term.Cflag |= linuxCSTOPB
	}
	switch cfg.Parity {
	case "even":
		term.Cflag |= linuxPARENB
	case "odd":
		term.Cflag |= linuxPARENB | linuxPARODD
	}
	if cfg.RTSCTS {
		term.Cflag |= linuxCRTSCTS
	}
	term.Ispeed = baud
	term.Ospeed = baud
	term.Cc[syscall.VMIN] = 1
	term.Cc[syscall.VTIME] = 0

	if err := linuxIoctl(fd, syscall.TCSETS, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("configure serial port: %w", err))
	}

	// USB serial adapters differ in their modem-control support. If the active
	// TNC profile requires DTR or RTS, failure to control those lines is fatal;
	// otherwise adapters without modem-control support remain usable.
	var modemBits int32
	modemErr := linuxIoctl(fd, syscall.TIOCMGET, unsafe.Pointer(&modemBits))
	if modemErr == nil {
		if cfg.DTR {
			modemBits |= int32(syscall.TIOCM_DTR)
		} else {
			modemBits &^= int32(syscall.TIOCM_DTR)
		}
		if cfg.RTS {
			modemBits |= int32(syscall.TIOCM_RTS)
		} else {
			modemBits &^= int32(syscall.TIOCM_RTS)
		}
		if err := linuxIoctl(fd, syscall.TIOCMSET, unsafe.Pointer(&modemBits)); err != nil && (cfg.DTR || cfg.RTS) {
			return fail(fmt.Errorf("set modem-control lines: %w", err))
		}
	} else if cfg.DTR || cfg.RTS {
		return fail(fmt.Errorf("read modem-control lines: %w", modemErr))
	}

	return f, nil
}

func linuxCharSize(bits int) uint32 {
	switch bits {
	case 5:
		return linuxCS5
	case 6:
		return linuxCS6
	case 7:
		return linuxCS7
	default:
		return linuxCS8
	}
}

func linuxBaud(rate int) (uint32, bool) {
	// Linux termios baud encodings (CBAUD values), common to the supported
	// ARM, ARM64, 386 and amd64 Linux ABIs.
	values := map[int]uint32{
		50: 0x0001, 75: 0x0002, 110: 0x0003, 134: 0x0004,
		150: 0x0005, 200: 0x0006, 300: 0x0007, 600: 0x0008,
		1200: 0x0009, 1800: 0x000A, 2400: 0x000B, 4800: 0x000C,
		9600: 0x000D, 19200: 0x000E, 38400: 0x000F,
		57600: 0x1001, 115200: 0x1002, 230400: 0x1003,
	}
	v, ok := values[rate]
	return v, ok
}

func linuxIoctl(fd uintptr, request uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	runtime.KeepAlive(arg)
	if errno != 0 {
		return errno
	}
	return nil
}
