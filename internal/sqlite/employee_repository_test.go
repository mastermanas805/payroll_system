package sqlite_test

import (
	"context"
	"path/filepath"
	"sort"
	"testing"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

func TestEmployeeRepository_SaveAndFindByID(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewEmployeeRepository(db)
	ctx := context.Background()

	want := &domain.Employee{
		ID:   "emp-1",
		Name: "Ada Lovelace",
		Contact: domain.ContactInfo{
			Email: "ada@example.com",
			Phone: "+1-555-0100",
		},
	}

	if err := repo.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.FindByID(ctx, "emp-1")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if *got != *want {
		t.Fatalf("round trip mismatch:\n got  %+v\n want %+v", got, want)
	}
}

func TestEmployeeRepository_FindByID_NotFound(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewEmployeeRepository(db)
	if _, err := repo.FindByID(context.Background(), "does-not-exist"); err != domain.ErrNotFound {
		t.Fatalf("FindByID error = %v, want ErrNotFound", err)
	}
}

func TestEmployeeRepository_FindAll(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewEmployeeRepository(db)
	ctx := context.Background()

	want := []domain.Employee{
		{ID: "emp-a", Name: "Alice", Contact: domain.ContactInfo{Email: "alice@example.com"}},
		{ID: "emp-b", Name: "Bob", Contact: domain.ContactInfo{Email: "bob@example.com"}},
		{ID: "emp-c", Name: "Carol", Contact: domain.ContactInfo{Email: "carol@example.com"}},
	}
	for _, e := range want {
		e := e
		if err := repo.Save(ctx, &e); err != nil {
			t.Fatalf("Save(%s): %v", e.ID, err)
		}
	}

	got, err := repo.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("FindAll returned %d employees, want %d", len(got), len(want))
	}
	sort.Slice(got, func(i, j int) bool { return got[i].ID < got[j].ID })
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("employee[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}
