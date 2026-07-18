package idgen

import (
	"testing"

	"github.com/google/uuid"
)

func TestNew_UniqueAndValidUUID(t *testing.T) {
	const n = 1000
	seen := make(map[string]bool, n)

	for i := 0; i < n; i++ {
		id := New()
		if id == "" {
			t.Fatalf("New() returned empty string on iteration %d", i)
		}
		if seen[id] {
			t.Fatalf("New() returned duplicate id %q on iteration %d", id, i)
		}
		seen[id] = true

		if _, err := uuid.Parse(id); err != nil {
			t.Fatalf("New() returned %q which is not a valid UUID: %v", id, err)
		}
	}

	if len(seen) != n {
		t.Fatalf("expected %d unique ids, got %d", n, len(seen))
	}
}
