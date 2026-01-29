package gobase

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
)

// MigrationRunner defines the interface for programmatic migrations.
// Implement this interface when SQL alone is insufficient (e.g., data transformations,
// external API calls, complex business logic).
type MigrationRunner interface {
	// Run executes the migration within the given transaction.
	// The transaction is managed by gobase - do not commit or rollback.
	Run(ctx context.Context, tx *sql.Tx) error

	// Rollback reverts the migration within the given transaction.
	// The transaction is managed by gobase - do not commit or rollback.
	Rollback(ctx context.Context, tx *sql.Tx) error
}

// registry holds registered migration runners
var (
	runnerRegistry = make(map[string]MigrationRunner)
	runnerMu       sync.RWMutex
)

// RegisterMigrationRunner registers a migration runner with the given ID.
// This should typically be called during package initialization (init functions).
// Panics if a runner with the same ID is already registered.
func RegisterMigrationRunner(id string, runner MigrationRunner) {
	runnerMu.Lock()
	defer runnerMu.Unlock()

	if _, exists := runnerRegistry[id]; exists {
		panic(fmt.Sprintf("gobase: migration runner %q already registered", id))
	}
	runnerRegistry[id] = runner
}

// GetMigrationRunner retrieves a registered migration runner by ID.
// Returns an error if the runner is not found.
func GetMigrationRunner(id string) (MigrationRunner, error) {
	runnerMu.RLock()
	defer runnerMu.RUnlock()

	runner, exists := runnerRegistry[id]
	if !exists {
		return nil, fmt.Errorf("migration runner %q not registered", id)
	}
	return runner, nil
}

// UnregisterMigrationRunner removes a migration runner from the registry.
// Useful for testing. Returns true if the runner was found and removed.
func UnregisterMigrationRunner(id string) bool {
	runnerMu.Lock()
	defer runnerMu.Unlock()

	if _, exists := runnerRegistry[id]; exists {
		delete(runnerRegistry, id)
		return true
	}
	return false
}

// ClearMigrationRunners removes all registered migration runners.
// Useful for testing.
func ClearMigrationRunners() {
	runnerMu.Lock()
	defer runnerMu.Unlock()

	runnerRegistry = make(map[string]MigrationRunner)
}

// ListMigrationRunners returns a list of all registered runner IDs.
func ListMigrationRunners() []string {
	runnerMu.RLock()
	defer runnerMu.RUnlock()

	ids := make([]string, 0, len(runnerRegistry))
	for id := range runnerRegistry {
		ids = append(ids, id)
	}
	return ids
}
