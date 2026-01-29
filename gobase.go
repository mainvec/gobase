package gobase

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"
)

// XML structure definitions

// Gobase represents the root element of a changelog file
type Gobase struct {
	XMLName        xml.Name `xml:"gobase"`
	ChangelogTable string   `xml:"changelogtable,attr"`
	Changes        []Change `xml:"change"`
}

// Change represents a single changeset
type Change struct {
	ID          string       `xml:"id,attr"`
	Author      string       `xml:"author,attr"`
	FailOnError *bool        `xml:"failOnError,attr"`
	Condition   *Cond        `xml:"cond"`
	SQL         string       `xml:"sql"`
	SqlFile     *SqlFile     `xml:"sqlFile"`
	RunnerRef   *RunnerRef   `xml:"runMigration"`
	Rollback    *RollbackSQL `xml:"rollback"`
	Comment     string       `xml:"comment"`
}

// SqlFile represents a reference to an external SQL file
type SqlFile struct {
	Path     string `xml:"path,attr"`
	Rollback string `xml:"rollback,attr"`
}

// RunnerRef represents a reference to a programmatic migration runner
type RunnerRef struct {
	Runner string `xml:"runner,attr"`
}

// Cond represents a precondition for a changeset
type Cond struct {
	SQL string `xml:"sql"`
}

// RollbackSQL represents rollback SQL for a changeset
type RollbackSQL struct {
	SQL string `xml:",chardata"`
}

// AppliedChange represents a record in the changelog tracking table
type AppliedChange struct {
	ID            string
	Author        string
	Checksum      string
	DateExecuted  time.Time
	OrderExecuted int
	Description   string
}

// MigrationError represents an error during migration with changeset context
type MigrationError struct {
	ChangeID string
	Author   string
	Err      error
}

func (e *MigrationError) Error() string {
	return fmt.Sprintf("changeset %s (author: %s): %v", e.ChangeID, e.Author, e.Err)
}

func (e *MigrationError) Unwrap() error {
	return e.Err
}

// calculateChecksum computes MD5 hash of changeset content
func calculateChecksum(c Change) string {
	var content string
	if c.RunnerRef != nil {
		content = fmt.Sprintf("%s:%s:runner:%s", c.ID, c.Author, c.RunnerRef.Runner)
	} else if c.SqlFile != nil {
		content = fmt.Sprintf("%s:%s:sqlfile:%s", c.ID, c.Author, c.SqlFile.Path)
	} else {
		content = fmt.Sprintf("%s:%s:%s", c.ID, c.Author, strings.TrimSpace(c.SQL))
	}
	hash := md5.Sum([]byte(content))
	return hex.EncodeToString(hash[:])
}

// ensureChangelogTable creates the changelog tracking table if it doesn't exist
func ensureChangelogTable(ctx context.Context, db *sql.DB, tableName string) error {
	query := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			id VARCHAR(255) NOT NULL,
			author VARCHAR(255) NOT NULL,
			checksum VARCHAR(64) NOT NULL,
			dateexecuted TIMESTAMP NOT NULL,
			orderexecuted INTEGER NOT NULL,
			description TEXT,
			PRIMARY KEY (id, author)
		)
	`, tableName)
	_, err := db.ExecContext(ctx, query)
	return err
}

// getAppliedChanges retrieves all applied changesets from the tracking table
func getAppliedChanges(ctx context.Context, db *sql.DB, tableName string) (map[string]AppliedChange, error) {
	query := fmt.Sprintf(`
		SELECT id, author, checksum, dateexecuted, orderexecuted, COALESCE(description, '')
		FROM %s
		ORDER BY orderexecuted
	`, tableName)

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[string]AppliedChange)
	for rows.Next() {
		var ac AppliedChange
		if err := rows.Scan(&ac.ID, &ac.Author, &ac.Checksum, &ac.DateExecuted, &ac.OrderExecuted, &ac.Description); err != nil {
			return nil, err
		}
		key := ac.ID + ":" + ac.Author
		applied[key] = ac
	}
	return applied, rows.Err()
}

// getMaxOrder returns the highest orderexecuted value in the tracking table
func getMaxOrder(ctx context.Context, db *sql.DB, tableName string) (int, error) {
	query := fmt.Sprintf(`SELECT COALESCE(MAX(orderexecuted), 0) FROM %s`, tableName)
	var maxOrder int
	err := db.QueryRowContext(ctx, query).Scan(&maxOrder)
	return maxOrder, err
}

// checkCondition evaluates a precondition; returns true if condition is met (rows returned)
func checkCondition(ctx context.Context, db *sql.DB, condSQL string) (bool, error) {
	condSQL = strings.TrimSpace(condSQL)
	if condSQL == "" {
		return true, nil
	}

	rows, err := db.QueryContext(ctx, condSQL)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	// Condition met if at least one row is returned
	return rows.Next(), rows.Err()
}

// recordAppliedChange inserts a record into the changelog tracking table
func recordAppliedChange(ctx context.Context, tx *sql.Tx, tableName string, c Change, checksum string, order int) error {
	query := fmt.Sprintf(`
		INSERT INTO %s (id, author, checksum, dateexecuted, orderexecuted, description)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, tableName)
	_, err := tx.ExecContext(ctx, query, c.ID, c.Author, checksum, time.Now(), order, c.Comment)
	return err
}

// removeAppliedChange deletes a record from the changelog tracking table
func removeAppliedChange(ctx context.Context, tx *sql.Tx, tableName string, id, author string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND author = $2`, tableName)
	_, err := tx.ExecContext(ctx, query, id, author)
	return err
}

// parseChangelog parses the XML changelog from a reader
func parseChangelog(r io.Reader) (*Gobase, error) {
	var changelog Gobase
	decoder := xml.NewDecoder(r)
	if err := decoder.Decode(&changelog); err != nil {
		return nil, fmt.Errorf("failed to parse changelog XML: %w", err)
	}
	if changelog.ChangelogTable == "" {
		changelog.ChangelogTable = "gobase_dbchangelog"
	}

	// Validate changelog structure
	if err := validateChangelog(&changelog); err != nil {
		return nil, err
	}

	return &changelog, nil
}

// validateChangelog performs comprehensive validation of changelog structure
// This provides XSD-like validation using only the standard library
func validateChangelog(changelog *Gobase) error {
	if len(changelog.Changes) == 0 {
		return errors.New("changelog must contain at least one <change> element")
	}

	// Track unique change IDs to detect duplicates
	seen := make(map[string]bool)

	for i, c := range changelog.Changes {
		// Validate required attributes
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("change #%d: 'id' attribute is required", i+1)
		}
		if strings.TrimSpace(c.Author) == "" {
			return fmt.Errorf("changeset %s: 'author' attribute is required", c.ID)
		}

		// Check for duplicate ID+Author combination
		key := c.ID + ":" + c.Author
		if seen[key] {
			return fmt.Errorf("duplicate changeset: id=%s, author=%s", c.ID, c.Author)
		}
		seen[key] = true

		// Validate SqlFile has required path attribute (before counting)
		if c.SqlFile != nil && strings.TrimSpace(c.SqlFile.Path) == "" {
			return fmt.Errorf("changeset %s (author: %s): <sqlFile> must have 'path' attribute", c.ID, c.Author)
		}

		// Validate RunMigration has required runner attribute (before counting)
		if c.RunnerRef != nil && strings.TrimSpace(c.RunnerRef.Runner) == "" {
			return fmt.Errorf("changeset %s (author: %s): <runMigration> must have 'runner' attribute", c.ID, c.Author)
		}

		// Validate exactly one of: SQL, SqlFile, or RunMigration
		hasSQL := strings.TrimSpace(c.SQL) != ""
		hasSqlFile := c.SqlFile != nil && strings.TrimSpace(c.SqlFile.Path) != ""
		hasRunner := c.RunnerRef != nil && strings.TrimSpace(c.RunnerRef.Runner) != ""

		count := 0
		if hasSQL {
			count++
		}
		if hasSqlFile {
			count++
		}
		if hasRunner {
			count++
		}

		if count > 1 {
			return fmt.Errorf("changeset %s (author: %s) can only have one of <sql>, <sqlFile>, or <runMigration>", c.ID, c.Author)
		}
		if count == 0 {
			return fmt.Errorf("changeset %s (author: %s) must have one of <sql>, <sqlFile>, or <runMigration>", c.ID, c.Author)
		}

		// Validate condition structure if present
		if c.Condition != nil && strings.TrimSpace(c.Condition.SQL) == "" {
			return fmt.Errorf("changeset %s (author: %s): <cond> element must contain <sql> with content", c.ID, c.Author)
		}
	}

	return nil
}

// RunMigration executes pending database migrations from the changelog
// Use RunMigrationWithFS if your changelog contains <sqlFile> elements
func RunMigration(ctx context.Context, db *sql.DB, gobaseChangelog io.Reader) error {
	return RunMigrationWithFS(ctx, db, gobaseChangelog, nil)
}

// RunMigrationWithFS executes pending database migrations from the changelog
// The fsys parameter provides access to SQL files referenced by <sqlFile> elements
// Pass an embed.FS or os.DirFS for the directory containing your SQL files
func RunMigrationWithFS(ctx context.Context, db *sql.DB, gobaseChangelog io.Reader, fsys fs.FS) error {
	changelog, err := parseChangelog(gobaseChangelog)
	if err != nil {
		return err
	}

	// Ensure tracking table exists
	if err := ensureChangelogTable(ctx, db, changelog.ChangelogTable); err != nil {
		return fmt.Errorf("failed to create changelog table: %w", err)
	}

	// Get already applied changes
	applied, err := getAppliedChanges(ctx, db, changelog.ChangelogTable)
	if err != nil {
		return fmt.Errorf("failed to get applied changes: %w", err)
	}

	// Get current max order
	currentOrder, err := getMaxOrder(ctx, db, changelog.ChangelogTable)
	if err != nil {
		return fmt.Errorf("failed to get max order: %w", err)
	}

	var migrationErrors []error

	for _, change := range changelog.Changes {
		key := change.ID + ":" + change.Author
		checksum := calculateChecksum(change)

		// Check if already applied
		if appliedChange, exists := applied[key]; exists {
			// Validate checksum hasn't changed
			if appliedChange.Checksum != checksum {
				err := &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      errors.New("checksum mismatch: changeset has been modified after being applied"),
				}
				return err // Always fatal - modified applied changeset
			}
			// Already applied with matching checksum, skip
			continue
		}

		// Check precondition
		if change.Condition != nil {
			condMet, err := checkCondition(ctx, db, change.Condition.SQL)
			if err != nil {
				migErr := &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("precondition check failed: %w", err),
				}
				if change.FailOnError == nil || *change.FailOnError {
					return migErr
				}
				migrationErrors = append(migrationErrors, migErr)
				continue
			}
			if !condMet {
				// Condition not met, skip this changeset
				continue
			}
		}

		// Execute changeset in a transaction
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}

		// Execute the SQL, SqlFile, or Runner
		if change.RunnerRef != nil && change.RunnerRef.Runner != "" {
			// Execute migration runner
			runner, err := GetMigrationRunner(change.RunnerRef.Runner)
			if err != nil {
				tx.Rollback()
				migErr := &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to get migration runner: %w", err),
				}
				if change.FailOnError == nil || *change.FailOnError {
					return migErr
				}
				migrationErrors = append(migrationErrors, migErr)
				continue
			}

			if err := runner.Run(ctx, tx); err != nil {
				tx.Rollback()
				migErr := &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to execute migration runner: %w", err),
				}
				if change.FailOnError == nil || *change.FailOnError {
					return migErr
				}
				migrationErrors = append(migrationErrors, migErr)
				continue
			}
		} else if change.SqlFile != nil && change.SqlFile.Path != "" {
			// Execute SQL from file
			if fsys == nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      errors.New("sqlFile requires a filesystem; use RunMigrationWithFS"),
				}
			}

			sqlContent, err := fs.ReadFile(fsys, change.SqlFile.Path)
			if err != nil {
				tx.Rollback()
				migErr := &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to read SQL file %s: %w", change.SqlFile.Path, err),
				}
				if change.FailOnError == nil || *change.FailOnError {
					return migErr
				}
				migrationErrors = append(migrationErrors, migErr)
				continue
			}

			sqlToExecute := strings.TrimSpace(string(sqlContent))
			if sqlToExecute != "" {
				if _, err := tx.ExecContext(ctx, sqlToExecute); err != nil {
					tx.Rollback()
					migErr := &MigrationError{
						ChangeID: change.ID,
						Author:   change.Author,
						Err:      fmt.Errorf("failed to execute SQL from file %s: %w", change.SqlFile.Path, err),
					}
					if change.FailOnError == nil || *change.FailOnError {
						return migErr
					}
					migrationErrors = append(migrationErrors, migErr)
					continue
				}
			}
		} else {
			// Execute inline SQL
			sqlToExecute := strings.TrimSpace(change.SQL)
			if sqlToExecute != "" {
				if _, err := tx.ExecContext(ctx, sqlToExecute); err != nil {
					tx.Rollback()
					migErr := &MigrationError{
						ChangeID: change.ID,
						Author:   change.Author,
						Err:      fmt.Errorf("failed to execute SQL: %w", err),
					}
					if change.FailOnError == nil || *change.FailOnError {
						return migErr
					}
					migrationErrors = append(migrationErrors, migErr)
					continue
				}
			}
		}

		// Record the applied change
		currentOrder++
		if err := recordAppliedChange(ctx, tx, changelog.ChangelogTable, change, checksum, currentOrder); err != nil {
			tx.Rollback()
			return &MigrationError{
				ChangeID: change.ID,
				Author:   change.Author,
				Err:      fmt.Errorf("failed to record applied change: %w", err),
			}
		}

		if err := tx.Commit(); err != nil {
			return &MigrationError{
				ChangeID: change.ID,
				Author:   change.Author,
				Err:      fmt.Errorf("failed to commit transaction: %w", err),
			}
		}
	}

	if len(migrationErrors) > 0 {
		return fmt.Errorf("migration completed with %d errors", len(migrationErrors))
	}

	return nil
}

// Rollback reverts applied changesets up to (but not including) the target changeset ID
// If targetID is empty, rolls back all changesets
// Use RollbackWithFS if your changelog contains <sqlFile> elements with rollback paths
func Rollback(ctx context.Context, db *sql.DB, gobaseChangelog io.Reader, targetID string) error {
	return RollbackWithFS(ctx, db, gobaseChangelog, targetID, nil)
}

// RollbackWithFS reverts applied changesets up to (but not including) the target changeset ID
// If targetID is empty, rolls back all changesets
// The fsys parameter provides access to SQL files referenced by <sqlFile rollback="..."> attributes
func RollbackWithFS(ctx context.Context, db *sql.DB, gobaseChangelog io.Reader, targetID string, fsys fs.FS) error {
	changelog, err := parseChangelog(gobaseChangelog)
	if err != nil {
		return err
	}

	// Get applied changes
	applied, err := getAppliedChanges(ctx, db, changelog.ChangelogTable)
	if err != nil {
		return fmt.Errorf("failed to get applied changes: %w", err)
	}

	// Build a map of changes by key for quick lookup
	changeMap := make(map[string]Change)
	for _, c := range changelog.Changes {
		key := c.ID + ":" + c.Author
		changeMap[key] = c
	}

	// Collect applied changes and sort by orderexecuted descending
	type appliedWithOrder struct {
		key   string
		order int
	}
	var appliedList []appliedWithOrder
	for key, ac := range applied {
		appliedList = append(appliedList, appliedWithOrder{key: key, order: ac.OrderExecuted})
	}

	// Sort by order descending (most recent first)
	for i := 0; i < len(appliedList)-1; i++ {
		for j := i + 1; j < len(appliedList); j++ {
			if appliedList[i].order < appliedList[j].order {
				appliedList[i], appliedList[j] = appliedList[j], appliedList[i]
			}
		}
	}

	// Find target order (the order we stop at, exclusive)
	targetOrder := 0
	if targetID != "" {
		for key, ac := range applied {
			if strings.HasPrefix(key, targetID+":") {
				targetOrder = ac.OrderExecuted
				break
			}
		}
		if targetOrder == 0 {
			return fmt.Errorf("target changeset %s not found in applied changes", targetID)
		}
	}

	// Rollback changes in reverse order
	for _, item := range appliedList {
		if item.order <= targetOrder {
			break // Stop before the target
		}

		change, exists := changeMap[item.key]
		if !exists {
			return fmt.Errorf("changeset %s not found in changelog", item.key)
		}

		// Execute rollback in a transaction
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}

		// Execute runner rollback, sqlFile rollback, or SQL rollback
		if change.RunnerRef != nil && change.RunnerRef.Runner != "" {
			// Execute migration runner rollback
			runner, err := GetMigrationRunner(change.RunnerRef.Runner)
			if err != nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to get migration runner: %w", err),
				}
			}

			if err := runner.Rollback(ctx, tx); err != nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to execute runner rollback: %w", err),
				}
			}
		} else if change.SqlFile != nil && change.SqlFile.Path != "" {
			// Execute rollback from file
			if change.SqlFile.Rollback == "" {
				tx.Rollback()
				return fmt.Errorf("changeset %s (author: %s) has no rollback path defined in sqlFile", change.ID, change.Author)
			}
			if fsys == nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      errors.New("sqlFile rollback requires a filesystem; use RollbackWithFS"),
				}
			}

			rollbackContent, err := fs.ReadFile(fsys, change.SqlFile.Rollback)
			if err != nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to read rollback SQL file %s: %w", change.SqlFile.Rollback, err),
				}
			}

			rollbackSQL := strings.TrimSpace(string(rollbackContent))
			if rollbackSQL != "" {
				if _, err := tx.ExecContext(ctx, rollbackSQL); err != nil {
					tx.Rollback()
					return &MigrationError{
						ChangeID: change.ID,
						Author:   change.Author,
						Err:      fmt.Errorf("failed to execute rollback SQL from file %s: %w", change.SqlFile.Rollback, err),
					}
				}
			}
		} else {
			// Execute inline SQL rollback
			if change.Rollback == nil || strings.TrimSpace(change.Rollback.SQL) == "" {
				tx.Rollback()
				return fmt.Errorf("changeset %s (author: %s) has no rollback SQL defined", change.ID, change.Author)
			}

			if _, err := tx.ExecContext(ctx, strings.TrimSpace(change.Rollback.SQL)); err != nil {
				tx.Rollback()
				return &MigrationError{
					ChangeID: change.ID,
					Author:   change.Author,
					Err:      fmt.Errorf("failed to execute rollback SQL: %w", err),
				}
			}
		}

		// Remove the record from tracking table
		if err := removeAppliedChange(ctx, tx, changelog.ChangelogTable, change.ID, change.Author); err != nil {
			tx.Rollback()
			return &MigrationError{
				ChangeID: change.ID,
				Author:   change.Author,
				Err:      fmt.Errorf("failed to remove applied change record: %w", err),
			}
		}

		if err := tx.Commit(); err != nil {
			return &MigrationError{
				ChangeID: change.ID,
				Author:   change.Author,
				Err:      fmt.Errorf("failed to commit rollback transaction: %w", err),
			}
		}
	}

	return nil
}
