//go:build unix

package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTerminalFragments(t *testing.T) {
	for _, sequence := range []string{
		"\x1b[<65;60;20M", "\x1b[<0;7;4m", "\x1b[M\x60\x37\x42",
		"\x1b[200~", "\x1b[201~", "\x1b[A", "你", "😀",
	} {
		for cut := 1; cut < len(sequence); cut++ {
			if terminalFragmentStart([]byte("draft"+sequence[:cut])) != len("draft") {
				t.Errorf("prematurely released %q", sequence[:cut])
			}
		}
		if terminalFragmentStart([]byte(sequence)) >= 0 {
			t.Errorf("held complete input %q", sequence)
		}
	}
	for _, text := range []string{"[<65;60;20M", "draft 你好", "\x1b[<64;6;4Mabc", "\x1b[\n"} {
		if terminalFragmentStart([]byte(text)) >= 0 {
			t.Errorf("held literal or malformed input %q", text)
		}
	}
}

func TestTerminalReadCompletesMouseAtBurstBoundary(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	const report = "\x1b[<65;60;20M"
	const readSize = 512
	prefix := strings.Repeat("a", readSize-maxControlBytes-1)
	go func() {
		_, _ = io.WriteString(w, prefix+report[:1])
		time.Sleep(80 * time.Millisecond)
		_, _ = io.WriteString(w, report[1:]+strings.Repeat(report, 64))
		_ = w.Close()
	}()
	in := terminalInput{File: r}
	buf := make([]byte, readSize)
	n, err := in.Read(buf)
	if err != nil || string(buf[:n]) != prefix+report {
		t.Fatalf("first read should end with a complete wheel report, suffix=%q, err=%v", buf[max(0, n-20):n], err)
	}
	rest, err := io.ReadAll(&in)
	if err != nil || !bytes.Equal(rest, []byte(strings.Repeat(report, 64))) {
		t.Fatalf("wheel burst changed: %d bytes, %v", len(rest), err)
	}
}

func TestTerminalReadStandaloneEscape(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	_, _ = io.WriteString(w, "\x1b")
	done := make(chan string, 1)
	go func() {
		var buf [128]byte
		in := terminalInput{File: r}
		n, _ := in.Read(buf[:])
		done <- string(buf[:n])
	}()
	select {
	case s := <-done:
		if s != "\x1b" {
			t.Fatalf("standalone Escape became %q", s)
		}
	case <-time.After(time.Second):
		t.Fatal("standalone Escape remained buffered")
	}
}

func TestTerminalReadDelayedCoordinates(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	// Once CSI < identifies a mouse report, a slow link is no longer
	// ambiguous with the Escape key.
	_, _ = io.WriteString(w, "draft\x1b[<65;")
	in := terminalInput{File: r}
	var buf [128]byte
	n, err := in.Read(buf[:])
	if err != nil || string(buf[:n]) != "draft" {
		t.Fatalf("partial mouse coordinates reached the decoder: %q, %v", buf[:n], err)
	}
	_, _ = io.WriteString(w, "60;20M!")
	n, err = in.Read(buf[:])
	if err != nil || string(buf[:n]) != "\x1b[<65;60;20M!" {
		t.Fatalf("resumed mouse report = %q, %v", buf[:n], err)
	}
}
