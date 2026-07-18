package authctx

import "context"

// Role is the actor's role as carried in the JWT "role" claim.
type Role string

const (
	RoleHRAdmin  Role = "HR_ADMIN"
	RoleEmployee Role = "EMPLOYEE"
)

// Actor is the authenticated caller, populated from JWT claims by the
// Authenticate middleware: sub -> ID, role -> Role.
type Actor struct {
	ID   string
	Role Role
}

type contextKey struct{}

var actorKey = contextKey{}

// WithActor returns a copy of ctx carrying actor.
func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorKey, actor)
}

// ActorFromContext returns the Actor stored in ctx by WithActor, and whether
// one was present.
func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorKey).(Actor)
	return actor, ok
}
