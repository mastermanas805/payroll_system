package idgen

import "github.com/google/uuid"

// New returns a new random unique ID, used for every domain aggregate's ID
// field (stored as SQLite TEXT primary keys).
func New() string {
	return uuid.NewString()
}
