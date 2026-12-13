package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/seals187/projectList/internal/authz"
	"github.com/seals187/projectList/internal/db/sqlc"
	"github.com/seals187/projectList/internal/service"
)

func (s *Server) itemResponse(w http.ResponseWriter, r *http.Request, status int, id int64) error {
	row, err := s.q.GetItemFull(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, status, toItemDTO(sqlc.ListItemsByChecklistRow(row)))
	return nil
}

// validateAssignee ensures that the assignee has access to the customer.
func (s *Server) validateAssignee(ctx context.Context, v validator, assigneeID, customerID int64) error {
	user, err := s.q.GetUserByID(ctx, assigneeID)
	if err != nil {
		v["assignee_id"] = "unknown_user"
		return nil //nolint:nilerr // reported as a validation error
	}
	ok, err := authz.CanAccessCustomer(ctx, s.q, authz.User{ID: user.ID, Role: user.Role}, customerID)
	if err != nil {
		return err
	}
	if !ok {
		v["assignee_id"] = "no_customer_access"
	}
	return nil
}

type itemReq struct {
	blockReq
	AssigneeID Opt[int64]  `json:"assignee_id"`
	DueDate    Opt[string] `json:"due_date"`
	Status     Opt[string] `json:"status"` // free text, entries only
	// Position: insert before the entry at this position (0-based).
	// If missing, it is appended at the end. Only on create.
	Position Opt[int64] `json:"position"`
}

func (s *Server) createItem(w http.ResponseWriter, r *http.Request, u authz.User) error {
	checklistID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cl, err := s.loadChecklistForEdit(r.Context(), u, checklistID)
	if err != nil {
		return err
	}
	var req itemReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	b := block{Kind: kindItem}
	req.apply(&b)
	v.normalize(&b)
	p := sqlc.CreateItemParams{
		ChecklistID: checklistID, Kind: b.Kind, Title: b.Title, Description: b.Description,
		NoteColor: b.NoteColor, BgColor: b.BgColor, Indent: b.Indent, Lang: b.Lang,
	}
	if req.Status.Set && !req.Status.Null {
		p.Status = v.status(req.Status.V)
	}
	if p.Kind == kindItem {
		if req.AssigneeID.Set && !req.AssigneeID.Null {
			if err := s.validateChecklistAssignee(r.Context(), v, req.AssigneeID.V, cl); err != nil {
				return err
			}
			p.AssigneeID = &req.AssigneeID.V
		}
		if req.DueDate.Set && !req.DueDate.Null && req.DueDate.V != "" {
			d := v.date("due_date", req.DueDate.V)
			p.DueDate = &d
		}
	}
	if req.Position.Set && !req.Position.Null && req.Position.V < 0 {
		v["position"] = "invalid_value"
	}
	if err := v.err(); err != nil {
		return err
	}
	var at *int64
	if req.Position.Set && !req.Position.Null {
		at = &req.Position.V
	}
	id, err := service.InsertItem(r.Context(), s.db, p, at)
	if err != nil {
		return err
	}
	return s.itemResponse(w, r, http.StatusCreated, id)
}

func (s *Server) updateItem(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	_, cl, err := s.loadItemForEdit(r.Context(), u, id)
	if err != nil {
		return err
	}
	var req itemReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	cur, err := s.q.GetItemFull(r.Context(), id)
	if err != nil {
		return err
	}
	v := validator{}
	if req.Position.Set {
		v["position"] = "invalid_value" // order only via the sort endpoint
	}
	b := block{Kind: cur.Kind, Title: cur.Title, Description: cur.Description, NoteColor: cur.NoteColor, BgColor: cur.BgColor, Indent: cur.Indent, Lang: cur.Lang}
	req.apply(&b)
	v.normalize(&b)
	p := sqlc.UpdateItemParams{
		ID: id, Kind: b.Kind, Title: b.Title, Description: b.Description, NoteColor: b.NoteColor, BgColor: b.BgColor,
		Status: cur.Status, Indent: b.Indent, Lang: b.Lang, AssigneeID: cur.AssigneeID, DueDate: cur.DueDate,
	}
	if req.Status.Set {
		p.Status = ""
		if !req.Status.Null {
			p.Status = v.status(req.Status.V)
		}
	}
	if req.AssigneeID.Set {
		if req.AssigneeID.Null {
			p.AssigneeID = nil
		} else {
			if err := s.validateChecklistAssignee(r.Context(), v, req.AssigneeID.V, cl); err != nil {
				return err
			}
			p.AssigneeID = &req.AssigneeID.V
		}
	}
	if req.DueDate.Set {
		if req.DueDate.Null || req.DueDate.V == "" {
			p.DueDate = nil
		} else {
			d := v.date("due_date", req.DueDate.V)
			p.DueDate = &d
		}
	}
	if err := v.err(); err != nil {
		return err
	}
	if err := s.q.UpdateItem(r.Context(), p); err != nil {
		return err
	}
	return s.itemResponse(w, r, http.StatusOK, id)
}

// setItemDone sets the status idempotently (good for optimistic updates):
// {"done": true} checks off and records who/when, {"done": false} unchecks
// (service.SetItemDone).
func (s *Server) setItemDone(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	it, _, err := s.loadItemForEdit(r.Context(), u, id)
	if err != nil {
		return err
	}
	var req struct {
		Done *bool `json:"done"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if req.Done == nil {
		return errBadRequest("invalid_request")
	}
	err = s.life.SetItemDone(r.Context(), actor(u), it, *req.Done)
	if errors.Is(err, service.ErrHeadingNotCheckable) {
		return errBadRequest("heading_not_checkable")
	}
	if err != nil {
		return err
	}
	return s.itemResponse(w, r, http.StatusOK, id)
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, _, err := s.loadItemForEdit(r.Context(), u, id); err != nil {
		return err
	}
	if err := s.q.DeleteItem(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) orderItems(w http.ResponseWriter, r *http.Request, u authz.User) error {
	checklistID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.loadChecklistForEdit(r.Context(), u, checklistID); err != nil {
		return err
	}
	var req orderReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	if err := service.Reorder(r.Context(), s.db, service.ItemsOfChecklist, checklistID, req.IDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
