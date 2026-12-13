package db

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/seals187/projectList/migrations"
)

// Migration 00031 rebuilds checklists (project_id optional). The entries,
// favorites and template uses of existing checklists must survive, and the
// references must point to the new table afterwards.
func TestMigratePersonalLists(t *testing.T) {
	ctx := context.Background()
	d, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := goose.NewProvider(goose.DialectSQLite3, d, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 30); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := d.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	exec(`INSERT INTO users (id, email, name, password_hash, role) VALUES (1, 'a@x', 'A', 'x', 'admin')`)
	exec(`INSERT INTO customers (id, name) VALUES (1, 'K1')`)
	exec(`INSERT INTO projects (id, customer_id, name) VALUES (10, 1, 'P10')`)
	exec(`INSERT INTO checklist_templates (id, name) VALUES (5, 'T')`)
	exec(`INSERT INTO checklists (id, project_id, title, template_id, position, assignee_id, created_at)
		VALUES (100, 10, 'C100', 5, 0, 1, '2026-01-02T03:04:05Z'), (101, 10, 'C101', NULL, 1, NULL, '')`)
	exec(`INSERT INTO checklist_items (id, checklist_id, title, position) VALUES (1, 100, 'a', 0), (2, 100, 'b', 1), (3, 101, 'c', 0)`)
	exec(`INSERT INTO user_favorites (user_id, kind, target_id) VALUES (1, 'checklist', 100), (1, 'checklist', 101)`)
	exec(`INSERT INTO template_uses (template_id, project_id, checklist_id, used_at) VALUES (5, 10, 100, '')`)
	exec(`INSERT INTO automation_runs (project_id, checklist_id, status, code, created_at) VALUES (10, 101, 'ok', 'created', '')`)

	if _, err := p.UpTo(ctx, 31); err != nil {
		t.Fatal(err)
	}

	if n := count(`SELECT COUNT(*) FROM checklist_items`); n != 3 {
		t.Fatalf("entries after migration: %d, want 3", n)
	}
	if n := count(`SELECT COUNT(*) FROM user_favorites WHERE kind = 'checklist'`); n != 2 {
		t.Fatalf("favorites after migration: %d, want 2", n)
	}
	if n := count(`SELECT COUNT(*) FROM template_uses WHERE checklist_id = 100`); n != 1 {
		t.Fatalf("template use lost")
	}
	if n := count(`SELECT COUNT(*) FROM automation_runs WHERE checklist_id = 101`); n != 1 {
		t.Fatalf("automation run reference lost")
	}
	if n := count(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('keep_items', 'keep_refs', 'checklists_new')`); n != 0 {
		t.Fatal("temporary tables left over")
	}
	var display, updated string
	var assignee int64
	if err := d.QueryRowContext(ctx, `SELECT display, updated_at, assignee_id FROM checklists WHERE id = 100`).Scan(&display, &updated, &assignee); err != nil {
		t.Fatal(err)
	}
	if display != "detailed" || updated != "2026-01-02T03:04:05Z" || assignee != 1 {
		t.Fatalf("checklist 100: display=%q updated_at=%q assignee=%d", display, updated, assignee)
	}
	if n := count(`SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM sqlite_master WHERE sql LIKE '%checklists_old%'`); n != 0 {
		t.Fatal("a schema object still refers to checklists_old")
	}
	if n := count(`SELECT COUNT(*) FROM checklist_templates WHERE display = 'detailed'`); n != 1 {
		t.Fatal("template display missing")
	}

	// A personal list needs an owner; a checklist without project and owner is rejected.
	exec(`INSERT INTO checklists (id, project_id, owner_id, title, display) VALUES (200, NULL, 1, 'Mine', 'simple')`)
	if _, err := d.ExecContext(ctx, `INSERT INTO checklists (id, title) VALUES (201, 'Nobody')`); err == nil {
		t.Fatal("checklist without project and owner was accepted")
	}

	// Entries keep the updated_at of their checklist current.
	exec(`INSERT INTO checklist_items (checklist_id, title, position) VALUES (101, 'd', 1)`)
	if count(`SELECT COUNT(*) FROM checklists WHERE id = 101 AND updated_at != ''`) != 1 {
		t.Fatal("updated_at not touched by a new entry")
	}

	// The references point to the new table: deleting cascades and the favorites trigger fires.
	exec(`DELETE FROM checklists WHERE id = 100`)
	if n := count(`SELECT COUNT(*) FROM checklist_items WHERE checklist_id = 100`); n != 0 {
		t.Fatalf("entries of a deleted checklist: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM user_favorites WHERE target_id = 100`); n != 0 {
		t.Fatal("favorite of a deleted checklist kept")
	}
	if n := count(`SELECT COUNT(*) FROM template_uses WHERE checklist_id IS NULL`); n != 1 {
		t.Fatal("template use not detached")
	}
	exec(`INSERT INTO checklist_shares (checklist_id, user_id) VALUES (200, 1)`)

	if _, err := p.DownTo(ctx, 30); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT COUNT(*) FROM checklists WHERE id = 200`); n != 0 {
		t.Fatal("personal list kept after down migration")
	}
}
