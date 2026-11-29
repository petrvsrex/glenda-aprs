package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type AX25Address struct {
	Callsign string
	SSID     byte
	Repeated bool
}

func (a AX25Address) String() string {
	if a.SSID == 0 {
		return a.Callsign
	}
	return fmt.Sprintf("%s-%d", a.Callsign, a.SSID)
}

// ParseAX25Call parses CALL or CALL-SSID into an AX.25 address.
func ParseAX25Call(value string) (AX25Address, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return AX25Address{}, errors.New("empty callsign")
	}
	parts := strings.Split(value, "-")
	if len(parts) > 2 || len(parts[0]) == 0 || len(parts[0]) > 6 {
		return AX25Address{}, fmt.Errorf("invalid AX.25 callsign %q", value)
	}
	for _, r := range parts[0] {
		if !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
			return AX25Address{}, fmt.Errorf("invalid character in callsign %q", value)
		}
	}
	var ssid byte
	if len(parts) == 2 {
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 0 || n > 15 {
			return AX25Address{}, fmt.Errorf("invalid SSID in callsign %q", value)
		}
		ssid = byte(n)
	}
	return AX25Address{Callsign: parts[0], SSID: ssid}, nil
}

type AX25Packet struct {
	Destination AX25Address
	Source      AX25Address
	Digipeaters []AX25Address
	Control     byte
	PID         byte
	Payload     []byte
}

func ParseAX25(data []byte) (AX25Packet, error) {
	if len(data) == 0 {
		return AX25Packet{}, errEmptyAX25
	}

	addresses := make([]AX25Address, 0, 4)
	offset := 0
	addressListEnded := false

	// AX.25 permits destination, source and up to eight repeater addresses.
	for i := 0; i < 10; i++ {
		if len(data)-offset < 7 {
			return AX25Packet{}, errors.New("truncated AX.25 address field")
		}

		var call strings.Builder
		for _, b := range data[offset : offset+6] {
			c := rune(b >> 1)
			if c != ' ' {
				call.WriteRune(c)
			}
		}
		ssidByte := data[offset+6]
		addresses = append(addresses, AX25Address{
			Callsign: call.String(),
			SSID:     (ssidByte >> 1) & 0x0F,
			Repeated: ssidByte&0x80 != 0,
		})
		offset += 7

		if ssidByte&0x01 != 0 {
			addressListEnded = true
			break
		}
	}

	if !addressListEnded {
		return AX25Packet{}, errors.New("AX.25 address list has no end bit")
	}
	if len(addresses) < 2 {
		return AX25Packet{}, errors.New("AX.25 packet has no source/destination pair")
	}
	if len(data)-offset < 2 {
		return AX25Packet{}, errors.New("truncated AX.25 control/PID fields")
	}

	p := AX25Packet{
		Destination: addresses[0],
		Source:      addresses[1],
		Digipeaters: append([]AX25Address(nil), addresses[2:]...),
		Control:     data[offset],
		PID:         data[offset+1],
		Payload:     append([]byte(nil), data[offset+2:]...),
	}
	return p, nil
}

// EncodeAX25UI constructs an AX.25 UI frame (without FCS or HDLC flags).
func EncodeAX25UI(source, destination AX25Address, digipeaters []AX25Address, information []byte) ([]byte, error) {
	if source.Callsign == "" || destination.Callsign == "" {
		return nil, errors.New("AX.25 source and destination callsigns are required")
	}
	if len(digipeaters) > 8 {
		return nil, errors.New("AX.25 supports at most eight digipeaters")
	}
	all := make([]AX25Address, 0, 2+len(digipeaters))
	all = append(all, destination, source)
	all = append(all, digipeaters...)
	out := make([]byte, 0, len(all)*7+2+len(information))
	for i, address := range all {
		call := strings.ToUpper(address.Callsign)
		if call == "" || len(call) > 6 || address.SSID > 15 {
			return nil, fmt.Errorf("invalid AX.25 address %q-%d", call, address.SSID)
		}
		for _, r := range call {
			if !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
				return nil, fmt.Errorf("invalid character in AX.25 address %q", call)
			}
		}
		for j := 0; j < 6; j++ {
			c := byte(' ')
			if j < len(call) {
				c = call[j]
			}
			out = append(out, c<<1)
		}
		ssid := byte(0x60) | (address.SSID << 1)
		if address.Repeated {
			ssid |= 0x80
		}
		if i == len(all)-1 {
			ssid |= 0x01
		}
		out = append(out, ssid)
	}
	out = append(out, 0x03, 0xF0) // UI, no layer-3 protocol
	out = append(out, information...)
	return out, nil
}

// APRSLine formats a common AX.25 UI-frame/APRS payload as SOURCE>DEST,PATH:...
func (p AX25Packet) APRSLine() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s>%s", p.Source, p.Destination)
	for _, digi := range p.Digipeaters {
		b.WriteByte(',')
		b.WriteString(digi.String())
		if digi.Repeated {
			b.WriteByte('*')
		}
	}
	if p.Control == 0x03 && p.PID == 0xF0 {
		b.WriteByte(':')
		b.Write(p.Payload)
	} else {
		fmt.Fprintf(&b, " [control=%02X pid=%02X payload=% X]", p.Control, p.PID, p.Payload)
	}
	return b.String()
}
