//go:build !unix

package proctree

import (
	"errors"
	"fmt"
	"os"
)

// Config is what a host passes to IfAsked
// (0064-MADR-export-the-process-tree-and-supervisor.md, S5), as on Unix,
// where it is also SupervisorCommand's: Sentinel, the environment variable
// whose presence asks this process to serve as a supervisor; LeadingFlag, the
// supervisor's first argument; Name, its argv[0], at most 15 bytes; and
// BuildID, the host's own identity. A Config is valid when every string is
// non-empty, Name is at most 15 bytes, and BuildID is not nil (L10). There is
// no supervisor here (S8).
type Config struct {
	Sentinel    string
	LeadingFlag string
	Name        string
	BuildID     func() string
}

// maxName is Name's bound, as on Unix.
const maxName = 15

func (c Config) validate() error {
	switch {
	case c.Sentinel == "":
		return errors.New("proctree: Config.Sentinel is empty")
	case c.LeadingFlag == "":
		return errors.New("proctree: Config.LeadingFlag is empty")
	case c.Name == "":
		return errors.New("proctree: Config.Name is empty")
	case len(c.Name) > maxName:
		return fmt.Errorf("proctree: Config.Name %q is longer than %d bytes", c.Name, maxName)
	case c.BuildID == nil:
		return errors.New("proctree: Config.BuildID is nil")
	}
	return nil
}

// IfAsked returns at once, touching nothing, when the sentinel is not set.
// There is no supervisor here (0064-MADR S8), so under the sentinel it writes
// one message to standard error naming the variable to unset, and exits 2,
// as on Unix without the supervisor's descriptors (L4). It panics on an
// invalid Config, before it reads the environment (L10).
func IfAsked(cfg Config) {
	if err := cfg.validate(); err != nil {
		panic(err)
	}
	if _, ok := os.LookupEnv(cfg.Sentinel); !ok {
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "%s: the environment variable %s is set, but this system runs no supervisor; unset %s\n",
		cfg.Name, cfg.Sentinel, cfg.Sentinel)
	os.Exit(2)
}
