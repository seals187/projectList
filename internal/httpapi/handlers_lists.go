package httpapi

import (
	"net/http"

	"github.com/seals187/projectList/internal/authz"
	"github.com/seals187/projectList/internal/db/sqlc"
	"github.com/seals187/projectList/internal/service"
)

// Personal lists (see GLOSSARY.md): checklists without a project that belong
// to their owner and can be shared with other users or linked to a project.

// listEntry is one row of the "Lists" page and the sidebar section.
// ProjectID null: a personal list.
type listEntry struct {
	ID          int64           `json:"id"`
	Title       string          `json:"title"`
	Display     string          `json:"display"`
	ProjectID   *int64          `json:"project_id"`
	ProjectName string          `json:"project_name"`
	CustomerID  int64           `json:"customer_id"`
	OwnerID     *int64          `json:"owner_id"`
	OwnerName   string          `json:"owner_name"`
	Shared      bool            `json:"shared"`
	Can         checklistRights `json:"can"` // what the user may do with it (rightsOf)
	UpdatedAt   string          `json:"updated_at"`
	Total       int64           `json:"total"`
	Done        int64           `json:"done"`
}

func toListEntries(rows []sqlc.ListListsRow, u authz.User) []listEntry {
	out := make([]listEntry, len(rows))
	for i, r := range rows {
		out[i] = listEntry{
			ID: r.ID, Title: r.Title, Display: r.Display, ProjectID: r.ProjectID, ProjectName: r.ProjectName,
			CustomerID: r.CustomerID, OwnerID: r.OwnerID, OwnerName: r.OwnerName, Shared: r.Shared != 0,
			UpdatedAt: r.UpdatedAt, Total: r.Total, Done: r.Done,
			Can: rightsOf(r.ProjectID, r.Membership, u),
		}
	}
	return out
}

// POST /api/lists {title, display, template_id, values}: a personal list of the
// user, empty (display "" = service.DefaultDisplay) or from a checklist
// template (its display). Answers with its entry of the "Lists". Every
// signed-in user may create personal lists, viewers included.
func (s *Server) createList(w http.ResponseWriter, r *http.Request, u authz.User) error {
	var req struct {
		Title      string            `json:"title"`
		Display    string            `json:"display"`
		TemplateID int64             `json:"template_id"`
		Values     map[string]string `json:"values"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	var cl sqlc.Checklist
	if req.TemplateID != 0 {
		title := v.text("title", req.Title, 0, 200)
		if err := v.err(); err != nil {
			return err
		}
		if len(req.Values) > 100 {
			return errBadRequest("too_many_values")
		}
		inst, err := s.life.Instantiate(r.Context(), actor(u), service.InstantiateReq{
			TemplateID: req.TemplateID, Kind: service.KindChecklist, Title: title, Values: req.Values,
		})
		if err != nil {
			return err
		}
		cl = *inst.Checklist
	} else {
		title := v.text("title", req.Title, 1, 200)
		display := v.display(req.Display)
		if err := v.err(); err != nil {
			return err
		}
		var err error
		if cl, err = s.life.CreateChecklist(r.Context(), actor(u), service.NewChecklist{Title: title, Display: display}); err != nil {
			return err
		}
	}
	prog, err := s.q.ChecklistProgress(r.Context(), cl.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, listEntry{
		ID: cl.ID, Title: cl.Title, Display: cl.Display, OwnerID: cl.OwnerID, OwnerName: u.Name,
		Can: rightsOf(nil, service.MemberOwn, u), UpdatedAt: cl.UpdatedAt, Total: prog.Total, Done: prog.Done,
	})
	return nil
}

// PUT /api/checklists/{id}/project {project_id}: the owner links their list to a
// project (it moves to the end of the project's checklists) or, with null,
// makes it a personal list again (service.LinkChecklist). Linking needs the
// write role and access to the project. Checklists made in a project have no
// owner and stay there.
func (s *Server) linkChecklist(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cl, err := s.loadChecklist(r.Context(), u, id)
	if err != nil {
		return err
	}
	if err := require(cl.can.Link); err != nil {
		return err
	}
	var req struct {
		ProjectID Opt[int64] `json:"project_id"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if !req.ProjectID.Set {
		return errBadRequest("invalid_request")
	}
	var target *int64
	if !req.ProjectID.Null {
		if err := require(u.CanWrite()); err != nil {
			return err
		}
		if _, err := s.loadProject(r.Context(), u, req.ProjectID.V); err != nil {
			return err
		}
		target = &req.ProjectID.V
	}
	if err := s.life.LinkChecklist(r.Context(), actor(u), cl.GetChecklistWithCustomerRow, target); err != nil {
		return err
	}
	return s.writeChecklistHead(w, r, id)
}

// PUT /api/checklists/{id}/shares {shares: [{user_id, access}]}: the owner
// shares their list with these users, each with an access ('view' or 'edit',
// default 'edit'); replaces the previous selection, the owner is ignored
// (service.ShareChecklist).
func (s *Server) setChecklistShares(w http.ResponseWriter, r *http.Request, u authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	cl, err := s.loadChecklist(r.Context(), u, id)
	if err != nil {
		return err
	}
	if err := require(cl.can.Share); err != nil {
		return err
	}
	var req struct {
		Shares []struct {
			UserID int64  `json:"user_id"`
			Access string `json:"access"`
		} `json:"shares"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if len(req.Shares) > 200 {
		return errBadRequest("too_many")
	}
	v := validator{}
	next := map[int64]string{}
	for _, sh := range req.Shares {
		if sh.UserID == u.ID {
			continue
		}
		a := sh.Access
		if a == "" {
			a = service.AccessEdit
		}
		next[sh.UserID] = v.oneOf("access", a, service.Accesses...)
	}
	if err := v.err(); err != nil {
		return err
	}
	if err := s.life.ShareChecklist(r.Context(), id, next); err != nil {
		return err // unknown user: reference_missing
	}
	shares, err := s.q.ListChecklistShares(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, shares)
	return nil
}

// GET /api/users/directory: id and name of all users (to share a list with).
func (s *Server) userDirectory(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	users, err := s.q.ListUserDirectory(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, users)
	return nil
}

// GET /api/users/{id}/lists: how many personal lists (and of those shared) a
// user owns; shown before the user is deleted.
func (s *Server) userListsSummary(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.q.GetUserByID(r.Context(), id); err != nil {
		return err
	}
	c, err := s.q.CountPersonalLists(r.Context(), &id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}
