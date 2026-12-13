package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/seals187/projectList/internal/db"
	"github.com/seals187/projectList/internal/db/sqlc"
)

// Checklist lifecycle: the changes of a checklist that have side effects
// (activity log of its project, assignments that must follow who may see the
// list) go through these methods, as project changes go through the project
// lifecycle above. See GLOSSARY.md "Checklist", "Personal list", "Access".

// Displays of a checklist (see GLOSSARY.md "Display").
const (
	DisplaySimple   = "simple"
	DisplayDetailed = "detailed"
)

// Membership of a user in a list (see GLOSSARY.md "Owner", "Access"):
// MemberOwn, AccessEdit, AccessView or "" (none).
const (
	MemberOwn  = "own"
	AccessEdit = "edit"
	AccessView = "view"
)

// Accesses are the values a share may have.
var Accesses = []string{AccessView, AccessEdit}

// DefaultDisplay: a new empty personal list is simple, a new empty checklist
// in a project detailed. From a template: the template's display.
func DefaultDisplay(personal bool) string {
	if personal {
		return DisplaySimple
	}
	return DisplayDetailed
}

// ChecklistComplete: a checklist is complete when it has entries and all are
// checked off (an empty checklist is not complete).
func ChecklistComplete(total, done int64) bool { return total > 0 && done == total }

// Membership returns the membership of userID in the list id ("" if none).
func Membership(ctx context.Context, q *sqlc.Queries, id, userID int64) (string, error) {
	return q.GetChecklistMembership(ctx, sqlc.GetChecklistMembershipParams{
		ChecklistID: id, UserID: sql.NullInt64{Int64: userID, Valid: true},
	})
}

// Assignee is a user who may be assigned in a checklist.
type Assignee struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Assignable returns who may be assigned in the checklist c: in a project the
// users with access to its customer; in a personal list its owner and the
// users it is shared with the access 'edit' (only they can check entries off).
func Assignable(ctx context.Context, q *sqlc.Queries, c sqlc.GetChecklistWithCustomerRow) ([]Assignee, error) {
	out := []Assignee{}
	if c.ProjectID != nil {
		rows, err := q.ListUsersWithAccessToCustomer(ctx, c.CustomerID)
		for _, r := range rows {
			out = append(out, Assignee(r))
		}
		return out, err
	}
	rows, err := q.ListChecklistEditors(ctx, c.ID)
	for _, r := range rows {
		out = append(out, Assignee(r))
	}
	return out, err
}

// IsAssignable reports whether userID may be assigned in c.
func IsAssignable(ctx context.Context, q *sqlc.Queries, c sqlc.GetChecklistWithCustomerRow, userID int64) (bool, error) {
	all, err := Assignable(ctx, q, c)
	if err != nil {
		return false, err
	}
	for _, a := range all {
		if a.ID == userID {
			return true, nil
		}
	}
	return false, nil
}

// reconcileAssignees unassigns, in the list and its entries, everyone who may
// no longer be assigned there (after a change of its shares or its project).
func reconcileAssignees(ctx context.Context, q *sqlc.Queries, id int64) error {
	c, err := q.GetChecklistWithCustomer(ctx, id)
	if err != nil {
		return err
	}
	ok, err := Assignable(ctx, q, c)
	if err != nil {
		return err
	}
	allowed := map[int64]bool{}
	for _, a := range ok {
		allowed[a.ID] = true
	}
	assigned, err := q.ListChecklistAssigneeIDs(ctx, id)
	if err != nil {
		return err
	}
	for _, uid := range assigned {
		if allowed[uid] {
			continue
		}
		if err := q.UnassignChecklistUser(ctx, sqlc.UnassignChecklistUserParams{ChecklistID: id, UserID: &uid}); err != nil {
			return err
		}
		if err := q.UnassignChecklistItself(ctx, sqlc.UnassignChecklistItselfParams{ChecklistID: id, UserID: &uid}); err != nil {
			return err
		}
	}
	return nil
}

// logChecklist logs into the project of a checklist; personal lists have no log.
func (l *Lifecycle) logChecklist(ctx context.Context, projectID *int64, a Actor, kind, subject, detail string) {
	if projectID != nil {
		l.LogActivity(ctx, *projectID, a, kind, subject, detail)
	}
}

// NewChecklist describes an empty checklist: in a project, or (ProjectID nil)
// a personal list of the actor. Display "" = DefaultDisplay.
type NewChecklist struct {
	ProjectID *int64
	Title     string
	Display   string
}

// CreateChecklist creates an empty checklist at the end of its project (it
// is assigned to the project's owner) or a personal list of a.
func (l *Lifecycle) CreateChecklist(ctx context.Context, a Actor, n NewChecklist) (sqlc.Checklist, error) {
	display := n.Display
	if display == "" {
		display = DefaultDisplay(n.ProjectID == nil)
	}
	var cl sqlc.Checklist
	if n.ProjectID == nil {
		if a.ID == nil {
			return cl, ErrNoOwner
		}
		return l.Q.CreatePersonalList(ctx, sqlc.CreatePersonalListParams{OwnerID: a.ID, Title: n.Title, Display: display})
	}
	err := db.WithTx(ctx, l.DB, func(q *sqlc.Queries) error {
		pos, err := q.NextChecklistPosition(ctx, n.ProjectID)
		if err != nil {
			return err
		}
		cl, err = q.CreateChecklist(ctx, sqlc.CreateChecklistParams{ProjectID: n.ProjectID, Title: n.Title, Position: pos, Display: display})
		return err
	})
	if err != nil {
		return cl, err
	}
	l.logChecklist(ctx, cl.ProjectID, a, ActChecklistCreated, cl.Title, "")
	return cl, nil
}

// ChecklistChange are the properties of a checklist to change (nil: keep).
// Assignee: set ClearAssignee to remove the assignment.
type ChecklistChange struct {
	Title         *string
	Display       *string
	Assignee      *int64
	ClearAssignee bool
}

// UpdateChecklist changes title, display and assignee in one transaction.
// The caller has checked that the assignee is assignable (IsAssignable).
func (l *Lifecycle) UpdateChecklist(ctx context.Context, id int64, ch ChecklistChange) error {
	return db.WithTx(ctx, l.DB, func(q *sqlc.Queries) error {
		if ch.Title != nil {
			if _, err := q.UpdateChecklistTitle(ctx, sqlc.UpdateChecklistTitleParams{Title: *ch.Title, ID: id}); err != nil {
				return err
			}
		}
		if ch.Display != nil {
			if err := q.SetChecklistDisplay(ctx, sqlc.SetChecklistDisplayParams{Display: *ch.Display, ID: id}); err != nil {
				return err
			}
		}
		if ch.Assignee != nil || ch.ClearAssignee {
			return q.SetChecklistAssignee(ctx, sqlc.SetChecklistAssigneeParams{AssigneeID: ch.Assignee, ID: id})
		}
		return nil
	})
}

// LinkChecklist moves c into the project target (at the end of its
// checklists) or, with nil, makes it a personal list of its owner again. Who
// may no longer be assigned there (share users after linking, colleagues of
// the project after unlinking) is unassigned. Logs in both projects.
func (l *Lifecycle) LinkChecklist(ctx context.Context, a Actor, c sqlc.GetChecklistWithCustomerRow, target *int64) error {
	if samePtr(target, c.ProjectID) {
		return nil
	}
	err := db.WithTx(ctx, l.DB, func(q *sqlc.Queries) error {
		var pos int64
		if target != nil {
			var err error
			if pos, err = q.NextChecklistPosition(ctx, target); err != nil {
				return err
			}
		}
		if err := q.SetChecklistProject(ctx, sqlc.SetChecklistProjectParams{ProjectID: target, Position: pos, ID: c.ID}); err != nil {
			return err
		}
		return reconcileAssignees(ctx, q, c.ID)
	})
	if err != nil {
		return err
	}
	l.logChecklist(ctx, c.ProjectID, a, ActChecklistDeleted, c.Title, "")
	l.logChecklist(ctx, target, a, ActChecklistCreated, c.Title, "")
	return nil
}

// ShareChecklist replaces the shares of the personal list id (user → access;
// the owner must not be in it). Who loses the access 'edit' is unassigned.
// An unknown user: the reference error of the database.
func (l *Lifecycle) ShareChecklist(ctx context.Context, id int64, shares map[int64]string) error {
	return db.WithTx(ctx, l.DB, func(q *sqlc.Queries) error {
		if err := q.DeleteChecklistShares(ctx, id); err != nil {
			return err
		}
		for uid, acc := range shares {
			if err := q.AddChecklistShare(ctx, sqlc.AddChecklistShareParams{ChecklistID: id, UserID: uid, Access: acc}); err != nil {
				return err
			}
		}
		return reconcileAssignees(ctx, q, id)
	})
}

// DeleteChecklist deletes c with its entries and logs it in its project.
func (l *Lifecycle) DeleteChecklist(ctx context.Context, a Actor, c sqlc.GetChecklistWithCustomerRow) error {
	if err := l.Q.DeleteChecklist(ctx, c.ID); err != nil {
		return err
	}
	l.logChecklist(ctx, c.ProjectID, a, ActChecklistDeleted, c.Title, "")
	return nil
}

// ErrHeadingNotCheckable: only entries (kind 'item') can be checked off.
var ErrHeadingNotCheckable = errors.New("heading not checkable")

// SetItemDone checks the entry it off (records who and when; an entry already
// done keeps them) or unchecks it. Checking off is logged, and so is the
// checklist when it became complete (ChecklistComplete).
func (l *Lifecycle) SetItemDone(ctx context.Context, a Actor, it sqlc.GetItemWithCustomerRow, done bool) error {
	if it.Kind != "item" {
		return ErrHeadingNotCheckable
	}
	if done && it.DoneAt != nil {
		return nil
	}
	p := sqlc.SetItemDoneParams{ID: it.ID}
	if done {
		now := l.now().UTC()
		p.DoneAt, p.DoneBy = &now, a.ID
	}
	if err := l.Q.SetItemDone(ctx, p); err != nil {
		return err
	}
	if done {
		l.logItemDone(ctx, a, it.ChecklistID, it.ID)
	}
	return nil
}

func (l *Lifecycle) logItemDone(ctx context.Context, a Actor, checklistID, itemID int64) {
	cl, err := l.Q.GetChecklistWithCustomer(ctx, checklistID)
	if err != nil || cl.ProjectID == nil {
		return
	}
	title, err := l.Q.ItemTitle(ctx, itemID)
	if err != nil {
		return
	}
	l.logChecklist(ctx, cl.ProjectID, a, ActItemDone, cl.Title, title)
	if prog, err := l.Q.ChecklistProgress(ctx, checklistID); err == nil && ChecklistComplete(prog.Total, prog.Done) {
		l.logChecklist(ctx, cl.ProjectID, a, ActChecklistDone, cl.Title, "")
	}
}
