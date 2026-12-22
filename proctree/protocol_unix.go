//go:build unix

package proctree

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

// ProtocolVersion is the major version of the supervisor's protocol: the
// first field of its ready line. A LineReader reads a ready line of another
// major as an error, which a host reads as a failed start (0064-MADR S6).
const ProtocolVersion = 1

// The descriptors of the protocol, the same in both halves: the supervisor
// reads the host's end of file on fdHost, writes its lines on fdLines, and
// gives the tool fdStdin, fdStdout and fdStderr as its 0, 1 and 2
// (0064-MADR X16).
const (
	fdHost   = 3
	fdLines  = 4
	fdStdin  = 5
	fdStdout = 6
	fdStderr = 7
)

// maxLine is a line's bound, its LF included (0064-MADR L2).
const maxLine = 4096

// maxBuildID bounds a ready line's build id (0064-MADR S5).
const maxBuildID = 256

// graceBits bounds a grace in whole milliseconds, in the ready line and the
// supervisor's flag, to what a time.Duration holds: 2^43 ms is below its
// 2^63 ns, so a decoded grace encodes back to itself (S17).
const graceBits = 43

// ErrLineTooLong is Next's error for a line longer than 4096 bytes with its
// LF (0064-MADR L2).
var ErrLineTooLong = errors.New("proctree: a supervisor line is longer than 4096 bytes")

// Line is one decoded line of the supervisor's protocol. Verb is "ready",
// "started", "failed", "warn", "stuck" or "exit", and only that verb's
// fields are set: ready's Major, BuildID and Grace (whole milliseconds);
// started's Pid and StartTime (0 when the supervisor could read none, which
// is no proof of the process, 0064-MADR L11); failed's and warn's Text;
// stuck's Pids; exit's Status, the tool's raw wait status word, which
// DecodeExit splits.
type Line struct {
	Verb      string
	Major     int
	BuildID   string
	Grace     time.Duration
	Pid       int
	StartTime uint64
	Text      string
	Pids      []int
	Status    uint32
}

// EncodeReady is the ready line: this protocol's major, the host's build id
// and the grace in whole milliseconds. It refuses a build id that is not one
// token of printable ASCII without spaces, of at most 256 bytes, a negative
// grace, and a grace of 2^43 ms or more, which a LineReader cannot read back
// (0064-MADR L31).
func EncodeReady(buildID string, grace time.Duration) ([]byte, error) {
	if !validBuildID(buildID) {
		return nil, fmt.Errorf("proctree: the build id %q is not one token of printable ASCII of at most %d bytes", buildID, maxBuildID)
	}
	if grace < 0 {
		return nil, fmt.Errorf("proctree: a negative grace, %v", grace)
	}
	if grace.Milliseconds() >= 1<<graceBits { // L31
		return nil, fmt.Errorf("proctree: a grace of %v is 2^%d ms or more", grace, graceBits)
	}
	return fmt.Appendf(nil, "ready %d %s %d\n", ProtocolVersion, buildID, grace.Milliseconds()), nil
}

// EncodeStarted is the started line: the tool's pid and its start time, as
// StartTime reads it, 0 for none. It refuses a pid below 1.
func EncodeStarted(pid int, startTime uint64) ([]byte, error) {
	if pid < 1 {
		return nil, fmt.Errorf("proctree: a started line's pid %d", pid)
	}
	return fmt.Appendf(nil, "started %d %d\n", pid, startTime), nil
}

// EncodeFailed is the failed line, in place of started when the tool
// cannot be started (0064-MADR X10). text is sanitised as EncodeWarn's is.
func EncodeFailed(text string) []byte { return encodeText("failed", text) }

// EncodeWarn is a warn line. CR and LF in text become spaces, invalid UTF-8
// becomes U+FFFD, and the text is cut on a rune boundary to fit the line's
// bound (0064-MADR L2).
func EncodeWarn(text string) []byte { return encodeText("warn", text) }

// EncodeStuck is the stuck line, naming the processes still there WaitDelay
// after SIGKILL (0064-MADR X11): as many of pids as fit the line's bound. It
// refuses an empty list and a pid below 1.
func EncodeStuck(pids []int) ([]byte, error) {
	if len(pids) == 0 {
		return nil, errors.New("proctree: a stuck line names no process")
	}
	b := []byte("stuck")
	for _, p := range pids {
		if p < 1 {
			return nil, fmt.Errorf("proctree: a stuck line's pid %d", p)
		}
		s := strconv.Itoa(p)
		if len(b)+1+len(s)+1 > maxLine {
			break
		}
		b = append(append(b, ' '), s...)
	}
	return append(b, '\n'), nil
}

// EncodeExit is the exit line: the tool's raw wait status word.
func EncodeExit(status uint32) []byte { return fmt.Appendf(nil, "exit %d\n", status) }

func encodeText(verb, text string) []byte {
	text = strings.ToValidUTF8(text, "\uFFFD")
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	room := maxLine - len(verb) - 2 // the space and the LF
	if len(text) > room {
		cut := room
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	b := make([]byte, 0, len(verb)+len(text)+2)
	b = append(append(append(b, verb...), ' '), text...)
	return append(b, '\n')
}

// validBuildID reports whether id is one token of printable ASCII without
// spaces, of 1 to 256 bytes (0064-MADR S5).
func validBuildID(id string) bool {
	if id == "" || len(id) > maxBuildID {
		return false
	}
	for i := range len(id) {
		if id[i] <= ' ' || id[i] > '~' {
			return false
		}
	}
	return true
}

// LineReader reads the supervisor's lines, as a host reads them from
// HostPipes.Lines.
type LineReader struct {
	r      *bufio.Reader
	c      io.Closer   // the reader NewLineReader was given, when it is one
	closed atomic.Bool // Close has been called
	err    error       // sticky once the stream is broken or ended
}

// NewLineReader reads lines from r.
func NewLineReader(r io.Reader) *LineReader {
	lr := &LineReader{r: bufio.NewReaderSize(r, maxLine)}
	if c, ok := r.(io.Closer); ok {
		lr.c = c
	}
	return lr
}

// Close closes the reader NewLineReader was given, when it is an io.Closer,
// and returns that Close's error: for HostPipes.Lines, the read end of the
// supervisor's lines pipe, which a host closes once it is done with the
// supervisor, as it closes HostEnd and Log (0064-MADR L32), also after a
// Start that failed (L36). A second call, and every later one, closes
// nothing and returns nil (L34). Close does not wait for a Next in flight
// (L35). Over a pollable *os.File, such as an os.Pipe end (HostPipes.Lines),
// it ends that Next's read, which returns no line and an error that is
// os.ErrClosed. Over an *os.File in blocking mode (os.NewFile of a blocking
// descriptor, or any file after its Fd method is called) the Next keeps
// blocking until its read returns; over a reader that is not an io.Closer,
// Close closes nothing, returns nil, and cannot end the read. After Close
// every Next returns os.ErrClosed, even when whole lines were read ahead
// (L33).
func (lr *LineReader) Close() error {
	if !lr.closed.CompareAndSwap(false, true) { // L34: once
		return nil
	}
	if lr.c == nil {
		return nil
	}
	return lr.c.Close()
}

// Next returns the next line. It refuses an unknown verb, a malformed field,
// a ready line of another major (0064-MADR S6) and a line longer than 4096
// bytes with its LF (ErrLineTooLong), which a host reads as a malformed
// line. At the end of the stream it returns io.EOF after a final LF, and
// io.ErrUnexpectedEOF for a last line with no LF, which is never returned as
// a line (0064-MADR L9). After ErrLineTooLong, io.EOF or
// io.ErrUnexpectedEOF every call returns that error again. After Close it
// returns os.ErrClosed (L33).
func (lr *LineReader) Next() (Line, error) {
	if lr.closed.Load() { // L33
		return Line{}, os.ErrClosed
	}
	if lr.err != nil {
		return Line{}, lr.err
	}
	b, err := lr.r.ReadSlice('\n')
	switch {
	case err != nil && lr.closed.Load(): // L35: a read ended by Close
		lr.err = err
		if !errors.Is(err, os.ErrClosed) {
			lr.err = fmt.Errorf("%w: %w", os.ErrClosed, err)
		}
		return Line{}, lr.err
	case errors.Is(err, bufio.ErrBufferFull):
		lr.err = ErrLineTooLong
		return Line{}, lr.err
	case errors.Is(err, io.EOF) && len(b) == 0:
		lr.err = io.EOF
		return Line{}, lr.err
	case errors.Is(err, io.EOF):
		lr.err = io.ErrUnexpectedEOF // L9: a partial last line is no line
		return Line{}, lr.err
	case err != nil:
		lr.err = err
		return Line{}, err
	}
	return decodeLine(string(b[:len(b)-1]))
}

// decodeLine decodes one line without its LF.
func decodeLine(s string) (Line, error) {
	if !utf8.ValidString(s) {
		return Line{}, fmt.Errorf("proctree: a supervisor line is not UTF-8: %q", s)
	}
	verb, rest, _ := strings.Cut(s, " ")
	l := Line{Verb: verb}
	var err error
	switch verb {
	case "ready":
		err = decodeReady(&l, s, rest)
	case "started":
		err = decodeStarted(&l, s, rest)
	case "failed", "warn":
		if !strings.HasPrefix(s, verb+" ") || strings.ContainsRune(rest, '\r') {
			return Line{}, malformed(s)
		}
		l.Text = rest
	case "stuck":
		err = decodeStuck(&l, s, rest)
	case "exit":
		var st uint64
		if st, err = number(rest, 32); err == nil {
			l.Status = uint32(st) //nolint:gosec // G115: bounded to 32 bits by number
		}
	default:
		return Line{}, fmt.Errorf("proctree: an unknown supervisor line: %q", s)
	}
	if err != nil {
		return Line{}, fmt.Errorf("%w: %w", malformed(s), err)
	}
	return l, nil
}

func decodeReady(l *Line, s, rest string) error {
	f := strings.Split(rest, " ")
	if len(f) != 3 || !validBuildID(f[1]) {
		return malformed(s)
	}
	major, err := number(f[0], 31)
	if err != nil {
		return err
	}
	if major != ProtocolVersion {
		return fmt.Errorf("proctree: the supervisor speaks protocol %d, this host %d", major, ProtocolVersion)
	}
	ms, err := number(f[2], graceBits)
	if err != nil {
		return err
	}
	l.Major, l.BuildID, l.Grace = int(major), f[1], time.Duration(ms)*time.Millisecond //nolint:gosec // G115: bounded to graceBits
	return nil
}

func decodeStarted(l *Line, s, rest string) error {
	f := strings.Split(rest, " ")
	if len(f) != 2 {
		return malformed(s)
	}
	pid, err := pidField(f[0])
	if err != nil {
		return err
	}
	start, err := number(f[1], 64)
	if err != nil {
		return err
	}
	l.Pid, l.StartTime = pid, start
	return nil
}

func decodeStuck(l *Line, s, rest string) error {
	if rest == "" {
		return malformed(s)
	}
	for f := range strings.SplitSeq(rest, " ") {
		pid, err := pidField(f)
		if err != nil {
			return err
		}
		l.Pids = append(l.Pids, pid)
	}
	return nil
}

func malformed(s string) error { return fmt.Errorf("proctree: a malformed supervisor line: %q", s) }

// number parses a canonical decimal of at most bits bits: digits only, no
// sign, no leading zero but "0" itself, so that a decoded line encodes back
// to itself.
func number(s string, bits int) (uint64, error) {
	if s == "" || len(s) > 1 && s[0] == '0' || strings.TrimLeft(s, "0123456789") != "" {
		return 0, fmt.Errorf("proctree: %q is not a decimal number", s)
	}
	return strconv.ParseUint(s, 10, bits)
}

func pidField(s string) (int, error) {
	p, err := number(s, 31)
	if err != nil {
		return 0, err
	}
	if p < 1 {
		return 0, fmt.Errorf("proctree: pid %d", p)
	}
	return int(p), nil //nolint:gosec // G115: bounded to 31 bits by number
}

// DecodeExit splits a raw wait status word as wait(2) does: an exit of the
// process's own, with its code, or the signal that ended it, with the core
// bit (0x80) as CoreDumped and Code -1 (0064-MADR L1). The supervisor writes
// the word; the host reads it with this.
func DecodeExit(status uint32) WaitStatus {
	if status&0x7f == 0 {
		return WaitStatus{Code: int(status>>8) & 0xff, Exited: true}
	}
	return WaitStatus{Code: -1, Signal: syscall.Signal(status & 0x7f), CoreDumped: status&0x80 != 0}
}

// encodeStatus is a WaitStatus as the raw wait status word DecodeExit
// splits: an exit's code << 8; a signal, with 0x80 when it dumped core.
func encodeStatus(s WaitStatus) uint32 {
	if s.Exited {
		return uint32(s.Code&0xff) << 8
	}
	w := uint32(s.Signal) & 0x7f //nolint:gosec // G115: masked to 7 bits
	if s.CoreDumped {
		w |= 0x80
	}
	return w
}

// lineWriter writes the supervisor's lines on fdLines, one write each,
// through one mutex (0064-MADR L2). A write error is ignored: after the
// host's end the lines have no reader, and the supervisor's work goes on
// (0064-MADR X12).
type lineWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (lw *lineWriter) write(b []byte) {
	if b == nil {
		return
	}
	lw.mu.Lock()
	defer lw.mu.Unlock()
	_, _ = lw.w.Write(b) //nolint:errcheck // X12: a host gone is no reason to stop
}
