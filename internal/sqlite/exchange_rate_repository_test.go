package sqlite_test

import (
	"context"
	"testing"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

func TestExchangeRateRepository_SaveAndFindRate(t *testing.T) {
	db := openAndMigrate(t)
	repo := sqlite.NewExchangeRateRepository(db)
	ctx := context.Background()

	rate := &domain.ExchangeRate{
		ID:            "rate-1",
		FromCurrency:  "USD",
		ToCurrency:    "INR",
		RateMicros:    83_000_000,
		EffectiveDate: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	if err := repo.Save(ctx, rate); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.FindRate(ctx, "USD", "INR", time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("FindRate: %v", err)
	}
	if got.ID != rate.ID || got.FromCurrency != rate.FromCurrency || got.ToCurrency != rate.ToCurrency ||
		got.RateMicros != rate.RateMicros || !got.EffectiveDate.Equal(rate.EffectiveDate) {
		t.Fatalf("FindRate mismatch:\n got  %+v\n want %+v", got, rate)
	}
}

func TestExchangeRateRepository_FindRate_NotFound(t *testing.T) {
	db := openAndMigrate(t)
	repo := sqlite.NewExchangeRateRepository(db)

	_, err := repo.FindRate(context.Background(), "USD", "EUR", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != domain.ErrExchangeRateNotFound {
		t.Fatalf("FindRate error = %v, want ErrExchangeRateNotFound", err)
	}
}

// TestExchangeRateRepository_FindRate_PicksLatestApplicable is the DoD's
// versioning check: with three rows at different effective_dates for the same
// currency pair, FindRate(asOf) must return the one with the greatest
// effective_date that is still <= asOf — not the newest row overall, and not
// the oldest.
func TestExchangeRateRepository_FindRate_PicksLatestApplicable(t *testing.T) {
	db := openAndMigrate(t)
	repo := sqlite.NewExchangeRateRepository(db)
	ctx := context.Background()

	jan := &domain.ExchangeRate{
		ID: "rate-jan", FromCurrency: "USD", ToCurrency: "INR",
		RateMicros: 82_000_000, EffectiveDate: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	apr := &domain.ExchangeRate{
		ID: "rate-apr", FromCurrency: "USD", ToCurrency: "INR",
		RateMicros: 83_500_000, EffectiveDate: time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC),
	}
	jul := &domain.ExchangeRate{
		ID: "rate-jul", FromCurrency: "USD", ToCurrency: "INR",
		RateMicros: 85_000_000, EffectiveDate: time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC),
	}
	// Insert out of chronological order to make sure FindRate isn't
	// accidentally relying on insertion order.
	for _, r := range []*domain.ExchangeRate{jul, jan, apr} {
		if err := repo.Save(ctx, r); err != nil {
			t.Fatalf("Save(%s): %v", r.ID, err)
		}
	}

	// asOf a date strictly between jan and apr's effective dates: must pick jan.
	asOf := time.Date(2025, 2, 15, 0, 0, 0, 0, time.UTC)
	got, err := repo.FindRate(ctx, "USD", "INR", asOf)
	if err != nil {
		t.Fatalf("FindRate: %v", err)
	}
	if got.ID != jan.ID {
		t.Fatalf("FindRate(asOf=%v) = %s, want %s", asOf, got.ID, jan.ID)
	}

	// asOf a date strictly between apr and jul's effective dates: must pick apr.
	asOf2 := time.Date(2025, 5, 20, 0, 0, 0, 0, time.UTC)
	got2, err := repo.FindRate(ctx, "USD", "INR", asOf2)
	if err != nil {
		t.Fatalf("FindRate: %v", err)
	}
	if got2.ID != apr.ID {
		t.Fatalf("FindRate(asOf=%v) = %s, want %s", asOf2, got2.ID, apr.ID)
	}

	// asOf exactly jul's effective date: must pick jul.
	got3, err := repo.FindRate(ctx, "USD", "INR", jul.EffectiveDate)
	if err != nil {
		t.Fatalf("FindRate: %v", err)
	}
	if got3.ID != jul.ID {
		t.Fatalf("FindRate(asOf=jul) = %s, want %s", got3.ID, jul.ID)
	}

	// asOf before every row: not found.
	_, err = repo.FindRate(ctx, "USD", "INR", time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != domain.ErrExchangeRateNotFound {
		t.Fatalf("FindRate(before all) error = %v, want ErrExchangeRateNotFound", err)
	}
}
