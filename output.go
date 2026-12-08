package main

import (
	"io"
	"sync"
)

// independentOutput writes each formatted record to the log first and the
// terminal second. A failure of either destination disables only that
// destination; it never couples the lifetime of the log to stdout.
type independentOutput struct {
	mu sync.Mutex

	logWriter       io.Writer
	terminalWriter  io.Writer
	logEnabled      bool
	terminalEnabled bool
	onError         func(destination string, err error)
}

func newIndependentOutput(logWriter, terminalWriter io.Writer, onError func(destination string, err error)) *independentOutput {
	return &independentOutput{
		logWriter:       logWriter,
		terminalWriter:  terminalWriter,
		logEnabled:      logWriter != nil,
		terminalEnabled: terminalWriter != nil,
		onError:         onError,
	}
}

// Write reports a successful record write once at least one configured
// destination has been attempted. Destination failures are reported through
// onError and isolated from the other destination.
func (w *independentOutput) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if w.logEnabled {
		if err := writeOutputFully(w.logWriter, p); err != nil {
			w.logEnabled = false
			w.reportError("APRS log", err)
		}
	}

	if w.terminalEnabled {
		if err := writeOutputFully(w.terminalWriter, p); err != nil {
			w.terminalEnabled = false
			w.reportError("terminal", err)
		}
	}

	return len(p), nil
}

func (w *independentOutput) reportError(destination string, err error) {
	if w.onError != nil {
		w.onError(destination, err)
	}
}

func writeOutputFully(dst io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := dst.Write(p)
		if n > 0 {
			p = p[n:]
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
