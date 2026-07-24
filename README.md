# gobase

[![CI](https://github.com/mainvec/gobase/actions/workflows/ci.yml/badge.svg)](https://github.com/mainvec/gobase/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mainvec/gobase.svg)](https://pkg.go.dev/github.com/mainvec/gobase)

A lightweight database migration library for Go, inspired by [Liquibase](https://www.liquibase.org/). Uses only the Go standard library.

## Features

- **XML Changelog Format** — Define migrations in a simple XML structure
- **Checksum Validation** — Detects if applied changesets were modified (prevents silent schema drift)
- **Preconditions** — Conditionally execute changesets based on SQL queries
- **Rollback Support** — Revert migrations to a specific changeset
- **Transaction Safety** — Each changeset executes within a transaction
- **Idempotent** — Safe to run multiple times; already-applied changes are skipped
- **Migration Runners** — Write complex migrations in Go when SQL isn't enough

## Philosophy

gobase is designed with simplicity and zero dependencies in mind:

- **Standard Library Only** — No external dependencies beyond Go's standard library
- **Basic Functionality** — Features are added only as needed, keeping the codebase minimal and maintainable
- **Database Agnostic** — Works with any database that supports Go's `database/sql` interface
- **Progressive Enhancement** — Start simple with SQL migrations, add Go runners when needed

This project is open source and welcomes contributions that align with these principles.

## Installation

```bash
go get github.com/mainvec/gobase
```

## Usage

### Changelog XML Format

Create a changelog file (e.g., `changelog.xml`):

```xml
<gobase changelogtable="gobase_dbchangelog">
    <change author="dev" id="001">
        <comment>Create users table</comment>
        <sql>
            CREATE TABLE users (
                id INTEGER PRIMARY KEY,
                email VARCHAR(255) NOT NULL,
                created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
            )
        </sql>
        <rollback>DROP TABLE users</rollback>
    </change>
    
    <change author="dev" id="002">
        <comment>Create posts table (only if users table has data)</comment>
        <cond>
            <sql>SELECT 1 FROM users LIMIT 1</sql>
        </cond>
        <sql>
            CREATE TABLE posts (
                id INTEGER PRIMARY KEY,
                user_id INTEGER NOT NULL,
                title VARCHAR(255),
                FOREIGN KEY (user_id) REFERENCES users(id)
            )
        </sql>
        <rollback>DROP TABLE posts</rollback>
    </change>
</gobase>
```

### Running Migrations

```go
package main

import (
    "context"
    "database/sql"
    "log"
    "os"

    "github.com/mainvec/gobase"
    _ "your/database/driver" // e.g., github.com/mattn/go-sqlite3
)

func main() {
    db, err := sql.Open("sqlite3", "app.db")
    if err != nil {
        log.Fatal(err)
    }
    defer db.Close()

    // Open changelog file
    changelog, err := os.Open("changelog.xml")
    if err != nil {
        log.Fatal(err)
    }
    defer changelog.Close()

    // Run migrations
    ctx := context.Background()
    if err := gobase.RunMigration(ctx, db, changelog); err != nil {
        log.Fatal(err)
    }

    log.Println("Migrations completed successfully")
}
```

### Rolling Back Migrations

```go
// Rollback to a specific changeset (exclusive — keeps that changeset, removes later ones)
changelog, _ := os.Open("changelog.xml")
err := gobase.Rollback(ctx, db, changelog, "001")

// Rollback all changesets
changelog, _ := os.Open("changelog.xml")
err := gobase.Rollback(ctx, db, changelog, "")
```

## Changelog Elements

| Element | Description |
|---------|-------------|
| `<gobase changelogtable="...">` | Root element. `changelogtable` specifies the tracking table name (default: `gobase_dbchangelog`) |
| `<change id="..." author="...">` | A single migration. `id` + `author` must be unique |
| `<sql>` | Inline SQL to execute |
| `<sqlFile path="..." rollback="...">` | Execute SQL from an embedded file (requires `RunMigrationWithFS`) |
| `<runMigration runner="...">` | Execute a registered Go migration runner |
| `<rollback>` | Inline SQL to undo the change (for `<sql>` changesets) |
| `<cond><sql>...</sql></cond>` | Precondition — changeset runs only if query returns rows |
| `<comment>` | Human-readable description (stored in tracking table) |
| `failOnError="false"` | Attribute on `<change>` to continue on error (default: halt on error) |

> **Note:** Each `<change>` must have exactly one of: `<sql>`, `<sqlFile>`, or `<runMigration>`.

### XML Schema (XSD)

An XSD schema file ([changelog.xsd](changelog.xsd)) is provided for IDE autocomplete and validation support. The library performs comprehensive runtime validation without external dependencies:

- ✓ Required attributes (`id`, `author`)
- ✓ Unique changeset combinations (no duplicate `id`+`author`)
- ✓ Exactly one execution type per changeset
- ✓ Required attributes for `<sqlFile>` and `<runMigration>`
- ✓ Valid precondition structure
- ✓ At least one changeset in changelog

Validation errors are reported with clear messages indicating the problematic changeset.

## SQL Files (go:embed)

For larger or reusable SQL scripts, use `<sqlFile>` to reference external files via Go's `embed` package.

### Directory Structure

```
myapp/
├── main.go
├── migrations/
│   ├── changelog.xml
│   ├── 001_create_users.sql
│   ├── 001_rollback.sql
│   ├── 002_create_posts.sql
│   └── 002_rollback.sql
```

### Changelog with sqlFile

```xml
<gobase changelogtable="gobase_dbchangelog">
    <change author="dev" id="001">
        <comment>Create users table</comment>
        <sqlFile path="001_create_users.sql" rollback="001_rollback.sql"/>
    </change>
    
    <change author="dev" id="002">
        <comment>Create posts table</comment>
        <sqlFile path="002_create_posts.sql" rollback="002_rollback.sql"/>
    </change>
</gobase>
```

### Using embed.FS

```go
package main

import (
    "context"
    "database/sql"
    "embed"
    "log"

    "github.com/mainvec/gobase"
    _ "your/database/driver"
)

//go:embed migrations/*.sql migrations/*.xml
var migrationsFS embed.FS

func main() {
    db, _ := sql.Open("sqlite3", "app.db")
    defer db.Close()

    // Open changelog from embedded filesystem
    changelog, err := migrationsFS.Open("migrations/changelog.xml")
    if err != nil {
        log.Fatal(err)
    }
    defer changelog.Close()

    ctx := context.Background()

    // Run migrations with filesystem for sqlFile support
    if err := gobase.RunMigrationWithFS(ctx, db, changelog, migrationsFS); err != nil {
        log.Fatal(err)
    }

    log.Println("Migrations completed")
}
```

### Rollback with sqlFile

```go
// Rollback also needs filesystem access for sqlFile rollback paths
changelog, _ := migrationsFS.Open("migrations/changelog.xml")
err := gobase.RollbackWithFS(ctx, db, changelog, "001", migrationsFS)
```

## Migration Runners

When SQL alone isn't sufficient (data transformations, external API calls, complex business logic), you can write migrations in Go.

### Defining a Migration Runner

Implement the `MigrationRunner` interface:

```go
package migrations

import (
    "context"
    "database/sql"

    "github.com/mainvec/gobase"
)

// MigrateUserData transforms user data during migration
type MigrateUserData struct{}

func (m *MigrateUserData) Run(ctx context.Context, tx *sql.Tx) error {
    // Complex data transformation logic
    rows, err := tx.QueryContext(ctx, "SELECT id, legacy_name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()

    for rows.Next() {
        var id int
        var legacyName string
        if err := rows.Scan(&id, &legacyName); err != nil {
            return err
        }

        // Split legacy_name into first_name and last_name
        firstName, lastName := splitName(legacyName)
        _, err = tx.ExecContext(ctx,
            "UPDATE users SET first_name = ?, last_name = ? WHERE id = ?",
            firstName, lastName, id)
        if err != nil {
            return err
        }
    }
    return rows.Err()
}

func (m *MigrateUserData) Rollback(ctx context.Context, tx *sql.Tx) error {
    // Reverse the transformation
    _, err := tx.ExecContext(ctx,
        "UPDATE users SET legacy_name = first_name || ' ' || last_name")
    return err
}

// Register the runner during package initialization
func init() {
    gobase.RegisterMigrationRunner("migrate-user-data", &MigrateUserData{})
}
```

### Using Runners in Changelog

Reference the runner in your XML changelog:

```xml
<gobase changelogtable="gobase_dbchangelog">
    <!-- First, add the new columns with SQL -->
    <change author="dev" id="001">
        <sql>
            ALTER TABLE users ADD COLUMN first_name VARCHAR(100);
            ALTER TABLE users ADD COLUMN last_name VARCHAR(100);
        </sql>
        <rollback>
            ALTER TABLE users DROP COLUMN first_name;
            ALTER TABLE users DROP COLUMN last_name;
        </rollback>
    </change>

    <!-- Then, run the Go migration to transform data -->
    <change author="dev" id="002">
        <comment>Split legacy_name into first_name and last_name</comment>
        <runMigration runner="migrate-user-data"/>
    </change>

    <!-- Finally, drop the legacy column -->
    <change author="dev" id="003">
        <sql>ALTER TABLE users DROP COLUMN legacy_name</sql>
        <rollback>ALTER TABLE users ADD COLUMN legacy_name VARCHAR(200)</rollback>
    </change>
</gobase>
```

### Running Migrations with Runners

Import the package containing your runners to ensure they're registered:

```go
package main

import (
    "context"
    "database/sql"
    "log"
    "os"

    "github.com/mainvec/gobase"
    _ "your/database/driver"
    _ "yourapp/migrations" // Import to trigger init() and register runners
)

func main() {
    db, _ := sql.Open("sqlite3", "app.db")
    defer db.Close()

    changelog, _ := os.Open("changelog.xml")
    defer changelog.Close()

    ctx := context.Background()
    if err := gobase.RunMigration(ctx, db, changelog); err != nil {
        log.Fatal(err)
    }
}
```

### Runner API Reference

```go
// MigrationRunner interface
type MigrationRunner interface {
    Run(ctx context.Context, tx *sql.Tx) error
    Rollback(ctx context.Context, tx *sql.Tx) error
}

// Register a runner (typically in init())
gobase.RegisterMigrationRunner("runner-id", runner)

// Get a registered runner
runner, err := gobase.GetMigrationRunner("runner-id")

// List all registered runners
ids := gobase.ListMigrationRunners()

// Unregister a runner (useful for testing)
gobase.UnregisterMigrationRunner("runner-id")

// Clear all runners (useful for testing)
gobase.ClearMigrationRunners()
```

> **Note:** A changeset must have either `<sql>` or `<runMigration>`, but not both.

## Tracking Table Schema

gobase automatically creates a tracking table with the following columns:

| Column | Type | Description |
|--------|------|-------------|
| `id` | VARCHAR(255) | Changeset ID |
| `author` | VARCHAR(255) | Changeset author |
| `checksum` | VARCHAR(64) | MD5 hash to detect modifications |
| `dateexecuted` | TIMESTAMP | When the changeset was applied |
| `orderexecuted` | INTEGER | Execution order |
| `description` | TEXT | Comment from the changeset |

## License

See [LICENSE](LICENSE) for details.
