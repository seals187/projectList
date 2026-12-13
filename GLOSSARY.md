# ProjectList

Project and task tracking for an IT service team: customers, their projects, and the checklists and tables used to carry out the work.

## Language

### Checklists

**Checklist**:
An ordered set of entries to work through. Every checklist has a **Display**: simple (a **List**) or detailed. Both displays show the same entries.
_Avoid_: Tabellen-Checkliste, table checklist

**Display**:
How a checklist is shown and edited: *simple* or *detailed*. It can be switched at any time without losing entries.
_Avoid_: Type, mode, kind

**List**:
A checklist shown in the simple display: sections, entries with a done checkbox, a note, a due date and an assignee. German UI: „Liste“, badge „Einfach“.
_Avoid_: Simple checklist, todo

**Detailed checklist**:
A checklist shown in the detailed display: the full block editor with free-text status, colors, indentation, code blocks and other block kinds. German UI: „Checkliste“, badge „Ausführlich“.
_Avoid_: Table checklist, Tabellen-Checkliste

**Note**:
Additional text attached to a single entry, such as "TTL 24h vorher auf 300 setzen". The entry shows a marker when it has a note.
_Avoid_: Comment, description

**Section**:
A heading that groups the entries below it, with its own progress (e.g. "Vorbereitung 2/4"). In a **List** every heading is a section of the entries directly below it; in a **Detailed checklist** a section reaches to the next heading of the same or a higher level and includes its sub-sections.
_Avoid_: Group, heading block

**Complete**:
A checklist (or section) whose entries are all checked off. An empty one is not complete, and it has no open entries either.
_Avoid_: Finished, closed

### Ownership and visibility

**Role**:
What a user may do with customer and project data: *admin* (everything), *member* (read and change) or *viewer* (read only). Does not limit personal lists: there the **Access** of a share decides.

**Personal list**:
A checklist that belongs to no project. Only its **Owner** and the users it is **shared** with can see it.
_Avoid_: Private list

**Owner**:
The user a personal list belongs to. When a user is deleted, their personal lists are either deleted with them or handed over to another user, who becomes the new owner.

**Shared**:
A personal list is shared when its owner has granted access to specific other users. Each of them has an **Access**.
_Avoid_: Team list

**Access**:
What a user a personal list is shared with may do: *view* (see it, change nothing, checking entries off included) or *edit* (change it like the owner, except sharing, linking and deleting). Set per user by the owner; independent of the user's **Role**. German UI: „Nur lesen“ / „Lesen und bearbeiten“.
_Avoid_: Viewer (that is a role), read permission, Leserecht

**Linked project**:
The project a checklist belongs to. A personal list that gets linked to a project becomes visible to everyone with access to the project's customer. If the link is removed, it becomes a personal list of its owner again.

**Table**:
A spreadsheet (workbook with sheets and cells) inside a project. Not a checklist.
_Avoid_: Tabellen-Checkliste
