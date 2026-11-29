package main

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func TestKISSEscapesRoundTrip(t *testing.T) {
	payload := []byte{0x01, KISSFEND, 0x02, KISSFESC, 0x03}
	encoded := EncodeKISS(0, KISSDataFrame, payload)
	frame, err := NewKISSDecoder(bytes.NewReader(encoded)).ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if frame.Port != 0 || frame.Command != KISSDataFrame {
		t.Fatalf("unexpected KISS header: port=%d command=%d", frame.Port, frame.Command)
	}
	if !bytes.Equal(frame.Data, payload) {
		t.Fatalf("payload mismatch: got % X, want % X", frame.Data, payload)
	}
}

func TestParseUserSampleFrame(t *testing.T) {
	// The address/header bytes and payload are from the sample frame shared
	// during the TH-D72 test. The first two C0 bytes are KISS delimiters and
	// are not part of the AX.25 packet passed to ParseAX25.
	raw, err := hex.DecodeString("82A08C929260E0A0886496404068AE92888A624062AE92888A64406303F03A48616C6C6F2074657374203132337B4431373031")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseAX25(raw)
	if err != nil {
		t.Fatal(err)
	}
	line := p.APRSLine()
	if !strings.Contains(line, "Hallo test 123{D1701") {
		t.Fatalf("APRS payload missing from output: %q", line)
	}
}

func TestDecoderSkipsNoiseAndEmptyFrames(t *testing.T) {
	payload := []byte{0x12, 0x34}
	wire := append([]byte{0x55, 0x66, KISSFEND, KISSFEND}, EncodeKISS(0, 0, payload)[1:]...)
	frame, err := NewKISSDecoder(bytes.NewReader(wire)).ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(frame.Data, payload) {
		t.Fatalf("got % X, want % X", frame.Data, payload)
	}
}
