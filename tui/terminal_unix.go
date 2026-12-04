//go:build unix

package main

import (
	"bytes"
	"os"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/unix"
)

func runTerminal(m tea.Model) (tea.Model, error) {
	input := os.Stdin
	if !term.IsTerminal(input.Fd()) {
		var err error
		input, _, err = tea.OpenTTY()
		if err != nil {
			return nil, err
		}
		defer input.Close()
	}
	return tea.NewProgram(m, tea.WithInput(&terminalInput{File: input})).Run()
}

// Keep the original TTY descriptor so Bubble Tea still owns raw mode,
// cancellation, suspend/resume and terminal restoration.
type terminalInput struct {
	*os.File
	pending []byte
}

const (
	fragmentWaitMillis = 250
	maxControlBytes    = 64
)

func (in *terminalInput) Read(p []byte) (int, error) {
	n := copy(p, in.pending)
	in.pending = in.pending[n:]
	if n == len(p) {
		return n, nil
	}
	// Reserve room for a sequence that starts at the last byte of a large
	// paste or wheel burst. Only a partial sequence needs another read.
	first := len(p)
	if first-n > maxControlBytes {
		first -= maxControlBytes
	}
	more, err := in.File.Read(p[n:first])
	if more == 0 && err != nil {
		return 0, err
	}
	n += more
	for err == nil && n > 0 && n < len(p) {
		start := terminalFragmentStart(p[:n])
		if start < 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(in.Fd()), Events: unix.POLLIN}}
		ready, pollErr := unix.Poll(fds, fragmentWaitMillis)
		if pollErr == unix.EINTR {
			continue
		}
		if ready == 0 && pollErr == nil {
			fragment := p[start:n]
			if bytes.HasPrefix(fragment, []byte("\x1b[<")) || bytes.HasPrefix(fragment, []byte("\x1b[M")) {
				// A mouse introducer is unambiguous. Keep its partial payload
				// across idle reads without blocking the cancellable TTY reader.
				in.pending = append(in.pending[:0], p[start:n]...)
				return start, nil
			}
			break
		}
		if pollErr != nil {
			break
		}
		more, err = in.File.Read(p[n : n+1])
		n += more
	}
	// Deliver these bytes first. The next read will observe EOF/hangup.
	if n > 0 {
		return n, nil
	}
	return n, err
}

func terminalFragmentStart(b []byte) int {
	// A split code point can also occur inside a bracketed paste.
	if b[len(b)-1] >= utf8.RuneSelf {
		i := len(b) - 1
		for i > 0 && !utf8.RuneStart(b[i]) && len(b)-i < utf8.UTFMax {
			i--
		}
		if !utf8.FullRune(b[i:]) {
			return i
		}
	}
	i := bytes.LastIndexByte(b, '\x1b')
	if i < 0 || len(b)-i >= maxControlBytes {
		return -1
	}
	seq := b[i:]
	if len(seq) == 1 {
		return i
	}
	if seq[1] != '[' {
		return -1
	}
	// X10 mouse reports end with three payload bytes after CSI M.
	if len(seq) > 2 && seq[2] == 'M' {
		if len(seq) < 6 {
			return i
		}
		return -1
	}
	// SGR mouse, cursor keys and paste delimiters all finish with a CSI
	// final byte (0x40..0x7e). Stop at an invalid byte as well.
	for _, c := range seq[2:] {
		if c < 0x20 || c > 0x3f {
			return -1
		}
	}
	return i
}
