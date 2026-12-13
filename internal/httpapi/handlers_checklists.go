package httpapi

import (
	"context"
	"net/http"

	"github.com/seals187/projectList/internal/authz"
	"github.com/seals187/projectList/internal/db/sqlc"
	"github.com/seals187/projectList/internal/service"
)

// Displays of a checklist (see GLOSSARY.md "Display").
var displays = []string{service.DisplaySimple, service.DisplayDetailed}

func checklistFromRow(c sqlc.GetChecklistWithCustomerRow) sqlc.Checklist {
	return sqlc.Checklist{
		ID: c.ID, ProjectID: c.ProjectID, OwnerID: c.OwnerID, Title: c.Title, TemplateID: c.TemplateID, Position: c.Position,
		AssigneeID: c.AssigneeID, Display: c.Display, UpdatedAt: c.UpdatedAt,
	}
}

func (s *Server) checklistDTO(ctx context.Context, c sqlc.Checklist) (checklistDTO, error) {
	rows, err := s.q.ListItemsByChecklist(ctx, c.ID)
	if err != nil {
		return checklistDTO{}, err
	}
	items := make([]itemDTO, len(rows))
	for i, row := range rows {
		items[i] = toItemDTO(row)
	}
	return toChecklistDTO(c, items), nil
}

func (s *Server) listChecklists(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.loadProject(r.Context(), u, id); err != nil {
		return err
	}
	cls, err := s.q.ListChecklistsByProject(r.Context(), &id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, cls)
	return nil
}

func (s *Server) createChecklist(w http.ResponseWriter, r *http.Request, u authz.User) error {
	projectID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.loadProject(r.Context(), u, projectID); err != nil {
		return err
	}
	var req struct {
		Title   string `json:"title"`
		Display string `json:"display"` // "" = service.DefaultDisplay
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	title := v.text("title", req.Title, 1, 200)
	display := v.display(req.Display)
	if err := v.err(); err != nil {
		return err
	}
	cl, err := s.life.CreateChecklist(r.Context(), actor(u), service.NewChecklist{ProjectID: &projectID, Title: title, Display: display})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, toChecklistDTO(cl, nil))
	return nil
}

// display validates a display; "" stays "" (the default of service.DefaultDisplay).
func (v validator) display(s string) string {
	if s == "" {
		return ""
	}
	return v.oneOf("display", s, displays...)
}

func (s *Server) orderChecklists(w http.ResponseWriter, r *http.Request, u authz.User) error {
	projectID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.loadProject(r.Context(), u, projectID); err != nil {
		return err
	}
	var req orderReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	if err := service.Reorder(r.Context(), s.db, service.ChecklistsOfProject, projectID, req.IDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// validateChecklistAssignee: the assignee must be assignable in the checklist
// (service.Assignable).
func (s *Server) validateChecklistAssignee(ctx context.Context, v validator, assigneeID int64, c checklistRef) error {
	ok, err := service.IsAssignable(ctx, s.q, c.GetChecklistWithCustomerRow, assigneeID)
	if err != nil || ok {
		return err
	}
	switch {
	case c.ProjectID == nil:
		v["assignee_id"] = "no_list_access"
	case !s.userExists(ctx, assigneeID):
		v["assignee_id"] = "unknown_user"
	default:
		v["assignee_id"] = "no_customer_access"
	}
	return nil
}

func (s *Server) userExists(ctx context.Context, id int64) bool {
	_, err := s.q.GetUserByID(ctx, id)
	return err == nil
}

type idName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type projectRef struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// checklistDetail is the answer of GET /api/checklists/{id}.
type checklistDetail struct {
	Checklist checklistDTO                  `json:"checklist"`
	Project   *projectRef                   `json:"project"`
	Customer  *idName                       `json:"customer"`
	Assignees []service.Assignee            `json:"assignees"` // service.Assignable
	Owner     *idName                       `json:"owner"`
	Shares    []sqlc.ListChecklistSharesRow `json:"shares"` // users a personal list is shared with
	Can       checklistRights               `json:"can"`
}

func (s *Server) getChecklist(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	c, err := s.loadChecklist(r.Context(), u, id)
	if err != nil {
		return err
	}
	dto, err := s.checklistDTO(r.Context(), checklistFromRow(c.GetChecklistWithCustomerRow))
	if err != nil {
		return err
	}
	if c.AssigneeName != "" {
		dto.AssigneeName = &c.AssigneeName
	}
	out := checklistDetail{Checklist: dto, Can: c.can}
	if out.Assignees, err = service.Assignable(r.Context(), s.q, c.GetChecklistWithCustomerRow); err != nil {
		return err
	}
	if out.Shares, err = s.q.ListChecklistShares(r.Context(), id); err != nil {
		return err
	}
	if c.OwnerID != nil {
		out.Owner = &idName{ID: *c.OwnerID, Name: c.OwnerName}
	}
	if c.ProjectID != nil {
		p, err := s.q.GetProject(r.Context(), *c.ProjectID)
		if err != nil {
			return err
		}
		customer, err := s.q.GetCustomer(r.Context(), c.CustomerID)
		if err != nil {
			return err
		}
		out.Project = &projectRef{ID: p.ID, Name: p.Name, Status: p.Status}
		out.Customer = &idName{ID: customer.ID, Name: customer.Name}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) updateChecklist(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cur, err := s.loadChecklistForEdit(r.Context(), u, id)
	if err != nil {
		return err
	}
	// Partial update: change only fields that are set; assignee_id null removes the assignment.
	var req struct {
		Title      Opt[string] `json:"title"`
		AssigneeID Opt[int64]  `json:"assignee_id"`
		Display    Opt[string] `json:"display"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	var ch service.ChecklistChange
	if req.Title.Set {
		t := v.text("title", req.Title.V, 1, 200)
		ch.Title = &t
	}
	if req.Display.Set {
		d := v.oneOf("display", req.Display.V, displays...)
		ch.Display = &d
	}
	if req.AssigneeID.Set {
		if req.AssigneeID.Null {
			ch.ClearAssignee = true
		} else {
			if err := s.validateChecklistAssignee(r.Context(), v, req.AssigneeID.V, cur); err != nil {
				return err
			}
			ch.Assignee = &req.AssigneeID.V
		}
	}
	if err := v.err(); err != nil {
		return err
	}
	if err := s.life.UpdateChecklist(r.Context(), id, ch); err != nil {
		return err
	}
	return s.writeChecklistHead(w, r, id)
}

// checklistHead is a checklist without its entries (answer of changes to it).
type checklistHead struct {
	ID           int64   `json:"id"`
	ProjectID    *int64  `json:"project_id"`
	OwnerID      *int64  `json:"owner_id"`
	Title        string  `json:"title"`
	Display      string  `json:"display"`
	TemplateID   *int64  `json:"template_id"`
	Position     int64   `json:"position"`
	AssigneeID   *int64  `json:"assignee_id"`
	AssigneeName *string `json:"assignee_name"`
	UpdatedAt    string  `json:"updated_at"`
}

// writeChecklistHead answers with the checklist without its entries.
func (s *Server) writeChecklistHead(w http.ResponseWriter, r *http.Request, id int64) error {
	c, err := s.q.GetChecklistWithCustomer(r.Context(), id)
	if err != nil {
		return err
	}
	h := checklistHead{
		ID: c.ID, ProjectID: c.ProjectID, OwnerID: c.OwnerID, Title: c.Title, Display: c.Display,
		TemplateID: c.TemplateID, Position: c.Position, AssigneeID: c.AssigneeID, UpdatedAt: c.UpdatedAt,
	}
	if c.AssigneeName != "" {
		h.AssigneeName = &c.AssigneeName
	}
	writeJSON(w, http.StatusOK, h)
	return nil
}

func (s *Server) deleteChecklist(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cl, err := s.loadChecklist(r.Context(), u, id)
	if err != nil {
		return err
	}
	if err := require(cl.can.Delete); err != nil {
		return err
	}
	if err := s.life.DeleteChecklist(r.Context(), actor(u), cl.GetChecklistWithCustomerRow); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) saveChecklistAsTemplate(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cl, err := s.loadChecklist(r.Context(), u, id)
	if err != nil {
		return err
	}
	if err := require(cl.can.Template); err != nil {
		return err
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	name := v.text("name", req.Name, 1, 200)
	desc := v.text("description", req.Description, 0, 10000)
	if err := v.err(); err != nil {
		return err
	}
	t, err := service.SaveChecklistAsTemplate(r.Context(), s.db, id, name, desc)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, t)
	return nil
}
