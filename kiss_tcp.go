package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	kissTCPDialTimeout = 10 * time.Second
	kissTCPKeepAlive   = 30 * time.Second
)

// validateKISSTCPAddress checks the host:port form accepted by -kiss-tcp.
// SplitHostPort also handles bracketed IPv6 addresses.
func validateKISSTCPAddress(address string) error {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil {
		return fmt.Errorf("expected host:port, got %q: %w", address, err)
	}
	if host == "" {
		return errors.New("host must not be empty")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port must be an integer between 1 and 65535, got %q", portText)
	}
	return nil
}

// openKISSTCP opens a raw TCP connection carrying a KISS byte stream. KISS
// framing is handled by KISSDecoder and is independent of the transport.
func openKISSTCP(address string) (io.ReadWriteCloser, error) {
	if err := validateKISSTCPAddress(address); err != nil {
		return nil, err
	}

	dialer := net.Dialer{
		Timeout:   kissTCPDialTimeout,
		KeepAlive: kissTCPKeepAlive,
	}
	conn, err := dialer.Dial("tcp", strings.TrimSpace(address))
	if err != nil {
		return nil, err
	}
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		// KISS frames are small; avoid delaying packet writes behind Nagle's
		// algorithm. Keepalive is configured by the Dialer above.
		_ = tcpConn.SetNoDelay(true)
	}
	return conn, nil
}

func nextKISSTCPBackoff(current time.Duration) time.Duration {
	current *= 2
	if current > 30*time.Second {
		return 30 * time.Second
	}
	return current
}
