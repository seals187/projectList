package httpapi

import (
	"context"

	"github.com/seals187/projectList/internal/authz"
	"github.com/seals187/projectList/internal/db/sqlc"
	"github.com/seals187/projectList/internal/service"
)

// Customer scope: every customer-owned entity (project, checklist, table,
// entry, file) is visible only to admins and to users assigned to its customer.
// All single-entity reads go through the loaders below; an entity that does not
// exist and one the user may not see both give 404, so existence is not
// revealed. Lists use authz.User.VisibilityFilter in SQL instead.
//
// Personal lists (a checklist without a project, see GLOSSARY.md) have no
// customer: only their owner and the users they are shared with see them,
// whatever their role; admins included, nobody else. What a user may do with
// a checklist: rightsOf.
//
// The role gate (viewer/member/admin) is separate: the authed/writer/admin
// wrappers in server.go. Templates, tags and the template library are global
// (visible to every signed-in user) and are not scoped.

// scoped loads a row with get and checks access to the customer it belongs to.
func scoped[T any](ctx context.Context, s *Server, u authz.User, id int64,
	get func(context.Context, int64) (T, error), customerOf func(T) int64) (T, error) {
	row, err := get(ctx, id)
	if err != nil {
		return row, err
	}
	return row, s.requireCustomer(ctx, u, customerOf(row))
}

// requireCustomer checks access to a customer (404 without access).
func (s *Server) requireCustomer(ctx context.Context, u authz.User, customerID int64) error {
	ok, err := authz.CanAccessCustomer(ctx, s.q, u, customerID)
	if err != nil {
		return err
	}
	if !ok {
		return errNotFound()
	}
	return nil
}

// loadCustomer checks that the customer exists and u may see it.
func (s *Server) loadCustomer(ctx context.Context, u authz.User, id int64) (sqlc.Customer, error) {
	return scoped(ctx, s, u, id, s.q.GetCustomer, func(c sqlc.Customer) int64 { return c.ID })
}

func (s *Server) loadProject(ctx context.Context, u authz.User, id int64) (sqlc.Project, error) {
	return scoped(ctx, s, u, id, s.q.GetProject, func(p sqlc.Project) int64 { return p.CustomerID })
}

// checklistRights: what a user may do with a checklist they can see. The one
// rule for it, used for single checklists (loadChecklist) and for the "Lists"
// (toListEntries), and sent to the web app, which only reads it.
type checklistRights struct {
	Edit     bool `json:"edit"`     // entries, title, display, assignees
	Share    bool `json:"share"`    // choose who the personal list is shared with
	Link     bool `json:"link"`     // link to a project / unlink (moving into a project also needs the write role)
	Delete   bool `json:"delete"`   // delete the checklist
	Template bool `json:"template"` // save it as a template
}

// rightsOf: in a project the role decides (members and admins change and
// delete); a personal list is changed by its owner and the users with the
// access 'edit', whatever their role, and only the owner shares, links and
// deletes it. Only the owner links or unlinks (also once linked); a personal
// list is linked only with the write role (a viewer may unlink).
// membership: service.MemberOwn, AccessEdit, AccessView or "".
func rightsOf(projectID *int64, membership string, u authz.User) checklistRights {
	own := membership == service.MemberOwn
	if projectID != nil {
		return checklistRights{Edit: u.CanWrite(), Link: own, Delete: u.CanWrite(), Template: u.CanWrite()}
	}
	return checklistRights{
		Edit: own || membership == service.AccessEdit, Share: own, Link: own && u.CanWrite(), Delete: own, Template: u.CanWrite(),
	}
}

// checklistRef is a checklist the user may see, with their rights.
type checklistRef struct {
	sqlc.GetChecklistWithCustomerRow
	can checklistRights
}

// loadChecklist: a checklist in a project is customer-scoped. A personal list
// (no project) is visible only to its members, the owner and the users it is
// shared with, admins included (see GLOSSARY.md "Personal list").
func (s *Server) loadChecklist(ctx context.Context, u authz.User, id int64) (checklistRef, error) {
	c, err := s.q.GetChecklistWithCustomer(ctx, id)
	if err != nil {
		return checklistRef{}, err
	}
	m, err := service.Membership(ctx, s.q, id, u.ID)
	if err != nil {
		return checklistRef{}, err
	}
	ref := checklistRef{c, rightsOf(c.ProjectID, m, u)}
	if c.ProjectID != nil {
		return ref, s.requireCustomer(ctx, u, c.CustomerID)
	}
	if m == "" {
		return ref, errNotFound()
	}
	return ref, nil
}

// require: nil if ok, else 403.
func require(ok bool) error {
	if !ok {
		return errForbidden()
	}
	return nil
}

// loadChecklistForEdit: loadChecklist plus the edit right (403 without it).
func (s *Server) loadChecklistForEdit(ctx context.Context, u authz.User, id int64) (checklistRef, error) {
	c, err := s.loadChecklist(ctx, u, id)
	if err == nil {
		err = require(c.can.Edit)
	}
	return c, err
}

func (s *Server) loadTable(ctx context.Context, u authz.User, id int64) (sqlc.GetTableWithCustomerRow, error) {
	return scoped(ctx, s, u, id, s.q.GetTableWithCustomer, func(t sqlc.GetTableWithCustomerRow) int64 { return t.CustomerID })
}

// loadItem: access through the checklist of the entry.
func (s *Server) loadItem(ctx context.Context, u authz.User, id int64) (sqlc.GetItemWithCustomerRow, checklistRef, error) {
	it, err := s.q.GetItemWithCustomer(ctx, id)
	if err != nil {
		return it, checklistRef{}, err
	}
	c, err := s.loadChecklist(ctx, u, it.ChecklistID)
	return it, c, err
}

// loadItemForEdit: loadItem plus the edit right of its checklist.
func (s *Server) loadItemForEdit(ctx context.Context, u authz.User, id int64) (sqlc.GetItemWithCustomerRow, checklistRef, error) {
	it, c, err := s.loadItem(ctx, u, id)
	if err == nil {
		err = require(c.can.Edit)
	}
	return it, c, err
}

// loadFile loads a project file; access via its project.
func (s *Server) loadFile(ctx context.Context, u authz.User, id int64) (sqlc.ProjectFile, error) {
	f, err := s.q.GetProjectFile(ctx, id)
	if err != nil {
		return f, err
	}
	_, err = s.loadProject(ctx, u, f.ProjectID)
	return f, err
}

// requireScope checks an entity named by kind ("customer", "project",
// "checklist", "table", "item", "file"); unknown kinds: 404.
func (s *Server) requireScope(ctx context.Context, u authz.User, kind string, id int64) error {
	var err error
	switch kind {
	case "customer":
		_, err = s.loadCustomer(ctx, u, id)
	case "project":
		_, err = s.loadProject(ctx, u, id)
	case "checklist":
		_, err = s.loadChecklist(ctx, u, id)
	case "table":
		_, err = s.loadTable(ctx, u, id)
	case "item":
		_, _, err = s.loadItem(ctx, u, id)
	case "file":
		_, err = s.loadFile(ctx, u, id)
	default:
		err = errNotFound()
	}
	return err
}

// ownMembership: MemberOwn if u owns the checklist, else "" (for checklists in
// a project, where shares do not count).
func ownMembership(ownerID *int64, u authz.User) string {
	if ownerID != nil && *ownerID == u.ID {
		return service.MemberOwn
	}
	return ""
}
