//go:build openbsd

package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// OpenBSD defines CRTSCTS in sys/termios.h, but Go's syscall package does not
// currently export it. Keep the platform value local to this backend.
const openbsdCRTSCTS uint32 = 0x00010000

func openSerial(name string, cfg SerialConfig) (io.ReadWriteCloser, error) {
	f, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial device %q: %w", name, err)
	}
	fail := func(err error) (io.ReadWriteCloser, error) {
		_ = f.Close()
		return nil, err
	}

	baud, ok := openbsdBaud(cfg.Baud)
	if !ok {
		return fail(fmt.Errorf("unsupported OpenBSD baud rate %d", cfg.Baud))
	}

	fd := f.Fd()
	var term syscall.Termios
	if err := openbsdIoctl(fd, syscall.TIOCGETA, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("read serial settings: %w", err))
	}

	// Raw serial mode: no input/output/local processing, configurable framing,
	// and no software XON/XOFF flow control.
	term.Iflag = 0
	term.Oflag = 0
	term.Lflag = 0
	term.Cflag = uint32(syscall.CREAD|syscall.CLOCAL) | openbsdCharSize(cfg.DataBits)
	if cfg.StopBits == 2 {
		term.Cflag |= syscall.CSTOPB
	}
	switch cfg.Parity {
	case "even":
		term.Cflag |= syscall.PARENB
	case "odd":
		term.Cflag |= syscall.PARENB | syscall.PARODD
	}
	if cfg.RTSCTS {
		term.Cflag |= openbsdCRTSCTS
	}
	term.Ispeed, term.Ospeed = int32(baud), int32(baud)
	term.Cc[syscall.VMIN] = 1
	term.Cc[syscall.VTIME] = 0

	if err := openbsdIoctl(fd, syscall.TIOCSETA, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("configure serial port: %w", err))
	}

	// Set both modem-control lines explicitly where the adapter supports it.
	// If a TNC profile requires DTR or RTS, report unsupported modem control
	// rather than silently continuing with potentially incorrect line states.
	var modemBits int32
	modemErr := openbsdIoctl(fd, syscall.TIOCMGET, unsafe.Pointer(&modemBits))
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
		if err := openbsdIoctl(fd, syscall.TIOCMSET, unsafe.Pointer(&modemBits)); err != nil && (cfg.DTR || cfg.RTS) {
			return fail(fmt.Errorf("set modem-control lines: %w", err))
		}
	} else if cfg.DTR || cfg.RTS {
		return fail(fmt.Errorf("read modem-control lines: %w", modemErr))
	}

	return f, nil
}

func openbsdCharSize(bits int) uint32 {
	switch bits {
	case 5:
		return syscall.CS5
	case 6:
		return syscall.CS6
	case 7:
		return syscall.CS7
	default:
		return syscall.CS8
	}
}

func openbsdBaud(rate int) (uint32, bool) {
	values := map[int]uint32{
		50: syscall.B50, 75: syscall.B75, 110: syscall.B110, 134: syscall.B134,
		150: syscall.B150, 200: syscall.B200, 300: syscall.B300, 600: syscall.B600,
		1200: syscall.B1200, 1800: syscall.B1800, 2400: syscall.B2400, 4800: syscall.B4800,
		9600: syscall.B9600, 14400: syscall.B14400, 19200: syscall.B19200, 28800: syscall.B28800,
		38400: syscall.B38400, 57600: syscall.B57600, 76800: syscall.B76800,
		115200: syscall.B115200, 230400: syscall.B230400,
	}
	v, ok := values[rate]
	return v, ok
}

func openbsdIoctl(fd uintptr, request uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	runtime.KeepAlive(arg)
	if errno != 0 {
		return errno
	}
	return nil
}
