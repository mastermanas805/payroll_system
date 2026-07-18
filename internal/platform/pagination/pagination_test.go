package pagination

import "testing"

func TestDefaultRequest(t *testing.T) {
	got := DefaultRequest()
	want := Request{Limit: 50, Offset: 0}
	if got != want {
		t.Fatalf("DefaultRequest() = %+v, want %+v", got, want)
	}
}

func TestRequest_Normalize(t *testing.T) {
	cases := []struct {
		name  string
		input Request
		want  Request
	}{
		{"zero limit clamps to 50", Request{Limit: 0, Offset: 0}, Request{Limit: 50, Offset: 0}},
		{"negative limit clamps to 50", Request{Limit: -10, Offset: 0}, Request{Limit: 50, Offset: 0}},
		{"limit over 200 clamps to 50", Request{Limit: 201, Offset: 0}, Request{Limit: 50, Offset: 0}},
		{"limit exactly 200 passes through", Request{Limit: 200, Offset: 0}, Request{Limit: 200, Offset: 0}},
		{"negative offset clamps to 0", Request{Limit: 20, Offset: -5}, Request{Limit: 20, Offset: 0}},
		{"valid limit/offset passes through unchanged", Request{Limit: 25, Offset: 100}, Request{Limit: 25, Offset: 100}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.input.Normalize()
			if got != tc.want {
				t.Errorf("Normalize(%+v) = %+v, want %+v", tc.input, got, tc.want)
			}
		})
	}
}

func TestResponse_Fields(t *testing.T) {
	r := Response[string]{Items: []string{"a", "b"}, TotalCount: 2}
	if len(r.Items) != 2 || r.TotalCount != 2 {
		t.Fatalf("unexpected Response[T] value: %+v", r)
	}
}
