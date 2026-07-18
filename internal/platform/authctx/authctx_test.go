package authctx

import (
	"context"
	"testing"
)

func TestWithActor_ActorFromContext_RoundTrip(t *testing.T) {
	want := Actor{ID: "emp-123", Role: RoleHRAdmin}
	ctx := WithActor(context.Background(), want)

	got, ok := ActorFromContext(ctx)
	if !ok {
		t.Fatal("ActorFromContext() ok = false, want true")
	}
	if got != want {
		t.Fatalf("ActorFromContext() = %+v, want %+v", got, want)
	}
}

func TestWithActor_ActorFromContext_EmployeeRole(t *testing.T) {
	want := Actor{ID: "emp-456", Role: RoleEmployee}
	ctx := WithActor(context.Background(), want)

	got, ok := ActorFromContext(ctx)
	if !ok || got != want {
		t.Fatalf("ActorFromContext() = %+v, %v; want %+v, true", got, ok, want)
	}
}

func TestActorFromContext_NoActorPresent(t *testing.T) {
	_, ok := ActorFromContext(context.Background())
	if ok {
		t.Fatal("ActorFromContext(context.Background()) ok = true, want false")
	}
}
