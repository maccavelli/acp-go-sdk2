package model

import (
	"strings"
	"testing"
)

// TestFlatVariantGates requires the pin's shape to gate each added field by
// the discriminator values of the members that declare it, and to name every
// member's value, so the variant keeps its keys only under another value
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D5, row S22).
func TestFlatVariantGates(t *testing.T) {
	t.Parallel()
	m, err := buildDefs(t, flatFixture("", flatE))
	if err != nil {
		t.Fatal(err)
	}
	for _, vi := range m.Type("S").Variants {
		if vi.DiscValue != "idle" {
			continue
		}
		flat := vi.Inline.Flat
		if flat == nil || flat.Disc != "k" || len(flat.Gates) != 1 || flat.Gates[0].Field != "Err" ||
			strings.Join(flat.Gates[0].Values, ",") != "e" || strings.Join(flat.Named, ",") != "a,e" {
			t.Errorf("Flat %+v, want Err gated under e, a and e named, keyed by k", flat)
		}
		return
	}
	t.Fatal("S has no idle variant")
}
