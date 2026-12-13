-- +goose Up
-- Background image ids are never reused: browsers cache /api/backgrounds/<id>
-- for a year (the content of an id never changes), and references to a deleted
-- image (e.g. in an open tab) must not show a new one. Without AUTOINCREMENT
-- SQLite gives the id of a deleted newest row to the next insert.
CREATE TABLE backgrounds_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    mime        TEXT     NOT NULL,
    size        INTEGER  NOT NULL,
    uploaded_by INTEGER  REFERENCES users (id) ON DELETE SET NULL,
    created_at  DATETIME NOT NULL,
    data        BLOB     NOT NULL
);
INSERT INTO backgrounds_new (id, mime, size, uploaded_by, created_at, data)
    SELECT id, mime, size, uploaded_by, created_at, data FROM backgrounds;
DROP TABLE backgrounds;
ALTER TABLE backgrounds_new RENAME TO backgrounds;

-- own backgrounds of users that point to an image deleted before this fix
UPDATE user_prefs SET value = '""'
    WHERE key = 'background' AND value LIKE '"img:%'
      AND CAST(substr(value, 6, length(value) - 6) AS INTEGER) NOT IN (SELECT id FROM backgrounds);

-- +goose Down
CREATE TABLE backgrounds_old (
    id          INTEGER PRIMARY KEY,
    mime        TEXT     NOT NULL,
    size        INTEGER  NOT NULL,
    uploaded_by INTEGER  REFERENCES users (id) ON DELETE SET NULL,
    created_at  DATETIME NOT NULL,
    data        BLOB     NOT NULL
);
INSERT INTO backgrounds_old (id, mime, size, uploaded_by, created_at, data)
    SELECT id, mime, size, uploaded_by, created_at, data FROM backgrounds;
DROP TABLE backgrounds;
ALTER TABLE backgrounds_old RENAME TO backgrounds;
