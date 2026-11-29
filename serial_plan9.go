//go:build plan9

package main

import (
	"fmt"
	"io"
	"os"
)

// Plan 9 exposes UARTs as a data file plus a sibling control file, e.g.
// /dev/eia0 and /dev/eia0ctl.
func openSerial(name string, cfg SerialConfig) (io.ReadWriteCloser, error) {
	ctlName := name + "ctl"
	ctl, err := os.OpenFile(ctlName, os.O_WRONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial control file %q: %w", ctlName, err)
	}
	parity := map[string]string{"none": "n", "even": "e", "odd": "o"}[cfg.Parity]
	commands := []string{
		fmt.Sprintf("b%d", cfg.Baud),
		fmt.Sprintf("l%d", cfg.DataBits),
		"p" + parity,
		fmt.Sprintf("s%d", cfg.StopBits),
	}
	if cfg.RTSCTS {
		commands = append(commands, "m1")
	} else {
		commands = append(commands, "m0")
	}
	if cfg.RTS {
		commands = append(commands, "r1")
	} else {
		commands = append(commands, "r0")
	}
	if cfg.DTR {
		commands = append(commands, "d1")
	} else {
		commands = append(commands, "d0")
	}
	for _, command := range commands {
		if _, err := fmt.Fprintln(ctl, command); err != nil {
			_ = ctl.Close()
			return nil, fmt.Errorf("configure %s (%s): %w", name, command, err)
		}
	}
	if err := ctl.Close(); err != nil {
		return nil, fmt.Errorf("close serial control file: %w", err)
	}
	data, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial data file %q: %w", name, err)
	}
	return data, nil
}
