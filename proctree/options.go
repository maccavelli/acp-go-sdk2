package proctree

// Option changes how Prepare readies a process and what tree is made for it.
type Option func(*settings)

// settings are the options a call was given.
type settings struct {
	breakaway bool // the Windows job allows breakaway
	session   bool // the process leads a session of its own on Unix
}

// WithBreakaway has the Windows job allow breakaway
// (JOB_OBJECT_LIMIT_BREAKAWAY_OK): a process started with
// CREATE_BREAKAWAY_FROM_JOB is then outside the job, as a process that
// starts a session of its own is outside the process group on Unix. The
// default is to be no breakaway (0087 R4, R5); until Watch takes the options
// (0064-PLAN-export-the-process-tree-and-supervisor.md, P2), Attach's job
// allows breakaway whether or not this is given. It does nothing elsewhere.
func WithBreakaway() Option { return func(s *settings) { s.breakaway = true } }

// WithSession has Prepare, on Unix, set Setsid alone, so that the process
// leads a new session with no controlling terminal as well as its own process
// group (0087 R6). It does nothing on Windows or where there is no group.
func WithSession() Option { return func(s *settings) { s.session = true } }
