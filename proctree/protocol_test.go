//go:build unix

package proctree

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

// encodeLine is a decoded line encoded again, for the round trip: each
// verb's own encoder.
func encodeLine(tb testing.TB, l Line) []byte {
	tb.Helper()
	var b []byte
	var err error
	switch l.Verb {
	case "ready":
		b, err = EncodeReady(l.BuildID, l.Grace)
	case "started":
		b, err = EncodeStarted(l.Pid, l.StartTime)
	case "failed":
		b = EncodeFailed(l.Text)
	case "warn":
		b = EncodeWarn(l.Text)
	case "stuck":
		b, err = EncodeStuck(l.Pids)
	case "exit":
		b = EncodeExit(l.Status)
	default:
		tb.Fatalf("[S17] a decoded line of the unknown verb %q", l.Verb)
	}
	if err != nil {
		tb.Fatalf("[S17] encoding the decoded line %+v: %v", l, err)
	}
	return b
}

// readLines decodes every line of b, and the error that ended the stream.
func readLines(b []byte) ([]Line, error) {
	lr := NewLineReader(bytes.NewReader(b))
	var out []Line
	for {
		l, err := lr.Next()
		if err != nil {
			return out, err
		}
		out = append(out, l)
	}
}

// Each of the six verbs encodes to one line that decodes to the same
// fields and encodes back to the same bytes; warn and failed text loses its
// CR and LF to spaces (0064-MADR-export-the-process-tree-and-supervisor.md,
// S17).
func TestProtocolRoundTrip(t *testing.T) {
	must := func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, c := range []struct {
		line []byte
		want Line
	}{
		{must(EncodeReady("id-1", 3*time.Second)), Line{Verb: "ready", Major: ProtocolVersion, BuildID: "id-1", Grace: 3 * time.Second}},
		{must(EncodeStarted(42, 9)), Line{Verb: "started", Pid: 42, StartTime: 9}},
		{must(EncodeStarted(42, 0)), Line{Verb: "started", Pid: 42}},
		{EncodeFailed("no such file"), Line{Verb: "failed", Text: "no such file"}},
		{EncodeWarn("a\r\nb\nc"), Line{Verb: "warn", Text: "a  b c"}},
		{EncodeWarn(""), Line{Verb: "warn"}},
		{EncodeFailed("x\ny"), Line{Verb: "failed", Text: "x y"}},
		{must(EncodeStuck([]int{7, 8, 9})), Line{Verb: "stuck", Pids: []int{7, 8, 9}}},
		{EncodeExit(768), Line{Verb: "exit", Status: 768}},
		{EncodeExit(0), Line{Verb: "exit"}},
	} {
		if n := bytes.Count(c.line, []byte("\n")); n != 1 || !bytes.HasSuffix(c.line, []byte("\n")) {
			t.Errorf("[S17] the line %q holds %d LFs, want one, at its end", c.line, n)
			continue
		}
		ls, err := readLines(c.line)
		if !errors.Is(err, io.EOF) || len(ls) != 1 {
			t.Errorf("[S17] the line %q decodes to %+v, then %v; want one line, then io.EOF", c.line, ls, err)
			continue
		}
		got := ls[0]
		if got.Verb != c.want.Verb || got.Major != c.want.Major || got.BuildID != c.want.BuildID || got.Grace != c.want.Grace ||
			got.Pid != c.want.Pid || got.StartTime != c.want.StartTime || got.Text != c.want.Text ||
			!equalInts(got.Pids, c.want.Pids) || got.Status != c.want.Status {
			t.Errorf("[S17] the line %q decodes to %+v, want %+v", c.line, got, c.want)
			continue
		}
		if back := encodeLine(t, got); !bytes.Equal(back, c.line) {
			t.Errorf("[S17] the line %q encodes back as %q", c.line, back)
		}
	}
	for _, c := range []struct {
		name string
		err  error
	}{
		{"a build id with a space", func() error { _, err := EncodeReady("a b", time.Second); return err }()},
		{"an empty build id", func() error { _, err := EncodeReady("", time.Second); return err }()},
		{"a negative grace", func() error { _, err := EncodeReady("id", -time.Second); return err }()},
		{"a started pid of 0", func() error { _, err := EncodeStarted(0, 1); return err }()},
		{"an empty stuck list", func() error { _, err := EncodeStuck(nil); return err }()},
		{"a stuck pid of 0", func() error { _, err := EncodeStuck([]int{3, 0}); return err }()},
	} {
		if c.err == nil {
			t.Errorf("[S17] the encoder took %s", c.name)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A ready line of another protocol major is refused; this major is read
// (0064-MADR S6).
func TestLineReaderRefusesOtherMajor(t *testing.T) {
	if ls, err := readLines([]byte("ready 1 id 3000\n")); len(ls) != 1 || !errors.Is(err, io.EOF) {
		t.Fatalf("[S6] the ready line of this major decodes to %+v, %v", ls, err)
	}
	for _, line := range []string{"ready 2 id 3000\n", "ready 0 id 3000\n"} {
		if ls, err := readLines([]byte(line)); len(ls) != 0 || err == nil || errors.Is(err, io.EOF) {
			t.Errorf("[S6] the ready line %q of another major decodes to %+v, %v; want an error", line, ls, err)
		}
	}
}

// DecodeExit splits the wait word as wait(2) does, the core bit 0x80 as
// CoreDumped, for R16's set; encodeStatus writes the word back (0064-MADR
// L1).
func TestDecodeExit(t *testing.T) {
	cases := []struct {
		word uint32
		want WaitStatus
	}{
		{0, WaitStatus{Code: 0, Exited: true}},
		{3 << 8, WaitStatus{Code: 3, Exited: true}},
		{255 << 8, WaitStatus{Code: 255, Exited: true}},
	}
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL, syscall.SIGQUIT, syscall.SIGABRT, syscall.SIGSEGV,
		syscall.SIGUSR1, syscall.SIGPIPE} {
		w := uint32(sig)
		cases = append(cases,
			struct {
				word uint32
				want WaitStatus
			}{w, WaitStatus{Code: -1, Signal: sig}},
			struct {
				word uint32
				want WaitStatus
			}{w | 0x80, WaitStatus{Code: -1, Signal: sig, CoreDumped: true}})
	}
	for _, c := range cases {
		if got := DecodeExit(c.word); got != c.want {
			t.Errorf("[L1] DecodeExit(%#x) = %+v, want %+v", c.word, got, c.want)
		}
		if back := encodeStatus(c.want); back != c.word {
			t.Errorf("[L1] the status %+v encodes as %#x, want %#x", c.want, back, c.word)
		}
	}
}

// A line is at most 4096 bytes with its LF: warn and failed text is cut on
// a rune boundary to fit, invalid UTF-8 becomes U+FFFD, the decoder refuses a
// longer line with ErrLineTooLong, and the lines written from many
// goroutines through one writer come out whole (0064-MADR L2).
func TestLineBounds(t *testing.T) {
	long := strings.Repeat("é", 3000) // 6000 bytes of two-byte runes
	for _, b := range [][]byte{EncodeWarn(long), EncodeFailed("x" + long)} {
		if len(b) > maxLine || !utf8.Valid(b) || !bytes.HasSuffix(b, []byte("\n")) {
			t.Errorf("[L2] a long text's line is %d bytes (valid UTF-8 %v), want at most %d, cut on a rune", len(b), utf8.Valid(b), maxLine)
		}
	}
	if b := EncodeWarn("a\xffb"); string(b) != "warn a\uFFFDb\n" {
		t.Errorf("[L2] invalid UTF-8 encodes as %q, want U+FFFD in its place", b)
	}
	fits := "warn " + strings.Repeat("x", maxLine-len("warn ")-1) + "\n"
	if ls, err := readLines([]byte(fits)); len(ls) != 1 || !errors.Is(err, io.EOF) {
		t.Errorf("[L2] a line of exactly %d bytes decodes to %d lines, then %v", len(fits), len(ls), err)
	}
	over := "warn " + strings.Repeat("x", maxLine-len("warn ")) + "\n"
	if ls, err := readLines([]byte(over + "exit 0\n")); len(ls) != 0 || !errors.Is(err, ErrLineTooLong) {
		t.Errorf("[L2] a line of %d bytes decodes to %+v, then %v; want ErrLineTooLong", len(over), ls, err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	lw := &lineWriter{w: w}
	const writers, each = 8, 50
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			for range each {
				lw.write(EncodeWarn(strings.Repeat("y", 3000)))
			}
		})
	}
	done := make(chan []Line, 1)
	go func() {
		ls, _ := readLines(func() []byte { b, _ := io.ReadAll(r); return b }())
		done <- ls
	}()
	wg.Wait()
	_ = w.Close()
	if ls := <-done; len(ls) != writers*each {
		t.Errorf("[L2] %d lines written from %d goroutines read back as %d whole lines", writers*each, writers, len(ls))
	}
}

// At the end of the stream Next returns io.EOF after a final LF, and
// io.ErrUnexpectedEOF for a last line with no LF, which is never a line;
// either is returned again (0064-MADR L9).
func TestLineReaderEnds(t *testing.T) {
	ls, err := readLines([]byte("started 4 5\nexit 0\n"))
	if len(ls) != 2 || !errors.Is(err, io.EOF) {
		t.Errorf("[L9] two whole lines read as %+v, then %v; want both, then io.EOF", ls, err)
	}
	ls, err = readLines([]byte("started 4 5\nexit 0"))
	if len(ls) != 1 || ls[0].Verb != "started" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("[L9] a partial last line read as %+v, then %v; want the whole line only, then io.ErrUnexpectedEOF", ls, err)
	}
	lr := NewLineReader(strings.NewReader("exit 0"))
	for range 2 {
		if l, err := lr.Next(); !errors.Is(err, io.ErrUnexpectedEOF) || l.Verb != "" {
			t.Errorf("[L9] Next on a partial last line = %+v, %v; want no line and io.ErrUnexpectedEOF, every time", l, err)
		}
	}
	if ls, err := readLines(nil); len(ls) != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("[L9] an empty stream read as %+v, then %v; want io.EOF", ls, err)
	}
}

// After Close, Next returns no line and os.ErrClosed on every call, even
// with a whole line read ahead; a reader that is not an io.Closer is closed
// the same way, its Close returning nil (0064-MADR L33).
func TestLineReaderCloseThenNext(t *testing.T) {
	r, w := testPipe(t)
	if _, err := w.WriteString("started 4 5\nexit 0\n"); err != nil {
		t.Fatal(err)
	}
	piped := NewLineReader(r)
	if l, err := piped.Next(); err != nil || l.Verb != "started" {
		t.Fatalf("the first line = %+v, %v", l, err)
	}
	if err := piped.Close(); err != nil {
		t.Errorf("[L33] Close of a pipe = %v, want nil", err)
	}
	plain := NewLineReader(strings.NewReader("exit 0\n"))
	if err := plain.Close(); err != nil {
		t.Errorf("[L33] Close of a reader that is not an io.Closer = %v, want nil", err)
	}
	for what, lr := range map[string]*LineReader{"a pipe whose exit line was read ahead": piped, "a strings.Reader": plain} {
		for range 2 {
			if l, err := lr.Next(); !errors.Is(err, os.ErrClosed) || l.Verb != "" {
				t.Errorf("[L33] Next after Close on %s = %+v, %v; want no line and os.ErrClosed, every time", what, l, err)
			}
		}
	}
}

// countCloser is a reader that counts its closes, each returning err.
type countCloser struct {
	io.Reader
	n   atomic.Int32
	err error
}

func (c *countCloser) Close() error {
	c.n.Add(1)
	return c.err
}

// The first Close returns the reader's Close error; a second closes nothing
// and returns nil (0064-MADR L34).
func TestLineReaderCloseTwice(t *testing.T) {
	failed := errors.New("the reader's close fails")
	c := &countCloser{Reader: strings.NewReader(""), err: failed}
	lr := NewLineReader(c)
	if err := lr.Close(); !errors.Is(err, failed) {
		t.Errorf("[L34] the first Close = %v, want the reader's %v", err, failed)
	}
	if err := lr.Close(); err != nil {
		t.Errorf("[L34] the second Close = %v, want nil", err)
	}
	if n := c.n.Load(); n != 1 {
		t.Errorf("[L34] two Close calls closed the reader %d times, want once", n)
	}
}

// signalReader is a pipe's read end that says when a read first begins.
type signalReader struct {
	f       *os.File
	once    sync.Once
	entered chan struct{}
}

func (s *signalReader) Read(p []byte) (int, error) {
	s.once.Do(func() { close(s.entered) })
	return s.f.Read(p)
}

func (s *signalReader) Close() error { return s.f.Close() }

// Close while Next blocks on a read returns without waiting for it, and ends
// the read: Next returns no line and os.ErrClosed, as every later Next does.
// Each is bounded as an event already due (0064-MADR L35, L19).
func TestLineReaderCloseWhileNextBlocks(t *testing.T) {
	r, _ := testPipe(t) // the writer stays open: nothing ends the read but Close
	sr := &signalReader{f: r, entered: make(chan struct{})}
	lr := NewLineReader(sr)
	next := make(chan error, 1)
	go func() {
		l, err := lr.Next()
		if err == nil {
			err = fmt.Errorf("a line %+v", l)
		}
		next <- err
	}()
	<-sr.entered
	closed := make(chan error, 1)
	go func() { closed <- lr.Close() }()
	bound := time.NewTimer(readBound)
	defer bound.Stop()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("[L35] Close while Next blocks = %v, want nil", err)
		}
	case <-bound.C:
		t.Fatalf("[L35] Close did not return within %v while Next blocked: it waits for the read", readBound)
	}
	select {
	case err := <-next:
		if !errors.Is(err, os.ErrClosed) {
			t.Errorf("[L35] the blocked Next returned %v, want os.ErrClosed", err)
		}
	case <-bound.C:
		t.Fatalf("[L35] Next still blocks %v after Close", readBound)
	}
	if l, err := lr.Next(); !errors.Is(err, os.ErrClosed) || l.Verb != "" {
		t.Errorf("[L35] Next after the ended read = %+v, %v; want no line and os.ErrClosed", l, err)
	}
}
