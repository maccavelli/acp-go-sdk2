package proctree

// Option changes how Prepare readies a process and what tree is made for it.
type Option func(*settings)

// settings are the options a call was given.
type settings struct {
	breakaway bool // the Windows job allows breakaway
	session   bool // the process leads a session of its own on Unix
}

// apply returns the settings opts make.
func apply(opts []Option) settings {
	var s settings
	for _, o := range opts {
		o(&s)
	}
	return s
}

// WithBreakaway has the Windows job that Watch and Attach make allow
// breakaway (JOB_OBJECT_LIMIT_BREAKAWAY_OK): a process started with
// CREATE_BREAKAWAY_FROM_JOB is then outside the job, as a process that
// starts a session of its own is outside the process group on Unix. Without
// it the job allows none (0087 R4, R5). It does nothing elsewhere.
func WithBreakaway() Option { return func(s *settings) { s.breakaway = true } }

// WithSession has Prepare, on Unix, set Setsid alone, so that the process
// leads a new session with no controlling terminal as well as its own process
// group (0087 R6). It does nothing on Windows or where there is no group.
func WithSession() Option { return func(s *settings) { s.session = true } }
