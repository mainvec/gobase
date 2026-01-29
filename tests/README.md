# Test XML Files Reference

This directory contains XML changelog files used for testing gobase functionality.

## Valid XML Files

### gobase_changelog1.xml
Original test changelog with inline SQL and preconditions.
- 2 changesets
- Uses `<sql>` elements
- Demonstrates `<cond>` preconditions
- Includes `<rollback>` elements

### valid_sqlfile.xml
Tests `<sqlFile>` element functionality.
- 2 changesets using `<sqlFile>` elements
- Each has `path` and `rollback` attributes
- Custom changelog table: `test_migrations`

### valid_runner.xml
Tests `<runMigration>` element functionality.
- 2 changesets using `<runMigration>` elements
- References migration runners by ID
- Custom changelog table: `test_migrations`

### valid_mixed.xml
Tests mixed execution types and multiple authors.
- 4 changesets with different execution types:
  - Inline SQL
  - SqlFile reference
  - Migration runner
  - SQL with `failOnError="false"`
- Different authors: alice, bob, charlie
- Custom changelog table: `mixed_migrations`

### valid_with_conditions.xml
Tests various precondition scenarios.
- 3 changesets
- Mix of SQL and runMigration
- Demonstrates preconditions on both types
- Uses default changelog table

## Invalid XML Files

### invalid_empty.xml
Empty changelog with no changesets.
**Expected Error:** "must contain at least one"

### invalid_missing_id.xml
Changeset without `id` attribute.
**Expected Error:** "'id' attribute is required"

### invalid_missing_author.xml
Changeset without `author` attribute.
**Expected Error:** "'author' attribute is required"

### invalid_duplicate.xml
Duplicate `id` + `author` combination.
**Expected Error:** "duplicate changeset"

### invalid_no_execution.xml
Changeset with no execution type (no SQL, sqlFile, or runMigration).
**Expected Error:** "must have one of"

### invalid_multiple_execution.xml
Changeset with multiple execution types.
**Expected Error:** "can only have one of"

### invalid_sqlfile_no_path.xml
SqlFile element without required `path` attribute.
**Expected Error:** "must have 'path' attribute"

### invalid_runner_no_id.xml
RunMigration element without required `runner` attribute.
**Expected Error:** "must have 'runner' attribute"

### invalid_empty_condition.xml
Condition element without SQL content.
**Expected Error:** "must contain <sql>"

## Usage in Tests

These XML files are used by:
- `xml_files_test.go` - Comprehensive file-based tests
- Tests validate both parsing and validation logic
- Coverage includes structure verification and error messages
