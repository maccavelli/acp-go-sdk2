package load

import (
	"encoding/json"
	"testing"
)

// TestLoadsMinItemsIfThen requires the loader to read the keywords schema
// 1.35.0's unstable file uses, minItems, if and then, so the strict decode
// does not refuse the file; the model decides what each means where it stands
// (0059-MADR-promote-stable-subagents-and-plan-operations.md, D4).
func TestLoadsMinItemsIfThen(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		`{"type":"array","items":{"type":"string"},"minItems":1}`,
		`{"type":"object","if":{"required":["a"]},"then":{"required":["b"]}}`,
	} {
		var d Definition
		if err := json.Unmarshal([]byte(src), &d); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}
