package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultAPRSISServer = "rotate.aprs2.net:14580"
	aprsISSoftwareName  = "glenda-aprs"
	aprsISSoftwareVer   = "0.4.0"
	aprsISMaxLineBytes  = 510 // APRS-IS limit is 512 bytes including CRLF.
)

type aprsISOutbound struct {
	kind string
	line string
}

type APRSISNotice struct {
	Type    string // status or sent
	Message string
	Kind    string
	Line    string
}

// APRSISClient maintains one verified APRS-IS connection. It drains all server
// traffic but deliberately never forwards APRS-IS input to the RF TNC.
type APRSISClient struct {
	server   string
	callsign string
	passcode string
	outbound chan aprsISOutbound
	notices  chan APRSISNotice
	ready    atomic.Bool
}

func NewAPRSISClient(server, callsign, passcode string) *APRSISClient {
	return &APRSISClient{
		server:   server,
		callsign: callsign,
		passcode: passcode,
		outbound: make(chan aprsISOutbound, 128),
		notices:  make(chan APRSISNotice, 256),
	}
}

func validateAPRSISServer(address string) error {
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

func (c *APRSISClient) Notices() <-chan APRSISNotice { return c.notices }

func (c *APRSISClient) IsReady() bool { return c != nil && c.ready.Load() }

// Send queues an APRS-IS line. Calls from RF are made only while the client is
// verified; own APRS-IS beacons may be queued while the initial login runs.
func (c *APRSISClient) Send(kind, line string) bool {
	if c == nil || !validAPRSISLine(line) {
		return false
	}
	select {
	case c.outbound <- aprsISOutbound{kind: kind, line: line}:
		return true
	default:
		return false
	}
}

func (c *APRSISClient) Run(ctx context.Context) {
	backoff := 5 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		dialer := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 60 * time.Second}
		conn, err := dialer.DialContext(ctx, "tcp", c.server)
		if err != nil {
			c.notice(APRSISNotice{Type: "status", Message: fmt.Sprintf("APRS-IS connect to %s failed: %v; retry in %s", c.server, err, backoff)})
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}
		if tcpConn, ok := conn.(*net.TCPConn); ok {
			// APRS-IS recommends disabling Nagle for bidirectional clients so
			// small packet uploads are not delayed behind TCP coalescing.
			if noDelayErr := tcpConn.SetNoDelay(true); noDelayErr != nil {
				c.notice(APRSISNotice{Type: "status", Message: "APRS-IS: could not enable TCP_NODELAY: " + noDelayErr.Error()})
			}
			_ = tcpConn.SetKeepAlive(true)
			_ = tcpConn.SetKeepAlivePeriod(60 * time.Second)
		}
		c.notice(APRSISNotice{Type: "status", Message: "APRS-IS TCP connected to " + c.server})
		c.ready.Store(false)
		err = c.runSession(ctx, conn)
		wasVerified := c.ready.Load()
		c.ready.Store(false)
		_ = conn.Close()
		if wasVerified {
			backoff = 5 * time.Second
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			err = io.EOF
		}
		c.notice(APRSISNotice{Type: "status", Message: fmt.Sprintf("APRS-IS disconnected: %v; retry in %s", err, backoff)})
		if !sleepContext(ctx, backoff) {
			return
		}
		backoff = nextBackoff(backoff)
	}
}

func (c *APRSISClient) runSession(ctx context.Context, conn net.Conn) error {
	type readResult struct {
		line string
		err  error
	}
	readLines := make(chan readResult, 16)
	go func() {
		scanner := bufio.NewScanner(conn)
		buffer := make([]byte, 1024)
		scanner.Buffer(buffer, 64*1024)
		for scanner.Scan() {
			select {
			case readLines <- readResult{line: scanner.Text()}:
			case <-ctx.Done():
				return
			}
		}
		readErr := scanner.Err()
		if readErr == nil {
			readErr = io.EOF
		}
		select {
		case readLines <- readResult{err: readErr}:
		case <-ctx.Done():
		}
	}()

	// APRS-IS requires the client to wait for the server identification
	// comment before sending its login line. Do not transmit login or queued
	// packets until this greeting has been received.
	bannerTimer := time.NewTimer(15 * time.Second)
	defer bannerTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-bannerTimer.C:
			return errors.New("APRS-IS server identification line not received within 15 seconds")
		case result := <-readLines:
			if result.err != nil {
				return fmt.Errorf("wait for APRS-IS server identification: %w", result.err)
			}
			line := strings.TrimSpace(result.line)
			if strings.HasPrefix(line, "#") {
				c.notice(APRSISNotice{Type: "status", Message: "APRS-IS server: " + strings.TrimSpace(strings.TrimPrefix(line, "#"))})
				goto identified
			}
			// Ignore any unexpected pre-login line and keep waiting for the
			// server identification comment; nothing is forwarded to RF.
		}
	}

identified:
	login := fmt.Sprintf("user %s pass %s vers %s %s", c.callsign, c.passcode, aprsISSoftwareName, aprsISSoftwareVer)
	if err := writeAPRSISLine(conn, login); err != nil {
		return fmt.Errorf("write APRS-IS login: %w", err)
	}

	verified := false
	pending := make([]aprsISOutbound, 0, 16)
	loginTimer := time.NewTimer(20 * time.Second)
	defer loginTimer.Stop()

	writePending := func() error {
		for len(pending) > 0 {
			item := pending[0]
			if err := writeAPRSISLine(conn, item.line); err != nil {
				return fmt.Errorf("send queued %s packet: %w", item.kind, err)
			}
			c.notice(APRSISNotice{Type: "sent", Kind: item.kind, Line: item.line})
			pending = pending[1:]
		}
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-loginTimer.C:
			if !verified {
				return errors.New("APRS-IS did not confirm login within 20 seconds")
			}
		case result := <-readLines:
			if result.err != nil {
				return result.err
			}
			line := strings.TrimSpace(result.line)
			if strings.HasPrefix(strings.ToLower(line), "# logresp ") {
				lower := strings.ToLower(line)
				if strings.Contains(lower, "unverified") || strings.Contains(lower, "invalid") {
					return fmt.Errorf("APRS-IS login rejected: %s", line)
				}
				if strings.Contains(lower, "verified") {
					verified = true
					c.ready.Store(true)
					c.notice(APRSISNotice{Type: "status", Message: "APRS-IS login verified"})
					if err := writePending(); err != nil {
						return err
					}
				}
			}
			// Server comments/heartbeats and APRS packets are intentionally
			// drained only. Nothing received from APRS-IS is sent to RF or
			// included in the local APRS monitor log.
		case item := <-c.outbound:
			if !verified {
				if len(pending) >= cap(pending) {
					return errors.New("APRS-IS outbound queue filled before login verification")
				}
				pending = append(pending, item)
				continue
			}
			if err := writeAPRSISLine(conn, item.line); err != nil {
				return fmt.Errorf("send %s packet: %w", item.kind, err)
			}
			c.notice(APRSISNotice{Type: "sent", Kind: item.kind, Line: item.line})
		}
	}
}

func (c *APRSISClient) notice(notice APRSISNotice) {
	select {
	case c.notices <- notice:
	default:
		// Status output must never stall serial reception or the TCP reader.
	}
}

func writeAPRSISLine(w io.Writer, line string) error {
	if !validAPRSISLine(line) {
		return fmt.Errorf("invalid or overlength APRS-IS line (%d bytes)", len(line))
	}
	data := []byte(line + "\r\n")
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func validAPRSISLine(line string) bool {
	return line != "" && len(line)+2 <= 512 && !strings.ContainsAny(line, "\r\n")
}

func sleepContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextBackoff(current time.Duration) time.Duration {
	current *= 2
	if current > 2*time.Minute {
		return 2 * time.Minute
	}
	return current
}

// PrepareRFPacketForAPRSIS applies the RX-only APRS-IS gating rules. It returns
// a TNC2 line with qAO appended, or false when the RF frame must not be gated.
func PrepareRFPacketForAPRSIS(packet AX25Packet, ownCall string) (string, bool) {
	if packet.Control != 0x03 || packet.PID != 0xF0 || len(packet.Payload) == 0 {
		return "", false
	}
	own, err := ParseAX25Call(ownCall)
	if err != nil {
		return "", false
	}
	if sameAX25Call(packet.Source, own) {
		return "", false
	}

	line := packet.APRSLine()
	header, information, ok := splitTNC2Line(line)
	if !ok || disallowedAPRSISPath(header) {
		return "", false
	}
	if strings.HasPrefix(information, "}") {
		// Strip the RF outer header and third-party marker. APRS-IS receives
		// the original inner packet, not a nested third-party packet.
		inner := strings.TrimSpace(information[1:])
		innerHeader, innerInformation, innerOK := splitTNC2Line(inner)
		if !innerOK || strings.HasPrefix(innerInformation, "}") {
			return "", false
		}
		if strings.HasPrefix(innerInformation, "?") || disallowedAPRSISPath(innerHeader) {
			return "", false
		}
		innerSource := tnc2Source(innerHeader)
		if innerSource == "" {
			return "", false
		}
		innerCall, parseErr := ParseAX25Call(innerSource)
		if parseErr != nil || sameAX25Call(innerCall, own) {
			return "", false
		}
		innerRoute := strings.SplitN(innerHeader[strings.IndexByte(innerHeader, '>')+1:], ",", 2)
		if len(innerRoute) == 0 {
			return "", false
		}
		if _, parseErr := ParseAX25Call(innerRoute[0]); parseErr != nil {
			return "", false
		}
		header, information = innerHeader, innerInformation
	} else if strings.HasPrefix(information, "?") {
		return "", false
	}

	if disallowedAPRSISPath(header) || strings.Contains(strings.ToUpper(header), ",Q") {
		return "", false
	}
	gated := header + ",qAO," + own.String() + ":" + information
	if !validAPRSISLine(gated) {
		return "", false
	}
	return gated, true
}

func splitTNC2Line(line string) (header, information string, ok bool) {
	line = strings.TrimSpace(line)
	gt := strings.IndexByte(line, '>')
	colon := strings.IndexByte(line, ':')
	if gt <= 0 || colon <= gt+1 || strings.ContainsAny(line, "\r\n") {
		return "", "", false
	}
	header, information = line[:colon], line[colon+1:]
	if strings.TrimSpace(information) == "" {
		return "", "", false
	}
	return header, information, true
}

func tnc2Source(header string) string {
	gt := strings.IndexByte(header, '>')
	if gt <= 0 {
		return ""
	}
	return header[:gt]
}

func disallowedAPRSISPath(header string) bool {
	gt := strings.IndexByte(header, '>')
	if gt < 0 || gt+1 >= len(header) {
		return true
	}
	parts := strings.Split(header[gt+1:], ",")
	for _, part := range parts {
		token := strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(part), "*"))
		switch token {
		case "TCPIP", "TCPXX", "NOGATE", "RFONLY", "I":
			return true
		}
		// q-constructs are lowercase (qAO/qAR/qAC). Do not reject
		// legitimate uppercase destinations such as QST.
		if strings.HasPrefix(strings.TrimSpace(part), "q") {
			return true
		}
	}
	return false
}

func sameAX25Call(a, b AX25Address) bool {
	return strings.EqualFold(a.Callsign, b.Callsign) && a.SSID == b.SSID
}

// APRSISBeaconLine builds our own position packet for APRS-IS. Client-originated
// packets use TCPIP*; qAO is reserved for packets gated from RF.
func APRSISBeaconLine(sourceCall, toCall string, lat, lon float64, table, symbol byte, comment string) (string, error) {
	frame, err := BuildBeacon(sourceCall, toCall, lat, lon, table, symbol, comment, "")
	if err != nil {
		return "", err
	}
	packet, err := ParseAX25(frame)
	if err != nil {
		return "", err
	}
	line := fmt.Sprintf("%s>%s,TCPIP*:%s", packet.Source, packet.Destination, string(packet.Payload))
	if !validAPRSISLine(line) {
		return "", errors.New("APRS-IS beacon exceeds the 512-byte line limit")
	}
	return line, nil
}

func AutomaticBeaconSymbol(digipeater, igate bool) (table, symbol byte) {
	switch {
	case digipeater && igate:
		return 'I', '#'
	case digipeater:
		return '1', '#'
	case igate:
		return 'R', '&'
	default:
		return '/', '-'
	}
}

// APRSISDeduper suppresses repeated RF packets before uploading them. The
// bounded cache expires entries after 30 seconds and never grows unbounded.
type APRSISDeduper struct {
	seen map[string]time.Time
}

func (d *APRSISDeduper) Allow(line string, now time.Time) bool {
	if d.seen == nil {
		d.seen = make(map[string]time.Time)
	}
	// Ignore the RF path when identifying duplicates: the same original
	// packet can be heard directly and again after one or more digipeaters.
	key := line
	if header, information, ok := splitTNC2Line(line); ok {
		gt := strings.IndexByte(header, '>')
		route := strings.SplitN(header[gt+1:], ",", 2)[0]
		key = header[:gt] + ">" + route + ":" + information
	}
	if previous, exists := d.seen[key]; exists && now.Sub(previous) < 30*time.Second {
		return false
	}
	if len(d.seen) >= 2048 {
		for key, timestamp := range d.seen {
			if now.Sub(timestamp) >= 30*time.Second {
				delete(d.seen, key)
			}
		}
		if len(d.seen) >= 2048 {
			// The cache stays bounded even during a high-volume RF burst.
			for key := range d.seen {
				delete(d.seen, key)
				if len(d.seen) < 1024 {
					break
				}
			}
		}
	}
	d.seen[key] = now
	return true
}
