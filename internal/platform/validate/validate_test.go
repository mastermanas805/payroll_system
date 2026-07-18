package validate

import (
	"strings"
	"testing"
)

func TestNotBlank(t *testing.T) {
	cases := []struct {
		name   string
		value  string
		wantOk bool
	}{
		{"empty string is blank", "", true},
		{"whitespace-only string is blank", "   \t\n ", true},
		{"non-blank string is fine", "hello", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fe, ok := NotBlank("field", tc.value)
			if ok != tc.wantOk {
				t.Fatalf("NotBlank(%q) ok = %v, want %v", tc.value, ok, tc.wantOk)
			}
			if ok {
				if fe.Field != "field" {
					t.Errorf("FieldError.Field = %q, want %q", fe.Field, "field")
				}
				if fe.Reason == "" {
					t.Error("FieldError.Reason should not be empty")
				}
			}
		})
	}
}

func TestPositive(t *testing.T) {
	cases := []struct {
		name   string
		value  int64
		wantOk bool
	}{
		{"zero is not positive", 0, true},
		{"negative is not positive", -5, true},
		{"positive value is fine", 1, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fe, ok := Positive("amount", tc.value)
			if ok != tc.wantOk {
				t.Fatalf("Positive(%d) ok = %v, want %v", tc.value, ok, tc.wantOk)
			}
			if ok {
				if fe.Field != "amount" {
					t.Errorf("FieldError.Field = %q, want %q", fe.Field, "amount")
				}
				if fe.Reason == "" {
					t.Error("FieldError.Reason should not be empty")
				}
			}
		})
	}
}

func TestFieldError_Error(t *testing.T) {
	fe := FieldError{Field: "name", Reason: "must not be blank"}
	want := "name: must not be blank"
	if got := fe.Error(); got != want {
		t.Fatalf("FieldError.Error() = %q, want %q", got, want)
	}
}

func TestErrors_Error_JoinsAllFieldErrors(t *testing.T) {
	errs := Errors{
		{Field: "name", Reason: "must not be blank"},
		{Field: "amount", Reason: "must be positive"},
		{Field: "email", Reason: "must not be blank"},
	}

	joined := errs.Error()

	for _, field := range []string{"name", "amount", "email"} {
		if !strings.Contains(joined, field) {
			t.Errorf("Errors.Error() = %q, expected it to contain field name %q", joined, field)
		}
	}
}

func TestErrors_ImplementsError(t *testing.T) {
	var err error = Errors{{Field: "x", Reason: "bad"}}
	if err.Error() == "" {
		t.Fatal("expected non-empty error string")
	}
}
