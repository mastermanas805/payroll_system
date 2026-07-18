package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

func TestJurisdictionRepository_SaveAndFindByID(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewJurisdictionRepository(db)
	ctx := context.Background()

	want := &domain.Jurisdiction{
		ID:             "jur-1",
		Region:         "IN",
		PayoutCurrency: domain.Currency("INR"),
		Tax:            domain.TaxRule{Bps: 1000},
		PF:             domain.PFRule{Bps: 1200},
		Insurance: domain.InsuranceRule{
			Premium: domain.Money{AmountMinor: 50000, Currency: domain.Currency("INR")},
		},
	}

	if err := repo.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.FindByID(ctx, "jur-1")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if *got != *want {
		t.Fatalf("round trip mismatch:\n got  %+v\n want %+v", got, want)
	}
}

func TestJurisdictionRepository_FindByID_NotFound(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewJurisdictionRepository(db)
	if _, err := repo.FindByID(context.Background(), "does-not-exist"); err != domain.ErrJurisdictionNotFound {
		t.Fatalf("FindByID error = %v, want ErrJurisdictionNotFound", err)
	}
}

func TestJurisdictionRepository_Update(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewJurisdictionRepository(db)
	ctx := context.Background()

	original := &domain.Jurisdiction{
		ID:             "jur-2",
		Region:         "US",
		PayoutCurrency: domain.Currency("USD"),
		Tax:            domain.TaxRule{Bps: 2000},
		PF:             domain.PFRule{Bps: 0},
		Insurance: domain.InsuranceRule{
			Premium: domain.Money{AmountMinor: 10000, Currency: domain.Currency("USD")},
		},
	}
	if err := repo.Save(ctx, original); err != nil {
		t.Fatalf("Save: %v", err)
	}

	updated := &domain.Jurisdiction{
		ID:             "jur-2",
		Region:         "US",
		PayoutCurrency: domain.Currency("USD"),
		Tax:            domain.TaxRule{Bps: 2500},
		PF:             domain.PFRule{Bps: 300},
		Insurance: domain.InsuranceRule{
			Premium: domain.Money{AmountMinor: 15000, Currency: domain.Currency("USD")},
		},
	}
	if err := repo.Update(ctx, updated); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.FindByID(ctx, "jur-2")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if *got != *updated {
		t.Fatalf("after Update:\n got  %+v\n want %+v", got, updated)
	}
}

func TestJurisdictionRepository_Update_NotFound(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := sqlite.NewJurisdictionRepository(db)
	err = repo.Update(context.Background(), &domain.Jurisdiction{ID: "no-such-id"})
	if err != domain.ErrJurisdictionNotFound {
		t.Fatalf("Update error = %v, want ErrJurisdictionNotFound", err)
	}
}
