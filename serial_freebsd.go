//go:build freebsd

package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const freebsdCRTSCTS uint32 = 0x00030000

func openSerial(name string, cfg SerialConfig) (io.ReadWriteCloser, error) {
	f, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial device %q: %w", name, err)
	}
	fail := func(err error) (io.ReadWriteCloser, error) {
		_ = f.Close()
		return nil, err
	}
	baud, ok := freebsdBaud(cfg.Baud)
	if !ok {
		return fail(fmt.Errorf("unsupported FreeBSD baud rate %d", cfg.Baud))
	}
	fd := f.Fd()
	var term syscall.Termios
	if err := freebsdIoctl(fd, syscall.TIOCGETA, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("read serial settings: %w", err))
	}
	term.Iflag, term.Oflag, term.Lflag = 0, 0, 0
	term.Cflag = uint32(syscall.CREAD|syscall.CLOCAL) | freebsdCharSize(cfg.DataBits)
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
		term.Cflag |= freebsdCRTSCTS
	}
	term.Ispeed, term.Ospeed = baud, baud
	term.Cc[syscall.VMIN] = 1
	term.Cc[syscall.VTIME] = 0
	if err := freebsdIoctl(fd, syscall.TIOCSETA, unsafe.Pointer(&term)); err != nil {
		return fail(fmt.Errorf("configure serial port: %w", err))
	}
	// Explicitly set both modem-control lines where the adapter supports it.
	// Profiles which need an asserted line (notably the TH-D72) fail clearly
	// when the driver cannot control modem lines. Profiles with both lines off
	// may still work with USB adapters that do not implement TIOCMGET/TIOCMSET.
	var modemBits int32
	modemErr := freebsdIoctl(fd, syscall.TIOCMGET, unsafe.Pointer(&modemBits))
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
		if err := freebsdIoctl(fd, syscall.TIOCMSET, unsafe.Pointer(&modemBits)); err != nil && (cfg.DTR || cfg.RTS) {
			return fail(fmt.Errorf("set modem-control lines: %w", err))
		}
	} else if cfg.DTR || cfg.RTS {
		return fail(fmt.Errorf("read modem-control lines: %w", modemErr))
	}
	return f, nil
}

func freebsdCharSize(bits int) uint32 {
	switch bits {
	case 5:
		return 0x00000000
	case 6:
		return 0x00000100
	case 7:
		return 0x00000200
	default:
		return 0x00000300
	}
}

func freebsdBaud(rate int) (uint32, bool) {
	values := map[int]uint32{
		50: syscall.B50, 75: syscall.B75, 110: syscall.B110, 134: syscall.B134,
		150: syscall.B150, 200: syscall.B200, 300: syscall.B300, 600: syscall.B600,
		1200: syscall.B1200, 1800: syscall.B1800, 2400: syscall.B2400, 4800: syscall.B4800,
		9600: syscall.B9600, 19200: syscall.B19200, 38400: syscall.B38400,
		57600: syscall.B57600, 115200: syscall.B115200, 230400: syscall.B230400,
	}
	v, ok := values[rate]
	return v, ok
}

func freebsdIoctl(fd uintptr, request uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	runtime.KeepAlive(arg)
	if errno != 0 {
		return errno
	}
	return nil
}
