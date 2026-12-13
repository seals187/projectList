-- +goose Up
-- The access of a share (see GLOSSARY.md "Access"): 'view' (see the personal
-- list, change nothing) or 'edit' (change it like the owner, except sharing,
-- linking and deleting). Existing shares keep what they allowed so far: 'edit'.
ALTER TABLE checklist_shares ADD COLUMN access TEXT NOT NULL DEFAULT 'edit' CHECK (access IN ('view', 'edit'));

-- +goose Down
ALTER TABLE checklist_shares DROP COLUMN access;
