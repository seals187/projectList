-- +goose Up
-- Members of a personal list: its owner (access 'own') and the users it is
-- shared with (their access 'view' or 'edit'). One place for "who sees a
-- personal list"; the queries ask this view instead of repeating the rule.
CREATE VIEW checklist_members AS
SELECT c.id AS checklist_id, c.owner_id AS user_id, 'own' AS access
FROM checklists c WHERE c.owner_id IS NOT NULL
UNION ALL
SELECT s.checklist_id, s.user_id, s.access FROM checklist_shares s;

-- updated_at follows every change of the list itself too (title, display,
-- assignee, project), not only of its entries.
-- +goose StatementBegin
CREATE TRIGGER trg_checklist_touch_self AFTER UPDATE OF title, display, assignee_id, project_id ON checklists BEGIN
    UPDATE checklists SET updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER trg_checklist_touch_self;
DROP VIEW checklist_members;
