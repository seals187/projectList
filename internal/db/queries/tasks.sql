-- Tasks of a user: entries assigned to them in visible, not archived projects,
-- and in personal lists they own or that are shared with them (project_id and
-- customer_id 0, names '').

-- name: CountMyOpenTasks :one
SELECT COUNT(*)
FROM checklist_items i
JOIN checklists c ON c.id = i.checklist_id
LEFT JOIN projects p ON p.id = c.project_id
WHERE i.assignee_id = sqlc.arg(assignee_id)
  AND i.done_at IS NULL
  AND i.kind = 'item'
  AND ((c.project_id IS NOT NULL
        AND p.status != 'archived'
        AND (sqlc.narg(user_id) IS NULL
             OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id))))
    OR (c.project_id IS NULL
        AND EXISTS (SELECT 1 FROM checklist_members cm WHERE cm.checklist_id = c.id AND cm.user_id = sqlc.arg(assignee_id))));

-- name: ListMyTasks :many
SELECT i.id, i.title, i.description, i.note_color, i.due_date, i.done_at,
       c.id AS checklist_id, c.title AS checklist_title,
       CAST(COALESCE(p.id, 0) AS INTEGER) AS project_id,
       CAST(COALESCE(p.name, '') AS TEXT) AS project_name,
       CAST(COALESCE(cu.id, 0) AS INTEGER) AS customer_id,
       CAST(COALESCE(cu.name, '') AS TEXT) AS customer_name
FROM checklist_items i
JOIN checklists c ON c.id = i.checklist_id
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN customers cu ON cu.id = p.customer_id
WHERE i.assignee_id = sqlc.arg(assignee_id)
  AND i.done_at IS NULL
  AND i.kind = 'item'
  AND ((c.project_id IS NOT NULL
        AND p.status != 'archived'
        AND (sqlc.narg(user_id) IS NULL
             OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id))))
    OR (c.project_id IS NULL
        AND EXISTS (SELECT 1 FROM checklist_members cm WHERE cm.checklist_id = c.id AND cm.user_id = sqlc.arg(assignee_id))))
ORDER BY i.due_date IS NULL, i.due_date, cu.name COLLATE NOCASE, p.name COLLATE NOCASE, c.position, i.position
LIMIT 500;

-- name: ListMyDoneTasks :many
-- Done items assigned to the user within the last 30 days, newest first.
SELECT i.id, i.title, i.description, i.note_color, i.due_date, i.done_at,
       c.id AS checklist_id, c.title AS checklist_title,
       CAST(COALESCE(p.id, 0) AS INTEGER) AS project_id,
       CAST(COALESCE(p.name, '') AS TEXT) AS project_name,
       CAST(COALESCE(cu.id, 0) AS INTEGER) AS customer_id,
       CAST(COALESCE(cu.name, '') AS TEXT) AS customer_name
FROM checklist_items i
JOIN checklists c ON c.id = i.checklist_id
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN customers cu ON cu.id = p.customer_id
WHERE i.assignee_id = sqlc.arg(assignee_id)
  AND i.done_at IS NOT NULL
  AND i.done_at >= datetime('now', '-30 days')
  AND i.kind = 'item'
  AND ((c.project_id IS NOT NULL
        AND (sqlc.narg(user_id) IS NULL
             OR p.customer_id IN (SELECT m.customer_id FROM memberships m WHERE m.user_id = sqlc.narg(user_id))))
    OR (c.project_id IS NULL
        AND EXISTS (SELECT 1 FROM checklist_members cm WHERE cm.checklist_id = c.id AND cm.user_id = sqlc.arg(assignee_id))))
ORDER BY i.done_at DESC
LIMIT 200;
