package gobase

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

// mockRunner implements MigrationRunner for testing
type mockRunner struct {
	runCalled      bool
	rollbackCalled bool
	runErr         error
	rollbackErr    error
}

func (m *mockRunner) Run(ctx context.Context, tx *sql.Tx) error {
	m.runCalled = true
	return m.runErr
}

func (m *mockRunner) Rollback(ctx context.Context, tx *sql.Tx) error {
	m.rollbackCalled = true
	return m.rollbackErr
}

func TestRegisterMigrationRunner(t *testing.T) {
	// Clean up before test
	ClearMigrationRunners()
	defer ClearMigrationRunners()

	runner := &mockRunner{}
	RegisterMigrationRunner("test-runner-1", runner)

	// Verify runner is registered
	got, err := GetMigrationRunner("test-runner-1")
	if err != nil {
		t.Fatalf("GetMigrationRunner failed: %v", err)
	}
	if got != runner {
		t.Error("GetMigrationRunner returned different runner instance")
	}
}

func TestRegisterMigrationRunnerPanicsOnDuplicate(t *testing.T) {
	ClearMigrationRunners()
	defer ClearMigrationRunners()

	runner := &mockRunner{}
	RegisterMigrationRunner("duplicate-test", runner)

	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic on duplicate registration")
		}
	}()

	// This should panic
	RegisterMigrationRunner("duplicate-test", &mockRunner{})
}

func TestGetMigrationRunnerNotFound(t *testing.T) {
	ClearMigrationRunners()
	defer ClearMigrationRunners()

	_, err := GetMigrationRunner("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent runner")
	}
	if !strings.Contains(err.Error(), "not registered") {
		t.Errorf("expected 'not registered' error, got: %v", err)
	}
}

func TestUnregisterMigrationRunner(t *testing.T) {
	ClearMigrationRunners()
	defer ClearMigrationRunners()

	runner := &mockRunner{}
	RegisterMigrationRunner("to-remove", runner)

	// Verify it exists
	_, err := GetMigrationRunner("to-remove")
	if err != nil {
		t.Fatalf("runner should exist: %v", err)
	}

	// Unregister
	removed := UnregisterMigrationRunner("to-remove")
	if !removed {
		t.Error("UnregisterMigrationRunner should return true")
	}

	// Verify it's gone
	_, err = GetMigrationRunner("to-remove")
	if err == nil {
		t.Error("runner should not exist after unregister")
	}

	// Unregister again should return false
	removed = UnregisterMigrationRunner("to-remove")
	if removed {
		t.Error("UnregisterMigrationRunner should return false for nonexistent")
	}
}

func TestListMigrationRunners(t *testing.T) {
	ClearMigrationRunners()
	defer ClearMigrationRunners()

	RegisterMigrationRunner("runner-a", &mockRunner{})
	RegisterMigrationRunner("runner-b", &mockRunner{})
	RegisterMigrationRunner("runner-c", &mockRunner{})

	ids := ListMigrationRunners()
	if len(ids) != 3 {
		t.Errorf("expected 3 runners, got %d", len(ids))
	}

	// Check all IDs are present (order not guaranteed)
	idSet := make(map[string]bool)
	for _, id := range ids {
		idSet[id] = true
	}
	for _, expected := range []string{"runner-a", "runner-b", "runner-c"} {
		if !idSet[expected] {
			t.Errorf("expected runner %q in list", expected)
		}
	}
}

func TestParseChangelogWithRunMigration(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<runMigration runner="my-data-migration"/>
		</change>
	</gobase>`

	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(changelog.Changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changelog.Changes))
	}

	change := changelog.Changes[0]
	if change.RunnerRef == nil {
		t.Fatal("expected RunnerRef to be set")
	}
	if change.RunnerRef.Runner != "my-data-migration" {
		t.Errorf("expected runner 'my-data-migration', got %q", change.RunnerRef.Runner)
	}
}

func TestParseChangelogRejectsBothSQLAndRunner(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<sql>CREATE TABLE foo (id INT)</sql>
			<runMigration runner="my-migration"/>
		</change>
	</gobase>`

	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error when both SQL and runMigration are present")
	}
	if !strings.Contains(err.Error(), "can only have one") {
		t.Errorf("expected 'can only have one' error, got: %v", err)
	}
}

func TestParseChangelogRejectsEmptyChange(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<comment>No SQL or runner</comment>
		</change>
	</gobase>`

	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error when neither SQL nor runMigration are present")
	}
	if !strings.Contains(err.Error(), "must have one of") {
		t.Errorf("expected 'must have one of' error, got: %v", err)
	}
}

func TestCalculateChecksumWithRunner(t *testing.T) {
	changeWithSQL := Change{
		ID:     "001",
		Author: "dev",
		SQL:    "CREATE TABLE foo (id INT)",
	}

	changeWithRunner := Change{
		ID:        "001",
		Author:    "dev",
		RunnerRef: &RunnerRef{Runner: "my-migration"},
	}

	checksumSQL := calculateChecksum(changeWithSQL)
	checksumRunner := calculateChecksum(changeWithRunner)

	// Checksums should be different
	if checksumSQL == checksumRunner {
		t.Error("SQL and runner changesets should have different checksums")
	}

	// Same runner should produce same checksum
	changeWithRunner2 := Change{
		ID:        "001",
		Author:    "dev",
		RunnerRef: &RunnerRef{Runner: "my-migration"},
	}
	checksumRunner2 := calculateChecksum(changeWithRunner2)
	if checksumRunner != checksumRunner2 {
		t.Error("identical runner changesets should have same checksum")
	}

	// Different runner should produce different checksum
	changeWithRunner3 := Change{
		ID:        "001",
		Author:    "dev",
		RunnerRef: &RunnerRef{Runner: "different-migration"},
	}
	checksumRunner3 := calculateChecksum(changeWithRunner3)
	if checksumRunner == checksumRunner3 {
		t.Error("different runner changesets should have different checksums")
	}
}

func TestMockRunnerInterface(t *testing.T) {
	// Verify mockRunner implements MigrationRunner
	var _ MigrationRunner = &mockRunner{}

	runner := &mockRunner{
		runErr:      errors.New("run error"),
		rollbackErr: errors.New("rollback error"),
	}

	ctx := context.Background()

	err := runner.Run(ctx, nil)
	if !runner.runCalled {
		t.Error("Run should have been called")
	}
	if err == nil || err.Error() != "run error" {
		t.Errorf("expected 'run error', got: %v", err)
	}

	err = runner.Rollback(ctx, nil)
	if !runner.rollbackCalled {
		t.Error("Rollback should have been called")
	}
	if err == nil || err.Error() != "rollback error" {
		t.Errorf("expected 'rollback error', got: %v", err)
	}
}

func TestParseChangelogWithSqlFile(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<sqlFile path="migrations/001_create_users.sql" rollback="migrations/001_rollback.sql"/>
		</change>
	</gobase>`

	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(changelog.Changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changelog.Changes))
	}

	change := changelog.Changes[0]
	if change.SqlFile == nil {
		t.Fatal("expected SqlFile to be set")
	}
	if change.SqlFile.Path != "migrations/001_create_users.sql" {
		t.Errorf("expected path 'migrations/001_create_users.sql', got %q", change.SqlFile.Path)
	}
	if change.SqlFile.Rollback != "migrations/001_rollback.sql" {
		t.Errorf("expected rollback 'migrations/001_rollback.sql', got %q", change.SqlFile.Rollback)
	}
}

func TestParseChangelogRejectsSqlFileAndSQL(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<sql>CREATE TABLE foo (id INT)</sql>
			<sqlFile path="migrations/001.sql"/>
		</change>
	</gobase>`

	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error when both SQL and sqlFile are present")
	}
	if !strings.Contains(err.Error(), "can only have one") {
		t.Errorf("expected 'can only have one' error, got: %v", err)
	}
}

func TestCalculateChecksumWithSqlFile(t *testing.T) {
	changeWithSQL := Change{
		ID:     "001",
		Author: "dev",
		SQL:    "CREATE TABLE foo (id INT)",
	}

	changeWithSqlFile := Change{
		ID:      "001",
		Author:  "dev",
		SqlFile: &SqlFile{Path: "migrations/001.sql"},
	}

	checksumSQL := calculateChecksum(changeWithSQL)
	checksumSqlFile := calculateChecksum(changeWithSqlFile)

	// Checksums should be different
	if checksumSQL == checksumSqlFile {
		t.Error("SQL and sqlFile changesets should have different checksums")
	}

	// Same sqlFile path should produce same checksum
	changeWithSqlFile2 := Change{
		ID:      "001",
		Author:  "dev",
		SqlFile: &SqlFile{Path: "migrations/001.sql"},
	}
	checksumSqlFile2 := calculateChecksum(changeWithSqlFile2)
	if checksumSqlFile != checksumSqlFile2 {
		t.Error("identical sqlFile changesets should have same checksum")
	}

	// Different path should produce different checksum
	changeWithSqlFile3 := Change{
		ID:      "001",
		Author:  "dev",
		SqlFile: &SqlFile{Path: "migrations/002.sql"},
	}
	checksumSqlFile3 := calculateChecksum(changeWithSqlFile3)
	if checksumSqlFile == checksumSqlFile3 {
		t.Error("different sqlFile paths should have different checksums")
	}
}
