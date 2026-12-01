package main

import (
	"bufio"
	"errors"
	"io"
)

const (
	KISSFEND      byte = 0xC0
	KISSFESC      byte = 0xDB
	KISSTFEND     byte = 0xDC
	KISSTFESC     byte = 0xDD
	KISSDataFrame byte = 0x00
)

const maxKISSBody = 4096

type KISSFrame struct {
	Port    byte
	Command byte
	Data    []byte
}

type KISSDecoder struct {
	r       *bufio.Reader
	inFrame bool
	escaped bool
	body    []byte // KISS command byte followed by the command payload
}

func NewKISSDecoder(r io.Reader) *KISSDecoder {
	return &KISSDecoder{r: bufio.NewReader(r), body: make([]byte, 0, 512)}
}

// ReadFrame returns the next complete KISS frame. Empty FEND delimiters are
// ignored; escaped FEND/FESC bytes are restored according to the KISS spec.
func (d *KISSDecoder) ReadFrame() (KISSFrame, error) {
	for {
		b, err := d.r.ReadByte()
		if err != nil {
			return KISSFrame{}, err
		}

		if b == KISSFEND {
			if !d.inFrame {
				d.inFrame = true
				d.escaped = false
				d.body = d.body[:0]
				continue
			}

			if d.escaped { // malformed frame: FESC was not followed by TFEND/TFESC
				d.escaped = false
				d.body = d.body[:0]
				continue
			}

			if len(d.body) == 0 { // repeated FENDs are legal separators
				continue
			}

			body := append([]byte(nil), d.body...)
			d.body = d.body[:0]
			if len(body) == 0 {
				continue
			}

			command := body[0]
			return KISSFrame{
				Port:    command >> 4,
				Command: command & 0x0F,
				Data:    body[1:],
			}, nil
		}

		if !d.inFrame {
			continue // ignore noise until the first FEND
		}

		if d.escaped {
			switch b {
			case KISSTFEND:
				b = KISSFEND
			case KISSTFESC:
				b = KISSFESC
			default:
				// Drop a malformed frame and resynchronise at the next FEND.
				d.body = d.body[:0]
				d.escaped = false
				d.inFrame = false
				continue
			}
			d.escaped = false
		} else if b == KISSFESC {
			d.escaped = true
			continue
		}

		d.body = append(d.body, b)
		if len(d.body) > maxKISSBody {
			d.body = d.body[:0]
			d.escaped = false
			d.inFrame = false
		}
	}
}

// EncodeKISS wraps payload in a KISS frame. It is included for the later
// transmit path; command 0 is the normal AX.25 data frame.
func EncodeKISS(port, command byte, payload []byte) []byte {
	out := make([]byte, 0, len(payload)+4)
	out = append(out, KISSFEND)
	appendEscaped := func(b byte) {
		switch b {
		case KISSFEND:
			out = append(out, KISSFESC, KISSTFEND)
		case KISSFESC:
			out = append(out, KISSFESC, KISSTFESC)
		default:
			out = append(out, b)
		}
	}
	appendEscaped((port&0x0F)<<4 | (command & 0x0F))
	for _, b := range payload {
		appendEscaped(b)
	}
	out = append(out, KISSFEND)
	return out
}

var errEmptyAX25 = errors.New("empty AX.25 packet")
