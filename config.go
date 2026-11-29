package main

import (
	"errors"
	"fmt"
	"strings"
)

type SerialConfig struct {
	Baud     int
	DataBits int
	Parity   string
	StopBits int
	RTSCTS   bool
	DTR      bool
	RTS      bool
}

func serialProfile(name string) (SerialConfig, error) {
	switch strings.ToLower(name) {
	case "thd72", "th-d72", "kenwood":
		// Matches the settings with which the original project was tested.
		return SerialConfig{Baud: 9600, DataBits: 8, Parity: "none", StopBits: 1, RTSCTS: true, DTR: true, RTS: true}, nil
	case "tinytrack4", "tinytrak4", "tt4":
		// Byonics' quick-start guide recommends 19200 baud for KISS; no flow control.
		return SerialConfig{Baud: 19200, DataBits: 8, Parity: "none", StopBits: 1}, nil
	case "custom":
		return SerialConfig{Baud: 9600, DataBits: 8, Parity: "none", StopBits: 1}, nil
	default:
		return SerialConfig{}, fmt.Errorf("unknown TNC profile %q (use thd72, tinytrack4 or custom)", name)
	}
}

func (c SerialConfig) Validate() error {
	if c.Baud <= 0 {
		return errors.New("baud rate must be positive")
	}
	if c.DataBits < 5 || c.DataBits > 8 {
		return errors.New("data bits must be 5, 6, 7 or 8")
	}
	if c.StopBits != 1 && c.StopBits != 2 {
		return errors.New("stop bits must be 1 or 2")
	}
	switch strings.ToLower(c.Parity) {
	case "none", "even", "odd":
	default:
		return errors.New("parity must be none, even or odd")
	}
	return nil
}
