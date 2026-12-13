-- +goose Up
-- Personal lists and the display of a checklist (see GLOSSARY.md):
--   * checklists.project_id becomes optional: a checklist without a project is a
--     personal list of its owner (owner_id). A checklist always has a project or
--     an owner. When a personal list is linked to a project, owner_id stays, so
--     that removing the link makes it a personal list of the owner again.
--   * checklists.display: 'simple' (a list) or 'detailed' (the block editor).
--   * checklists.updated_at: last change of the checklist or one of its entries
--     (kept up to date by the triggers below).
--   * checklist_shares: users a personal list is shared with.
--   * checklist_templates.display: the display of checklists made from it.
--
-- SQLite cannot drop NOT NULL, so checklists is rebuilt. Foreign keys cannot be
-- switched off inside the migration's transaction, so dropping the old table
-- cascades into its children: the entries and the references from
-- template_uses / automation_runs are kept aside first and restored with the
-- same ids afterwards. The favorites trigger is dropped before and recreated.
DROP TRIGGER trg_favorites_checklist_deleted;

CREATE TABLE keep_items (
    id INTEGER, checklist_id INTEGER, title TEXT, description TEXT, position INTEGER,
    assignee_id INTEGER, due_date TEXT, done_at DATETIME, done_by INTEGER, kind TEXT,
    indent INTEGER, lang TEXT, note_color TEXT, bg_color TEXT, status TEXT, created_at TEXT
);
INSERT INTO keep_items
SELECT id, checklist_id, title, description, position, assignee_id, due_date, done_at, done_by, kind,
       indent, lang, note_color, bg_color, status, created_at
FROM checklist_items;

CREATE TABLE keep_refs (source TEXT, row_id INTEGER, checklist_id INTEGER);
INSERT INTO keep_refs SELECT 'use', id, checklist_id FROM template_uses WHERE checklist_id IS NOT NULL;
INSERT INTO keep_refs SELECT 'run', id, checklist_id FROM automation_runs WHERE checklist_id IS NOT NULL;

CREATE TABLE checklists_new (
    id          INTEGER PRIMARY KEY,
    project_id  INTEGER REFERENCES projects (id) ON DELETE CASCADE,
    title       TEXT    NOT NULL,
    -- origin reference only; contents are copied when the template is applied
    template_id INTEGER REFERENCES checklist_templates (id) ON DELETE SET NULL,
    position    INTEGER NOT NULL DEFAULT 0,
    assignee_id INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL DEFAULT '',
    -- personal lists: deleted or handed over by the server before the user is deleted
    owner_id    INTEGER REFERENCES users (id) ON DELETE SET NULL,
    display     TEXT    NOT NULL DEFAULT 'detailed' CHECK (display IN ('simple', 'detailed')),
    updated_at  TEXT    NOT NULL DEFAULT '',
    CHECK (project_id IS NOT NULL OR owner_id IS NOT NULL)
);
INSERT INTO checklists_new (id, project_id, title, template_id, position, assignee_id, created_at, updated_at)
SELECT id, project_id, title, template_id, position, assignee_id, created_at, created_at FROM checklists;

DROP TABLE checklists;
ALTER TABLE checklists_new RENAME TO checklists;

CREATE INDEX idx_checklists_project_id ON checklists (project_id, position);
CREATE INDEX idx_checklists_template_id ON checklists (template_id);
CREATE INDEX idx_checklists_owner_id ON checklists (owner_id);

INSERT INTO checklist_items
    (id, checklist_id, title, description, position, assignee_id, due_date, done_at, done_by, kind,
     indent, lang, note_color, bg_color, status, created_at)
SELECT id, checklist_id, title, description, position, assignee_id, due_date, done_at, done_by, kind,
       indent, lang, note_color, bg_color, status, created_at
FROM keep_items;
UPDATE template_uses SET checklist_id = (SELECT k.checklist_id FROM keep_refs k WHERE k.source = 'use' AND k.row_id = template_uses.id)
WHERE id IN (SELECT row_id FROM keep_refs WHERE source = 'use');
UPDATE automation_runs SET checklist_id = (SELECT k.checklist_id FROM keep_refs k WHERE k.source = 'run' AND k.row_id = automation_runs.id)
WHERE id IN (SELECT row_id FROM keep_refs WHERE source = 'run');
DROP TABLE keep_items;
DROP TABLE keep_refs;

-- +goose StatementBegin
CREATE TRIGGER trg_favorites_checklist_deleted AFTER DELETE ON checklists BEGIN
    DELETE FROM user_favorites WHERE kind = 'checklist' AND target_id = OLD.id;
END;
-- +goose StatementEnd

-- updated_at follows every change of an entry
-- +goose StatementBegin
CREATE TRIGGER trg_checklist_touch_insert AFTER INSERT ON checklist_items BEGIN
    UPDATE checklists SET updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.checklist_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER trg_checklist_touch_update AFTER UPDATE ON checklist_items BEGIN
    UPDATE checklists SET updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.checklist_id;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER trg_checklist_touch_delete AFTER DELETE ON checklist_items BEGIN
    UPDATE checklists SET updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.checklist_id;
END;
-- +goose StatementEnd

CREATE TABLE checklist_shares (
    checklist_id INTEGER NOT NULL REFERENCES checklists (id) ON DELETE CASCADE,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (checklist_id, user_id)
);
CREATE INDEX idx_checklist_shares_user_id ON checklist_shares (user_id);

ALTER TABLE checklist_templates ADD COLUMN display TEXT NOT NULL DEFAULT 'detailed' CHECK (display IN ('simple', 'detailed'));

-- +goose Down
-- Personal lists cannot exist without the new columns: they are removed.
-- The rebuilt checklists table keeps its new columns (they are harmless).
DROP TRIGGER trg_checklist_touch_insert;
DROP TRIGGER trg_checklist_touch_update;
DROP TRIGGER trg_checklist_touch_delete;
DROP TABLE checklist_shares;
DELETE FROM checklists WHERE project_id IS NULL;
ALTER TABLE checklist_templates DROP COLUMN display;
