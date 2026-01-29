package gobase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidXMLFiles tests that all valid XML files in tests/ directory parse successfully
func TestValidXMLFiles(t *testing.T) {
	tests := []struct {
		filename        string
		expectedChanges int
		expectedTable   string
		description     string
	}{
		{
			filename:        "gobase_changelog1.xml",
			expectedChanges: 2,
			expectedTable:   "gobase_dbchangelog",
			description:     "original changelog with SQL and conditions",
		},
		{
			filename:        "valid_sqlfile.xml",
			expectedChanges: 2,
			expectedTable:   "test_migrations",
			description:     "changelog using sqlFile elements",
		},
		{
			filename:        "valid_runner.xml",
			expectedChanges: 2,
			expectedTable:   "test_migrations",
			description:     "changelog using runMigration elements",
		},
		{
			filename:        "valid_mixed.xml",
			expectedChanges: 4,
			expectedTable:   "mixed_migrations",
			description:     "changelog with mixed execution types",
		},
		{
			filename:        "valid_with_conditions.xml",
			expectedChanges: 3,
			expectedTable:   "gobase_dbchangelog",
			description:     "changelog with various preconditions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			filepath := filepath.Join("tests", tt.filename)
			f, err := os.Open(filepath)
			if err != nil {
				t.Fatalf("failed to open %s: %v", tt.filename, err)
			}
			defer f.Close()

			changelog, err := parseChangelog(f)
			if err != nil {
				t.Fatalf("%s - expected valid XML but got error: %v", tt.description, err)
			}

			if len(changelog.Changes) != tt.expectedChanges {
				t.Errorf("%s - expected %d changes, got %d", tt.description, tt.expectedChanges, len(changelog.Changes))
			}

			if changelog.ChangelogTable != tt.expectedTable {
				t.Errorf("%s - expected table '%s', got '%s'", tt.description, tt.expectedTable, changelog.ChangelogTable)
			}
		})
	}
}

// TestInvalidXMLFiles tests that all invalid XML files in tests/ directory fail validation with appropriate errors
func TestInvalidXMLFiles(t *testing.T) {
	tests := []struct {
		filename      string
		expectedError string
		description   string
	}{
		{
			filename:      "invalid_empty.xml",
			expectedError: "must contain at least one",
			description:   "changelog with no changesets",
		},
		{
			filename:      "invalid_missing_id.xml",
			expectedError: "'id' attribute is required",
			description:   "changeset missing id attribute",
		},
		{
			filename:      "invalid_missing_author.xml",
			expectedError: "'author' attribute is required",
			description:   "changeset missing author attribute",
		},
		{
			filename:      "invalid_duplicate.xml",
			expectedError: "duplicate changeset",
			description:   "duplicate id+author combination",
		},
		{
			filename:      "invalid_no_execution.xml",
			expectedError: "must have one of",
			description:   "changeset with no execution type",
		},
		{
			filename:      "invalid_multiple_execution.xml",
			expectedError: "can only have one of",
			description:   "changeset with multiple execution types",
		},
		{
			filename:      "invalid_sqlfile_no_path.xml",
			expectedError: "must have 'path' attribute",
			description:   "sqlFile without required path attribute",
		},
		{
			filename:      "invalid_runner_no_id.xml",
			expectedError: "must have 'runner' attribute",
			description:   "runMigration without required runner attribute",
		},
		{
			filename:      "invalid_empty_condition.xml",
			expectedError: "must contain <sql>",
			description:   "condition without sql content",
		},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			filepath := filepath.Join("tests", tt.filename)
			f, err := os.Open(filepath)
			if err != nil {
				t.Fatalf("failed to open %s: %v", tt.filename, err)
			}
			defer f.Close()

			_, err = parseChangelog(f)
			if err == nil {
				t.Fatalf("%s - expected validation error but got nil", tt.description)
			}

			if !strings.Contains(err.Error(), tt.expectedError) {
				t.Errorf("%s - expected error containing '%s', got: %v", tt.description, tt.expectedError, err)
			}
		})
	}
}

// TestValidXMLStructure verifies the detailed structure of parsed valid XML files
func TestValidXMLStructure(t *testing.T) {
	t.Run("valid_sqlfile.xml", func(t *testing.T) {
		f, err := os.Open(filepath.Join("tests", "valid_sqlfile.xml"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		changelog, err := parseChangelog(f)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify first change
		if changelog.Changes[0].ID != "001" {
			t.Errorf("expected id '001', got '%s'", changelog.Changes[0].ID)
		}
		if changelog.Changes[0].SqlFile == nil {
			t.Fatal("expected SqlFile to be set")
		}
		if changelog.Changes[0].SqlFile.Path != "migrations/001_schema.sql" {
			t.Errorf("expected path 'migrations/001_schema.sql', got '%s'", changelog.Changes[0].SqlFile.Path)
		}
		if changelog.Changes[0].SqlFile.Rollback != "migrations/001_rollback.sql" {
			t.Errorf("expected rollback 'migrations/001_rollback.sql', got '%s'", changelog.Changes[0].SqlFile.Rollback)
		}
	})

	t.Run("valid_runner.xml", func(t *testing.T) {
		f, err := os.Open(filepath.Join("tests", "valid_runner.xml"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		changelog, err := parseChangelog(f)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify first change
		if changelog.Changes[0].RunnerRef == nil {
			t.Fatal("expected RunnerRef to be set")
		}
		if changelog.Changes[0].RunnerRef.Runner != "transform-user-data" {
			t.Errorf("expected runner 'transform-user-data', got '%s'", changelog.Changes[0].RunnerRef.Runner)
		}
	})

	t.Run("valid_mixed.xml", func(t *testing.T) {
		f, err := os.Open(filepath.Join("tests", "valid_mixed.xml"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		changelog, err := parseChangelog(f)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify each change has correct execution type
		if strings.TrimSpace(changelog.Changes[0].SQL) == "" {
			t.Error("expected first change to have SQL")
		}
		if changelog.Changes[1].SqlFile == nil {
			t.Error("expected second change to have SqlFile")
		}
		if changelog.Changes[2].RunnerRef == nil {
			t.Error("expected third change to have RunnerRef")
		}
		if changelog.Changes[3].FailOnError == nil || *changelog.Changes[3].FailOnError {
			t.Error("expected fourth change to have failOnError=false")
		}

		// Verify different authors
		if changelog.Changes[0].Author != "alice" {
			t.Errorf("expected author 'alice', got '%s'", changelog.Changes[0].Author)
		}
		if changelog.Changes[1].Author != "bob" {
			t.Errorf("expected author 'bob', got '%s'", changelog.Changes[1].Author)
		}
		if changelog.Changes[2].Author != "charlie" {
			t.Errorf("expected author 'charlie', got '%s'", changelog.Changes[2].Author)
		}
	})

	t.Run("valid_with_conditions.xml", func(t *testing.T) {
		f, err := os.Open(filepath.Join("tests", "valid_with_conditions.xml"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		changelog, err := parseChangelog(f)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify first change has no condition
		if changelog.Changes[0].Condition != nil {
			t.Error("expected first change to have no condition")
		}

		// Verify second change has condition
		if changelog.Changes[1].Condition == nil {
			t.Fatal("expected second change to have condition")
		}
		if !strings.Contains(changelog.Changes[1].Condition.SQL, "SELECT 1 FROM products") {
			t.Errorf("unexpected condition SQL: %s", changelog.Changes[1].Condition.SQL)
		}

		// Verify third change has condition with runMigration
		if changelog.Changes[2].Condition == nil {
			t.Fatal("expected third change to have condition")
		}
		if changelog.Changes[2].RunnerRef == nil {
			t.Fatal("expected third change to have RunnerRef")
		}
		if changelog.Changes[2].RunnerRef.Runner != "archive-old-reviews" {
			t.Errorf("expected runner 'archive-old-reviews', got '%s'", changelog.Changes[2].RunnerRef.Runner)
		}
	})
}

// TestChecksumConsistency verifies that checksums are calculated consistently for different execution types
func TestChecksumConsistency(t *testing.T) {
	t.Run("checksums_differ_by_execution_type", func(t *testing.T) {
		sqlChange := Change{
			ID:     "001",
			Author: "dev",
			SQL:    "CREATE TABLE test (id INT)",
		}

		sqlFileChange := Change{
			ID:     "001",
			Author: "dev",
			SqlFile: &SqlFile{
				Path: "migrations/001.sql",
			},
		}

		runnerChange := Change{
			ID:     "001",
			Author: "dev",
			RunnerRef: &RunnerRef{
				Runner: "test-runner",
			},
		}

		checksumSQL := calculateChecksum(sqlChange)
		checksumSqlFile := calculateChecksum(sqlFileChange)
		checksumRunner := calculateChecksum(runnerChange)

		// All should be different
		if checksumSQL == checksumSqlFile {
			t.Error("SQL and SqlFile checksums should differ")
		}
		if checksumSQL == checksumRunner {
			t.Error("SQL and Runner checksums should differ")
		}
		if checksumSqlFile == checksumRunner {
			t.Error("SqlFile and Runner checksums should differ")
		}
	})
}

// TestChangelogTableNames verifies default and custom changelog table names
func TestChangelogTableNames(t *testing.T) {
	tests := []struct {
		filename      string
		expectedTable string
	}{
		{"gobase_changelog1.xml", "gobase_dbchangelog"},
		{"valid_sqlfile.xml", "test_migrations"},
		{"valid_runner.xml", "test_migrations"},
		{"valid_mixed.xml", "mixed_migrations"},
		{"valid_with_conditions.xml", "gobase_dbchangelog"}, // no changelogtable attribute
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			f, err := os.Open(filepath.Join("tests", tt.filename))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			changelog, err := parseChangelog(f)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if changelog.ChangelogTable != tt.expectedTable {
				t.Errorf("expected table '%s', got '%s'", tt.expectedTable, changelog.ChangelogTable)
			}
		})
	}
}
