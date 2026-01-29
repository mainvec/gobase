package gobase

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestParseChangelog(t *testing.T) {
	tests := []struct {
		name            string
		xml             string
		wantTable       string
		wantChanges     int
		wantFirstID     string
		wantFirstAuthor string
		wantErr         bool
	}{
		{
			name: "basic changelog with explicit table name",
			xml: `<gobase changelogtable="custom_table">
				<change author="test" id="001">
					<sql>CREATE TABLE foo (id INT)</sql>
				</change>
			</gobase>`,
			wantTable:       "custom_table",
			wantChanges:     1,
			wantFirstID:     "001",
			wantFirstAuthor: "test",
			wantErr:         false,
		},
		{
			name: "default table name when not specified",
			xml: `<gobase>
				<change author="dev" id="002">
					<sql>CREATE TABLE bar (id INT)</sql>
				</change>
			</gobase>`,
			wantTable:       "gobase_dbchangelog",
			wantChanges:     1,
			wantFirstID:     "002",
			wantFirstAuthor: "dev",
			wantErr:         false,
		},
		{
			name: "multiple changes",
			xml: `<gobase changelogtable="migrations">
				<change author="alice" id="001">
					<sql>CREATE TABLE users (id INT)</sql>
				</change>
				<change author="bob" id="002">
					<sql>CREATE TABLE posts (id INT)</sql>
				</change>
				<change author="alice" id="003">
					<sql>ALTER TABLE users ADD name VARCHAR(255)</sql>
				</change>
			</gobase>`,
			wantTable:       "migrations",
			wantChanges:     3,
			wantFirstID:     "001",
			wantFirstAuthor: "alice",
			wantErr:         false,
		},
		{
			name: "change with condition",
			xml: `<gobase changelogtable="test">
				<change author="dev" id="001">
					<cond>
						<sql>SELECT 1 FROM information_schema.tables WHERE table_name = 'users'</sql>
					</cond>
					<sql>ALTER TABLE users ADD column email VARCHAR(255)</sql>
				</change>
			</gobase>`,
			wantTable:       "test",
			wantChanges:     1,
			wantFirstID:     "001",
			wantFirstAuthor: "dev",
			wantErr:         false,
		},
		{
			name: "change with rollback",
			xml: `<gobase changelogtable="test">
				<change author="dev" id="001">
					<sql>CREATE TABLE users (id INT)</sql>
					<rollback>DROP TABLE users</rollback>
				</change>
			</gobase>`,
			wantTable:       "test",
			wantChanges:     1,
			wantFirstID:     "001",
			wantFirstAuthor: "dev",
			wantErr:         false,
		},
		{
			name: "change with comment",
			xml: `<gobase changelogtable="test">
				<change author="dev" id="001">
					<comment>This creates the users table</comment>
					<sql>CREATE TABLE users (id INT)</sql>
				</change>
			</gobase>`,
			wantTable:       "test",
			wantChanges:     1,
			wantFirstID:     "001",
			wantFirstAuthor: "dev",
			wantErr:         false,
		},
		{
			name:    "invalid xml",
			xml:     `<gobase><invalid`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changelog, err := parseChangelog(strings.NewReader(tt.xml))
			if tt.wantErr {
				if err == nil {
					t.Error("expected error but got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if changelog.ChangelogTable != tt.wantTable {
				t.Errorf("ChangelogTable = %q, want %q", changelog.ChangelogTable, tt.wantTable)
			}
			if len(changelog.Changes) != tt.wantChanges {
				t.Errorf("len(Changes) = %d, want %d", len(changelog.Changes), tt.wantChanges)
			}
			if tt.wantChanges > 0 {
				if changelog.Changes[0].ID != tt.wantFirstID {
					t.Errorf("first change ID = %q, want %q", changelog.Changes[0].ID, tt.wantFirstID)
				}
				if changelog.Changes[0].Author != tt.wantFirstAuthor {
					t.Errorf("first change Author = %q, want %q", changelog.Changes[0].Author, tt.wantFirstAuthor)
				}
			}
		})
	}
}

func TestParseChangelogWithCondition(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<cond>
				<sql>SELECT 1 FROM users LIMIT 1</sql>
			</cond>
			<sql>CREATE TABLE posts (id INT)</sql>
		</change>
	</gobase>`

	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if changelog.Changes[0].Condition == nil {
		t.Fatal("expected condition to be set")
	}
	if !strings.Contains(changelog.Changes[0].Condition.SQL, "SELECT 1 FROM users") {
		t.Errorf("condition SQL = %q, want to contain 'SELECT 1 FROM users'", changelog.Changes[0].Condition.SQL)
	}
}

func TestParseChangelogWithRollback(t *testing.T) {
	xml := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<sql>CREATE TABLE users (id INT)</sql>
			<rollback>DROP TABLE users</rollback>
		</change>
	</gobase>`

	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if changelog.Changes[0].Rollback == nil {
		t.Fatal("expected rollback to be set")
	}
	if !strings.Contains(changelog.Changes[0].Rollback.SQL, "DROP TABLE users") {
		t.Errorf("rollback SQL = %q, want to contain 'DROP TABLE users'", changelog.Changes[0].Rollback.SQL)
	}
}

func TestParseChangelogWithFailOnError(t *testing.T) {
	xmlTrue := `<gobase changelogtable="test">
		<change author="dev" id="001" failOnError="true">
			<sql>CREATE TABLE users (id INT)</sql>
		</change>
	</gobase>`

	xmlFalse := `<gobase changelogtable="test">
		<change author="dev" id="001" failOnError="false">
			<sql>CREATE TABLE users (id INT)</sql>
		</change>
	</gobase>`

	xmlDefault := `<gobase changelogtable="test">
		<change author="dev" id="001">
			<sql>CREATE TABLE users (id INT)</sql>
		</change>
	</gobase>`

	// Test failOnError="true"
	changelog, err := parseChangelog(strings.NewReader(xmlTrue))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changelog.Changes[0].FailOnError == nil || *changelog.Changes[0].FailOnError != true {
		t.Error("expected failOnError to be true")
	}

	// Test failOnError="false"
	changelog, err = parseChangelog(strings.NewReader(xmlFalse))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changelog.Changes[0].FailOnError == nil || *changelog.Changes[0].FailOnError != false {
		t.Error("expected failOnError to be false")
	}

	// Test default (nil)
	changelog, err = parseChangelog(strings.NewReader(xmlDefault))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changelog.Changes[0].FailOnError != nil {
		t.Error("expected failOnError to be nil by default")
	}
}

func TestCalculateChecksum(t *testing.T) {
	tests := []struct {
		name    string
		change1 Change
		change2 Change
		wantEq  bool
	}{
		{
			name: "identical changes have same checksum",
			change1: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			change2: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			wantEq: true,
		},
		{
			name: "different SQL produces different checksum",
			change1: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			change2: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE posts (id INT)",
			},
			wantEq: false,
		},
		{
			name: "different ID produces different checksum",
			change1: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			change2: Change{
				ID:     "002",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			wantEq: false,
		},
		{
			name: "different author produces different checksum",
			change1: Change{
				ID:     "001",
				Author: "alice",
				SQL:    "CREATE TABLE users (id INT)",
			},
			change2: Change{
				ID:     "001",
				Author: "bob",
				SQL:    "CREATE TABLE users (id INT)",
			},
			wantEq: false,
		},
		{
			name: "whitespace trimmed from SQL",
			change1: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "  CREATE TABLE users (id INT)  ",
			},
			change2: Change{
				ID:     "001",
				Author: "dev",
				SQL:    "CREATE TABLE users (id INT)",
			},
			wantEq: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checksum1 := calculateChecksum(tt.change1)
			checksum2 := calculateChecksum(tt.change2)

			if tt.wantEq && checksum1 != checksum2 {
				t.Errorf("expected equal checksums but got %q and %q", checksum1, checksum2)
			}
			if !tt.wantEq && checksum1 == checksum2 {
				t.Errorf("expected different checksums but both are %q", checksum1)
			}
		})
	}
}

func TestCalculateChecksumDeterministic(t *testing.T) {
	change := Change{
		ID:     "001",
		Author: "dev",
		SQL:    "CREATE TABLE users (id INT PRIMARY KEY, email VARCHAR(255))",
	}

	checksum1 := calculateChecksum(change)
	checksum2 := calculateChecksum(change)
	checksum3 := calculateChecksum(change)

	if checksum1 != checksum2 || checksum2 != checksum3 {
		t.Errorf("checksum not deterministic: %q, %q, %q", checksum1, checksum2, checksum3)
	}

	// Checksum should be a valid MD5 hex string (32 chars)
	if len(checksum1) != 32 {
		t.Errorf("checksum length = %d, want 32", len(checksum1))
	}
}

func TestMigrationError(t *testing.T) {
	err := &MigrationError{
		ChangeID: "001",
		Author:   "dev",
		Err:      sql.ErrNoRows,
	}

	errStr := err.Error()
	if !strings.Contains(errStr, "001") {
		t.Errorf("error string should contain change ID: %s", errStr)
	}
	if !strings.Contains(errStr, "dev") {
		t.Errorf("error string should contain author: %s", errStr)
	}

	// Test Unwrap
	if err.Unwrap() != sql.ErrNoRows {
		t.Error("Unwrap should return the underlying error")
	}
}

// Benchmark tests
func BenchmarkCalculateChecksum(b *testing.B) {
	change := Change{
		ID:     "001",
		Author: "dev",
		SQL:    "CREATE TABLE users (id INTEGER PRIMARY KEY, email VARCHAR(255) NOT NULL, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		calculateChecksum(change)
	}
}

func BenchmarkParseChangelog(b *testing.B) {
	xml := `<gobase changelogtable="gobase_dbchangelog">
		<change author="dev" id="001">
			<comment>Create users table</comment>
			<sql>CREATE TABLE users (id INTEGER PRIMARY KEY, email VARCHAR(255))</sql>
			<rollback>DROP TABLE users</rollback>
		</change>
		<change author="dev" id="002">
			<comment>Create posts table</comment>
			<cond><sql>SELECT 1 FROM users LIMIT 1</sql></cond>
			<sql>CREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INTEGER, title VARCHAR(255))</sql>
			<rollback>DROP TABLE posts</rollback>
		</change>
	</gobase>`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parseChangelog(strings.NewReader(xml))
	}
}

// Helper to suppress unused import warnings
var (
	_ = context.Background
	_ = time.Now
)
