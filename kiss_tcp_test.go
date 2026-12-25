package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestValidateKISSTCPAddress(t *testing.T) {
	tests := []struct {
		name    string
		address string
		wantErr bool
	}{
		{name: "hostname", address: "tnc.example.net:8001"},
		{name: "IPv4", address: "192.168.1.80:8001"},
		{name: "IPv6", address: "[2001:db8::1]:8001"},
		{name: "empty host", address: ":8001", wantErr: true},
		{name: "missing port", address: "192.168.1.80", wantErr: true},
		{name: "invalid port", address: "192.168.1.80:kiss", wantErr: true},
		{name: "zero port", address: "192.168.1.80:0", wantErr: true},
		{name: "large port", address: "192.168.1.80:65536", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateKISSTCPAddress(tt.address)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateKISSTCPAddress(%q) error = %v, wantErr %t", tt.address, err, tt.wantErr)
			}
		})
	}
}

func TestOpenKISSTCPExchangesKISSByteStream(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	serverErr := make(chan error, 1)
	wantFromClient := EncodeKISS(0, KISSDataFrame, []byte{0x01, KISSFEND, 0x02, KISSFESC})
	wantToClient := EncodeKISS(0, KISSDataFrame, []byte{0x10, 0x20, 0x30})

	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverErr <- acceptErr
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

		got := make([]byte, len(wantFromClient))
		if _, readErr := io.ReadFull(conn, got); readErr != nil {
			serverErr <- readErr
			return
		}
		if !bytes.Equal(got, wantFromClient) {
			serverErr <- fmt.Errorf("server received % X, want % X", got, wantFromClient)
			return
		}

		// Write the frame in pieces to exercise KISS framing over a TCP stream.
		mid := len(wantToClient) / 2
		if _, writeErr := conn.Write(wantToClient[:mid]); writeErr != nil {
			serverErr <- writeErr
			return
		}
		if _, writeErr := conn.Write(wantToClient[mid:]); writeErr != nil {
			serverErr <- writeErr
			return
		}
		serverErr <- nil
	}()

	client, err := openKISSTCP(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if tcpConn, ok := client.(*net.TCPConn); ok {
		_ = tcpConn.SetDeadline(time.Now().Add(3 * time.Second))
	}

	if _, err := client.Write(wantFromClient); err != nil {
		t.Fatal(err)
	}
	frame, err := NewKISSDecoder(client).ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if frame.Port != 0 || frame.Command != KISSDataFrame || !bytes.Equal(frame.Data, []byte{0x10, 0x20, 0x30}) {
		t.Fatalf("decoded frame = %#v", frame)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

func TestNextKISSTCPBackoff(t *testing.T) {
	got := time.Second
	for _, want := range []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second} {
		got = nextKISSTCPBackoff(got)
		if got != want {
			t.Fatalf("nextKISSTCPBackoff() = %s, want %s", got, want)
		}
	}
}
