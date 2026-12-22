//go:build windows

package agentproc

import "github.com/maccavelli/acp-go-sdk2/proctree"

// attachDelay is proctree's AttachDelay, which the suspended-start
// test sets.
var attachDelay = &proctree.AttachDelay
