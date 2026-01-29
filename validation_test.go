package gobase

import (
	"strings"
	"testing"
)

func TestValidateChangelog_EmptyChangelog(t *testing.T) {
	xml := `<gobase changelogtable="test_table"></gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for empty changelog, got nil")
	}
	if !strings.Contains(err.Error(), "must contain at least one") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_MissingID(t *testing.T) {
	xml := `<gobase>
		<change author="dev">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for missing id, got nil")
	}
	if !strings.Contains(err.Error(), "'id' attribute is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_EmptyID(t *testing.T) {
	xml := `<gobase>
		<change id="   " author="dev">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for empty id, got nil")
	}
	if !strings.Contains(err.Error(), "'id' attribute is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_MissingAuthor(t *testing.T) {
	xml := `<gobase>
		<change id="001">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for missing author, got nil")
	}
	if !strings.Contains(err.Error(), "'author' attribute is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_EmptyAuthor(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="  ">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for empty author, got nil")
	}
	if !strings.Contains(err.Error(), "'author' attribute is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_DuplicateChangeset(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sql>CREATE TABLE test1 (id INT)</sql>
		</change>
		<change id="001" author="dev">
			<sql>CREATE TABLE test2 (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for duplicate changeset, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate changeset") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_DifferentAuthorsSameID(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev1">
			<sql>CREATE TABLE test1 (id INT)</sql>
		</change>
		<change id="001" author="dev2">
			<sql>CREATE TABLE test2 (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for different authors with same id: %v", err)
	}
}

func TestValidateChangelog_NoExecutionType(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<comment>Missing SQL</comment>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for changeset with no execution type, got nil")
	}
	if !strings.Contains(err.Error(), "must have one of") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_MultipleExecutionTypes(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sql>CREATE TABLE test (id INT)</sql>
			<runMigration runner="test-runner"/>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for multiple execution types, got nil")
	}
	if !strings.Contains(err.Error(), "can only have one of") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_SqlFileWithoutPath(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sqlFile rollback="rollback.sql"/>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for sqlFile without path, got nil")
	}
	if !strings.Contains(err.Error(), "must have 'path' attribute") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_SqlFileWithEmptyPath(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sqlFile path="   " rollback="rollback.sql"/>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for sqlFile with empty path, got nil")
	}
	if !strings.Contains(err.Error(), "must have 'path' attribute") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_RunMigrationWithoutRunner(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<runMigration/>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for runMigration without runner, got nil")
	}
	if !strings.Contains(err.Error(), "must have 'runner' attribute") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_RunMigrationWithEmptyRunner(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<runMigration runner="  "/>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for runMigration with empty runner, got nil")
	}
	if !strings.Contains(err.Error(), "must have 'runner' attribute") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_ConditionWithoutSQL(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<cond></cond>
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for condition without sql, got nil")
	}
	if !strings.Contains(err.Error(), "<cond> element must contain <sql>") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_ConditionWithEmptySQL(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<cond>
				<sql>   </sql>
			</cond>
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	_, err := parseChangelog(strings.NewReader(xml))
	if err == nil {
		t.Fatal("expected error for condition with empty sql, got nil")
	}
	if !strings.Contains(err.Error(), "<cond> element must contain <sql>") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateChangelog_ValidSQL(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<comment>Test change</comment>
			<sql>CREATE TABLE test (id INT)</sql>
			<rollback>DROP TABLE test</rollback>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for valid SQL changeset: %v", err)
	}
	if len(changelog.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(changelog.Changes))
	}
}

func TestValidateChangelog_ValidSqlFile(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<comment>Test change</comment>
			<sqlFile path="migration.sql" rollback="rollback.sql"/>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for valid sqlFile changeset: %v", err)
	}
	if len(changelog.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(changelog.Changes))
	}
}

func TestValidateChangelog_ValidRunMigration(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<comment>Test change</comment>
			<runMigration runner="test-runner"/>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for valid runMigration changeset: %v", err)
	}
	if len(changelog.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(changelog.Changes))
	}
}

func TestValidateChangelog_ValidWithCondition(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<comment>Test change</comment>
			<cond>
				<sql>SELECT 1 FROM users LIMIT 1</sql>
			</cond>
			<sql>CREATE TABLE posts (id INT)</sql>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for valid changeset with condition: %v", err)
	}
	if len(changelog.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(changelog.Changes))
	}
}

func TestValidateChangelog_MultipleValidChangesets(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sql>CREATE TABLE test1 (id INT)</sql>
		</change>
		<change id="002" author="dev">
			<sqlFile path="migration2.sql"/>
		</change>
		<change id="003" author="dev">
			<runMigration runner="test-runner"/>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for multiple valid changesets: %v", err)
	}
	if len(changelog.Changes) != 3 {
		t.Errorf("expected 3 changes, got %d", len(changelog.Changes))
	}
}

func TestValidateChangelog_FailOnErrorAttribute(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev" failOnError="false">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error for changeset with failOnError: %v", err)
	}
	if changelog.Changes[0].FailOnError == nil || *changelog.Changes[0].FailOnError {
		t.Error("expected failOnError to be false")
	}
}

func TestValidateChangelog_DefaultChangelogTable(t *testing.T) {
	xml := `<gobase>
		<change id="001" author="dev">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changelog.ChangelogTable != "gobase_dbchangelog" {
		t.Errorf("expected default changelog table name, got %s", changelog.ChangelogTable)
	}
}

func TestValidateChangelog_CustomChangelogTable(t *testing.T) {
	xml := `<gobase changelogtable="my_custom_table">
		<change id="001" author="dev">
			<sql>CREATE TABLE test (id INT)</sql>
		</change>
	</gobase>`
	changelog, err := parseChangelog(strings.NewReader(xml))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if changelog.ChangelogTable != "my_custom_table" {
		t.Errorf("expected custom changelog table name, got %s", changelog.ChangelogTable)
	}
}
