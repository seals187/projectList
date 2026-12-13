-- name: ListChecklistsByProject :many
-- Checklists of a project incl. progress (items only, no headings)
-- and latest due date, computed by aggregation.
SELECT c.id, c.project_id, c.title, c.template_id, c.position, c.assignee_id, c.display,
       CAST(COALESCE(a.name, '') AS TEXT) AS assignee_name,
       CAST(COUNT(i.id) AS INTEGER) AS total,
       CAST(COUNT(i.done_at) AS INTEGER) AS done,
       CAST(COALESCE(MAX(i.due_date), '') AS TEXT) AS due_date
FROM checklists c
LEFT JOIN checklist_items i ON i.checklist_id = c.id AND i.kind = 'item'
LEFT JOIN users a ON a.id = c.assignee_id
WHERE c.project_id = ?
GROUP BY c.id
ORDER BY c.position, c.id;

-- name: ListChecklistsWithProgress :many
-- Sidebar: all visible checklists incl. progress in one query.
SELECT c.id, c.project_id, c.title, c.display, c.owner_id,
       CAST(COUNT(i.id) AS INTEGER) AS total,
       CAST(COUNT(i.done_at) AS INTEGER) AS done,
       CAST(COALESCE(MIN(CASE WHEN i.done_at IS NULL THEN i.due_date END), '') AS TEXT) AS next_due
FROM checklists c
JOIN projects p ON p.id = c.project_id
LEFT JOIN checklist_items i ON i.checklist_id = c.id AND i.kind = 'item'
WHERE (sqlc.narg(user_id) IS NULL
       OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id)))
GROUP BY c.id
ORDER BY c.position, c.id;

-- name: ListItemsByChecklist :many
SELECT i.id, i.checklist_id, i.kind, i.title, i.description, i.note_color, i.bg_color, i.status, i.indent, i.lang, i.position,
       i.assignee_id, i.due_date, i.done_at, i.done_by,
       a.name AS assignee_name, d.name AS done_by_name
FROM checklist_items i
LEFT JOIN users a ON a.id = i.assignee_id
LEFT JOIN users d ON d.id = i.done_by
WHERE i.checklist_id = ?
ORDER BY i.position, i.id;

-- name: GetChecklistWithCustomer :one
-- customer_id 0: a personal list (no project).
SELECT c.id, c.project_id, c.title, c.template_id, c.position, c.assignee_id, c.owner_id, c.display, c.updated_at,
       CAST(COALESCE(a.name, '') AS TEXT) AS assignee_name,
       CAST(COALESCE(o.name, '') AS TEXT) AS owner_name,
       CAST(COALESCE(p.customer_id, 0) AS INTEGER) AS customer_id
FROM checklists c
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN users a ON a.id = c.assignee_id
LEFT JOIN users o ON o.id = c.owner_id
WHERE c.id = ?;

-- name: NextChecklistPosition :one
SELECT CAST(COALESCE(MAX(position), -1) + 1 AS INTEGER) FROM checklists WHERE project_id = sqlc.arg(project_id);

-- name: CreateChecklist :one
-- new checklists belong to the person responsible for the project (if any)
INSERT INTO checklists (project_id, title, template_id, position, assignee_id, display, created_at, updated_at)
VALUES (sqlc.arg(project_id), sqlc.arg(title), sqlc.arg(template_id), sqlc.arg(position),
        (SELECT p.owner_id FROM projects p WHERE p.id = sqlc.arg(project_id)), sqlc.arg(display),
        strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
RETURNING *;

-- name: CreatePersonalList :one
INSERT INTO checklists (owner_id, title, template_id, display, created_at, updated_at)
VALUES (sqlc.arg(owner_id), sqlc.arg(title), sqlc.arg(template_id), sqlc.arg(display),
        strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
RETURNING *;

-- name: SetChecklistDisplay :exec
UPDATE checklists SET display = ? WHERE id = ?;

-- name: SetChecklistProject :exec
-- Links a checklist to a project (at the end of its checklists) or, with
-- project_id NULL, makes it a personal list of its owner again.
UPDATE checklists SET project_id = sqlc.narg(project_id), position = sqlc.arg(position)
WHERE id = sqlc.arg(id);

-- name: ListChecklistShares :many
SELECT u.id, u.name, s.access FROM checklist_shares s JOIN users u ON u.id = s.user_id
WHERE s.checklist_id = ? ORDER BY u.name COLLATE NOCASE;

-- name: DeleteChecklistShares :exec
DELETE FROM checklist_shares WHERE checklist_id = ?;

-- name: AddChecklistShare :exec
INSERT INTO checklist_shares (checklist_id, user_id, access) VALUES (?, ?, ?)
ON CONFLICT (checklist_id, user_id) DO UPDATE SET access = excluded.access;

-- name: GetChecklistMembership :one
-- The membership of a user in a list: 'own', 'edit', 'view' or '' (none).
SELECT CAST(COALESCE((SELECT m.access FROM checklist_members m
                      WHERE m.checklist_id = sqlc.arg(checklist_id) AND m.user_id = sqlc.arg(user_id)
                      ORDER BY m.access = 'own' DESC LIMIT 1), '') AS TEXT) AS access;

-- name: ListChecklistEditors :many
-- Owner and the users with the access 'edit' of a list (who may be assigned in a personal list).
SELECT u.id, u.name, u.email
FROM checklist_members m JOIN users u ON u.id = m.user_id
WHERE m.checklist_id = ? AND m.access IN ('own', 'edit')
ORDER BY u.name COLLATE NOCASE;

-- name: ListChecklistAssigneeIDs :many
-- Everyone assigned in a list: to the list itself or to one of its entries.
SELECT CAST(i.assignee_id AS INTEGER) AS user_id FROM checklist_items i
WHERE i.checklist_id = sqlc.arg(checklist_id) AND i.assignee_id IS NOT NULL
UNION
SELECT CAST(c.assignee_id AS INTEGER) FROM checklists c
WHERE c.id = sqlc.arg(checklist_id) AND c.assignee_id IS NOT NULL;

-- name: UnassignChecklistUser :exec
-- A user may no longer be assigned in a list: their entries are unassigned.
UPDATE checklist_items SET assignee_id = NULL WHERE checklist_id = sqlc.arg(checklist_id) AND assignee_id = sqlc.arg(user_id);

-- name: UnassignChecklistItself :exec
UPDATE checklists SET assignee_id = NULL WHERE id = sqlc.arg(checklist_id) AND assignee_id = sqlc.arg(user_id);

-- name: ListLists :many
-- The "Lists" of a user: own personal lists, personal lists shared with them,
-- and checklists in (not archived, visible) projects that are assigned to them
-- or that they own (personal lists they linked to a project). Newest change first.
SELECT c.id, c.title, c.display, c.project_id, c.owner_id, c.updated_at,
       CAST(COALESCE(p.name, '') AS TEXT) AS project_name,
       CAST(COALESCE(p.customer_id, 0) AS INTEGER) AS customer_id,
       CAST(COALESCE(o.name, '') AS TEXT) AS owner_name,
       CAST(EXISTS (SELECT 1 FROM checklist_shares s WHERE s.checklist_id = c.id) AS INTEGER) AS shared,
       CAST(COALESCE((SELECT m.access FROM checklist_members m WHERE m.checklist_id = c.id AND m.user_id = sqlc.arg(me)
                      ORDER BY m.access = 'own' DESC LIMIT 1), '') AS TEXT) AS membership,
       CAST((SELECT COUNT(*) FROM checklist_items i WHERE i.checklist_id = c.id AND i.kind = 'item') AS INTEGER) AS total,
       CAST((SELECT COUNT(i.done_at) FROM checklist_items i WHERE i.checklist_id = c.id AND i.kind = 'item') AS INTEGER) AS done
FROM checklists c
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN users o ON o.id = c.owner_id
WHERE (c.project_id IS NULL
       AND EXISTS (SELECT 1 FROM checklist_members m WHERE m.checklist_id = c.id AND m.user_id = sqlc.arg(me)))
   OR (c.project_id IS NOT NULL
       AND (c.assignee_id = sqlc.arg(me) OR c.owner_id = sqlc.arg(me))
       AND p.status != 'archived'
       AND (sqlc.narg(user_id) IS NULL
            OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id))))
ORDER BY c.updated_at DESC, c.id DESC;

-- name: CountPersonalLists :one
-- Personal lists of a user (for the warning when the user is deleted).
SELECT CAST(COUNT(*) AS INTEGER) AS total,
       CAST(COALESCE(SUM(EXISTS (SELECT 1 FROM checklist_shares s WHERE s.checklist_id = c.id)), 0) AS INTEGER) AS shared
FROM checklists c WHERE c.owner_id = ? AND c.project_id IS NULL;

-- name: TransferPersonalLists :exec
-- Hands the personal lists of a user over to another one. A share with the new
-- owner is dropped first (the owner sees the list anyway).
UPDATE checklists SET owner_id = sqlc.arg(to_user)
WHERE owner_id = sqlc.arg(from_user) AND project_id IS NULL;

-- name: DeleteSharesOfOwnerWith :exec
DELETE FROM checklist_shares
WHERE user_id = sqlc.arg(to_user)
  AND checklist_id IN (SELECT c.id FROM checklists c WHERE c.owner_id = sqlc.arg(from_user) AND c.project_id IS NULL);

-- name: DeletePersonalLists :exec
DELETE FROM checklists WHERE owner_id = ? AND project_id IS NULL;

-- name: AssignChecklistsToOwner :exec
-- new person responsible: takes over the checklists without a person and those of the previous one
UPDATE checklists SET assignee_id = sqlc.narg(new_owner)
WHERE project_id = sqlc.arg(project_id) AND (assignee_id IS NULL OR assignee_id = sqlc.narg(old_owner));

-- name: UpdateChecklistTitle :one
UPDATE checklists SET title = ? WHERE id = ? RETURNING *;

-- name: DeleteChecklist :exec
DELETE FROM checklists WHERE id = ?;

-- name: SetChecklistPosition :execrows
UPDATE checklists SET position = ? WHERE id = ? AND project_id = ?;

-- name: SearchChecklists :many
-- scope as in SearchProjects; checklists of archived projects come last.
-- Personal lists (project_id 0) of @me or shared with @me are found too (never archived).
SELECT c.id, c.title,
       CAST(COALESCE(c.project_id, 0) AS INTEGER) AS project_id,
       CAST(COALESCE(p.name, '') AS TEXT) AS project_name,
       CAST(COALESCE(p.customer_id, 0) AS INTEGER) AS customer_id,
       CAST(COALESCE(p.status, '') AS TEXT) AS project_status
FROM checklists c
LEFT JOIN projects p ON p.id = c.project_id
WHERE instr(lower(c.title), lower(sqlc.arg(needle))) > 0
  AND ((c.project_id IS NOT NULL
        AND (sqlc.arg(scope) = '' OR (p.status = 'archived') = (sqlc.arg(scope) = 'archived'))
        AND (sqlc.narg(user_id) IS NULL
             OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id))))
    OR (c.project_id IS NULL AND sqlc.arg(scope) != 'archived'
        AND EXISTS (SELECT 1 FROM checklist_members m WHERE m.checklist_id = c.id AND m.user_id = sqlc.arg(me))))
ORDER BY p.status = 'archived', c.title COLLATE NOCASE
LIMIT 10;

-- name: SetChecklistAssignee :exec
UPDATE checklists SET assignee_id = ? WHERE id = ?;

-- name: ListMyChecklists :many
-- Checklists assigned to a user (not archived), incl. progress.
SELECT c.id, c.title, c.project_id, p.name AS project_name, cu.id AS customer_id, cu.name AS customer_name,
       CAST(COUNT(i.id) AS INTEGER) AS total,
       CAST(COUNT(i.done_at) AS INTEGER) AS done,
       CAST(COALESCE(MIN(CASE WHEN i.done_at IS NULL THEN i.due_date END), '') AS TEXT) AS due_date
FROM checklists c
JOIN projects p ON p.id = c.project_id
JOIN customers cu ON cu.id = p.customer_id
LEFT JOIN checklist_items i ON i.checklist_id = c.id AND i.kind = 'item'
WHERE c.assignee_id = sqlc.arg(assignee_id)
  AND p.status != 'archived'
  AND (sqlc.narg(user_id) IS NULL
       OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id)))
GROUP BY c.id
ORDER BY cu.name COLLATE NOCASE, p.name COLLATE NOCASE, c.position;

-- name: GetChecklist :one
SELECT * FROM checklists WHERE id = ?;
