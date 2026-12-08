package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type outputFailWriter struct {
	err   error
	calls int
}

func (w *outputFailWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, w.err
}

func TestIndependentOutputKeepsLogWhenTerminalFails(t *testing.T) {
	var log bytes.Buffer
	terminal := &outputFailWriter{err: errors.New("terminal disconnected")}
	var warnings []string
	output := newIndependentOutput(&log, terminal, func(destination string, err error) {
		warnings = append(warnings, destination+": "+err.Error())
	})

	for _, record := range []string{"first packet\n", "second packet\n"} {
		if _, err := io.WriteString(output, record); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
	}

	if got, want := log.String(), "first packet\nsecond packet\n"; got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
	if terminal.calls != 1 {
		t.Fatalf("terminal writes = %d, want one attempt before disabling", terminal.calls)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "terminal disconnected") {
		t.Fatalf("warnings = %#v, want one terminal warning", warnings)
	}
}

func TestIndependentOutputKeepsTerminalWhenLogFails(t *testing.T) {
	log := &outputFailWriter{err: errors.New("disk full")}
	var terminal bytes.Buffer
	var warnings []string
	output := newIndependentOutput(log, &terminal, func(destination string, err error) {
		warnings = append(warnings, destination+": "+err.Error())
	})

	for _, record := range []string{"first packet\n", "second packet\n"} {
		if _, err := io.WriteString(output, record); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
	}

	if got, want := terminal.String(), "first packet\nsecond packet\n"; got != want {
		t.Fatalf("terminal = %q, want %q", got, want)
	}
	if log.calls != 1 {
		t.Fatalf("log writes = %d, want one attempt before disabling", log.calls)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "disk full") {
		t.Fatalf("warnings = %#v, want one log warning", warnings)
	}
}

func TestIndependentOutputWritesLogBeforeTerminal(t *testing.T) {
	var order []string
	log := orderedOutputWriter{label: "log", order: &order}
	terminal := orderedOutputWriter{label: "terminal", order: &order}
	output := newIndependentOutput(log, terminal, nil)

	if _, err := io.WriteString(output, "packet\n"); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got, want := strings.Join(order, ","), "log,terminal"; got != want {
		t.Fatalf("write order = %q, want %q", got, want)
	}
}

type orderedOutputWriter struct {
	label string
	order *[]string
}

func (w orderedOutputWriter) Write(p []byte) (int, error) {
	*w.order = append(*w.order, w.label)
	return len(p), nil
}
