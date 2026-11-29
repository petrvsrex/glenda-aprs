package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func uiPacket(source, destination string, digis []AX25Address, payload string) AX25Packet {
	src, _ := ParseAX25Call(source)
	dst, _ := ParseAX25Call(destination)
	return AX25Packet{Source: src, Destination: dst, Digipeaters: digis, Control: 0x03, PID: 0xF0, Payload: []byte(payload)}
}

func TestPrepareRFPacketForAPRSISAddsQAO(t *testing.T) {
	packet := uiPacket("PA3XYZ-9", "APRS", []AX25Address{{Callsign: "WIDE1", SSID: 1}}, "!5157.38N/00543.20E-Test")
	got, ok := PrepareRFPacketForAPRSIS(packet, "PD2K-2")
	if !ok {
		t.Fatal("expected ordinary RF packet to be gated")
	}
	want := "PA3XYZ-9>APRS,WIDE1-1,qAO,PD2K-2:!5157.38N/00543.20E-Test"
	if got != want {
		t.Fatalf("gated line = %q, want %q", got, want)
	}
}

func TestPrepareRFPacketForAPRSISStripsThirdPartyWrapper(t *testing.T) {
	packet := uiPacket("IGATE-1", "APRS", nil, "}N0CALL>APRS,WIDE1-1:!5157.38N/00543.20E-Test")
	got, ok := PrepareRFPacketForAPRSIS(packet, "PD2K-2")
	if !ok {
		t.Fatal("expected eligible third-party packet to be gated")
	}
	want := "N0CALL>APRS,WIDE1-1,qAO,PD2K-2:!5157.38N/00543.20E-Test"
	if got != want {
		t.Fatalf("gated third-party line = %q, want %q", got, want)
	}
}

func TestPrepareRFPacketForAPRSISRejectsLoopAndQueryPackets(t *testing.T) {
	tests := []struct {
		name   string
		packet AX25Packet
	}{
		{"own source", uiPacket("PD2K-2", "APRS", nil, "!5157.38N/00543.20E-Test")},
		{"query", uiPacket("N0CALL", "APRS", nil, "?APRSP")},
		{"TCPIP path", uiPacket("N0CALL", "APRS", []AX25Address{{Callsign: "TCPIP"}}, "!5157.38N/00543.20E-Test")},
		{"NOGATE path", uiPacket("N0CALL", "APRS", []AX25Address{{Callsign: "NOGATE"}}, "!5157.38N/00543.20E-Test")},
		{"RFONLY path", uiPacket("N0CALL", "APRS", []AX25Address{{Callsign: "RFONLY"}}, "!5157.38N/00543.20E-Test")},
		{"TCPXX path", uiPacket("N0CALL", "APRS", []AX25Address{{Callsign: "TCPXX"}}, "!5157.38N/00543.20E-Test")},
		{"third-party from internet", uiPacket("IGATE-1", "APRS", nil, "}N0CALL>APRS,TCPIP,IGATE-1*:!5157.38N/00543.20E-Test")},
		{"already q construct", uiPacket("N0CALL", "APRS", []AX25Address{{Callsign: "qAO"}}, "!5157.38N/00543.20E-Test")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if line, ok := PrepareRFPacketForAPRSIS(test.packet, "PD2K-2"); ok {
				t.Fatalf("unexpectedly gated packet: %s", line)
			}
		})
	}
}

func TestAPRSISBeaconUsesTCPIPStarAndRoleSymbols(t *testing.T) {
	line, err := APRSISBeaconLine("PD2K-2", "APGLEN", 51.95633, 5.72, 'R', '&', "glenda-aprs")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, "PD2K-2>APGLEN,TCPIP*:") {
		t.Fatalf("own APRS-IS beacon has wrong header: %q", line)
	}
	if strings.Contains(line, "qAO") {
		t.Fatalf("own beacon must not use qAO: %q", line)
	}
}

func TestAutomaticBeaconSymbols(t *testing.T) {
	tests := []struct {
		digi, igate bool
		want        string
	}{
		{false, false, "/-"},
		{true, false, "1#"},
		{false, true, "R&"},
		{true, true, "I#"},
	}
	for _, test := range tests {
		table, symbol := AutomaticBeaconSymbol(test.digi, test.igate)
		if got := string([]byte{table, symbol}); got != test.want {
			t.Errorf("AutomaticBeaconSymbol(%t,%t) = %q, want %q", test.digi, test.igate, got, test.want)
		}
	}
}

func TestAutomaticBeaconSymbolsProduceValidBeaconFrames(t *testing.T) {
	for _, role := range []struct {
		digi, igate bool
		want        string
	}{
		{false, false, "/-"},
		{true, false, "1#"},
		{false, true, "R&"},
		{true, true, "I#"},
	} {
		table, symbol := AutomaticBeaconSymbol(role.digi, role.igate)
		line, err := APRSISBeaconLine("PD2K-2", "APGLEN", 51.95633, 5.72, table, symbol, "glenda-aprs")
		if err != nil {
			t.Fatalf("beacon for symbol %q: %v", role.want, err)
		}
		if !strings.Contains(line, "N"+string(table)+"00543.20E"+string(symbol)) {
			t.Errorf("beacon for symbol %q does not contain its overlay/table: %q", role.want, line)
		}
	}
}

func TestAPRSISDeduper(t *testing.T) {
	var deduper APRSISDeduper
	now := time.Now()
	line := "N0CALL>APRS,qAO,PD2K-2:!test"
	if !deduper.Allow(line, now) {
		t.Fatal("first packet must be allowed")
	}
	if deduper.Allow(line, now.Add(10*time.Second)) {
		t.Fatal("duplicate inside suppression window must be rejected")
	}
	if !deduper.Allow(line, now.Add(31*time.Second)) {
		t.Fatal("packet after suppression window must be allowed")
	}
}

func TestAPRSISClientLoginAndUpload(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	serverErr := make(chan error, 1)
	received := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverErr <- acceptErr
			return
		}
		defer conn.Close()
		if _, writeErr := fmt.Fprint(conn, "# APRS-IS test server banner\r\n"); writeErr != nil {
			serverErr <- writeErr
			return
		}
		scanner := bufio.NewScanner(conn)
		if !scanner.Scan() {
			serverErr <- fmt.Errorf("read login: %v", scanner.Err())
			return
		}
		login := scanner.Text()
		if !strings.Contains(login, "user PD2K-2 pass 12345 vers glenda-aprs") {
			serverErr <- fmt.Errorf("unexpected login line %q", login)
			return
		}
		if _, writeErr := fmt.Fprint(conn, "# logresp PD2K-2 verified, server test\r\nN0CALL>APRS:server-side packet that must be ignored\r\n"); writeErr != nil {
			serverErr <- writeErr
			return
		}
		if !scanner.Scan() {
			serverErr <- fmt.Errorf("read upload: %v", scanner.Err())
			return
		}
		received <- scanner.Text()
		serverErr <- nil
	}()

	client := NewAPRSISClient(listener.Addr().String(), "PD2K-2", "12345")
	line := "PD2K-2>APGLEN,TCPIP*:!5157.38N/00543.20E-glenda-aprs"
	if !client.Send("TX-IS", line) {
		t.Fatal("could not queue APRS-IS packet before connection")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go client.Run(ctx)

	select {
	case got := <-received:
		if got != line {
			t.Fatalf("uploaded line = %q, want %q", got, line)
		}
	case err := <-serverErr:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for APRS-IS upload")
	}
}

func TestPrepareRFPacketForAPRSISAllowsQSTDestination(t *testing.T) {
	packet := uiPacket("N0CALL", "QST", nil, "!5157.38N/00543.20E-Test")
	if line, ok := PrepareRFPacketForAPRSIS(packet, "PD2K-2"); !ok {
		t.Fatalf("valid packet to QST was rejected: %q", line)
	}
}

func TestPrepareRFPacketForAPRSISRejectsOuterThirdPartyLoopPath(t *testing.T) {
	packet := uiPacket("IGATE-1", "APRS", []AX25Address{{Callsign: "TCPIP"}}, "}N0CALL>APRS:!5157.38N/00543.20E-Test")
	if line, ok := PrepareRFPacketForAPRSIS(packet, "PD2K-2"); ok {
		t.Fatalf("third-party packet with a loop marker in outer path was accepted: %q", line)
	}
}

func TestAPRSISDeduperIgnoresDifferentRFPaths(t *testing.T) {
	var deduper APRSISDeduper
	now := time.Now()
	first := "N0CALL>APRS,WIDE1-1,qAO,PD2K-2:!position"
	second := "N0CALL>APRS,WIDE2-1*,qAO,PD2K-2:!position"
	if !deduper.Allow(first, now) {
		t.Fatal("first packet must be allowed")
	}
	if deduper.Allow(second, now.Add(time.Second)) {
		t.Fatal("same packet heard via another RF path should be suppressed")
	}
}

func TestValidateAPRSISServer(t *testing.T) {
	for _, server := range []string{"rotate.aprs2.net:14580", "127.0.0.1:14580", "[::1]:14580"} {
		if err := validateAPRSISServer(server); err != nil {
			t.Errorf("valid server %q rejected: %v", server, err)
		}
	}
	for _, server := range []string{"", "rotate.aprs2.net", "host:abc", "host:70000", ":14580"} {
		if err := validateAPRSISServer(server); err == nil {
			t.Errorf("invalid server %q accepted", server)
		}
	}
}

func TestValidAPRSISLineLimitsAndRejectsEmbeddedNewlines(t *testing.T) {
	if !validAPRSISLine("N0CALL>APRS:payload") {
		t.Fatal("ordinary TNC2 line should be valid")
	}
	if validAPRSISLine("N0CALL>APRS:payload\r\nN0CALL>APRS:injected") {
		t.Fatal("embedded newline must be rejected")
	}
	if validAPRSISLine("N0CALL>APRS:" + strings.Repeat("x", aprsISMaxLineBytes)) {
		t.Fatal("overlength APRS-IS line must be rejected")
	}
}
