//go:build unix

package proctree

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"
)

// The decoder never panics on any input, decodes only the six verbs, and
// every line it decodes encodes back to itself
// (0064-MADR-export-the-process-tree-and-supervisor.md, S17).
func FuzzSupervisorProtocol(f *testing.F) {
	for _, seed := range []string{
		"ready 1 id 3000\n", "started 42 9\n", "failed no such file\n", "warn x\n", "stuck 1 2\n", "exit 256\n",
		"ready 1 id 3000\nstarted 42 9\nwarn x\nstuck 1 2\nexit 256\n",
		"ready 2 id 3000\n", "ready 1 a b 3000\n", "started 0 9\n", "started 01 9\n", "stuck\n", "stuck 1  2\n",
		"exit -1\n", "exit 4294967296\n", "ready 1 id 8796093022207\n", "ready 1 id 140737488355327\n", "warn\n", "warn a\rb\n", "bogus 1\n", "exit 0", "\xff\n", "",
	} {
		f.Add([]byte(seed))
	}
	verbsKnown := []string{"ready", "started", "failed", "warn", "stuck", "exit"}
	f.Fuzz(func(t *testing.T, in []byte) {
		lr := NewLineReader(bytes.NewReader(in))
		rest := in
		for {
			l, err := lr.Next()
			if err != nil {
				if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrLineTooLong) {
					return
				}
				// A refused line: the reader is not sticky on it, so the
				// stream goes on past its LF.
				i := bytes.IndexByte(rest, '\n')
				if i < 0 {
					return
				}
				rest = rest[i+1:]
				continue
			}
			i := bytes.IndexByte(rest, '\n')
			raw := rest[:i+1]
			rest = rest[i+1:]
			if !slices.Contains(verbsKnown, l.Verb) {
				t.Fatalf("[S17] %q decoded to the verb %q", raw, l.Verb)
			}
			if back := encodeLine(t, l); !bytes.Equal(back, raw) {
				t.Fatalf("[S17] %q decoded to %+v, which encodes as %q", raw, l, back)
			}
		}
	})
}
