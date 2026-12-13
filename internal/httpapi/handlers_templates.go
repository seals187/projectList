package httpapi

import (
	"net/http"

	"github.com/seals187/projectList/internal/authz"
	"github.com/seals187/projectList/internal/db"
	"github.com/seals187/projectList/internal/db/sqlc"
	"github.com/seals187/projectList/internal/service"
)

// Templates are global: all logged-in users may read them,
// admins and members may edit them (and put them into a category).

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	ts, err := s.q.ListTemplates(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, ts)
	return nil
}

type templateItemReq struct {
	blockReq
	Position *int64 `json:"position"` // only on create: insert before this position
}

// fill validates the fields for creating a template entry.
func (it templateItemReq) fill(v validator, p *sqlc.CreateTemplateItemParams, _ string) {
	b := block{Kind: kindItem}
	it.apply(&b)
	v.normalize(&b)
	p.Kind, p.Title, p.Description, p.NoteColor, p.BgColor, p.Indent, p.Lang = b.Kind, b.Title, b.Description, b.NoteColor, b.BgColor, b.Indent, b.Lang
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	var req struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Kind        string            `json:"kind"`    // "checklist" (default) or "table" (empty workbook)
		Display     string            `json:"display"` // checklist templates: "simple" or "detailed" (default)
		Items       []templateItemReq `json:"items"`
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	name := v.text("name", req.Name, 1, 200)
	desc := v.text("description", req.Description, 0, 10000)
	display := v.display(req.Display)
	if display == "" {
		display = service.DisplayDetailed
	}
	if len(req.Items) > 1000 {
		v["items"] = "too_many"
	}
	if req.Kind == "" {
		req.Kind = service.KindChecklist
	}
	kind := v.oneOf("kind", req.Kind, service.KindChecklist, service.KindTable)
	if kind == service.KindTable && len(req.Items) > 0 {
		v["items"] = "invalid_value"
	}
	items := make([]sqlc.CreateTemplateItemParams, len(req.Items))
	for i, it := range req.Items {
		it.fill(v, &items[i], "items")
		items[i].Position = int64(i)
	}
	if err := v.err(); err != nil {
		return err
	}
	if kind == service.KindTable {
		t, err := s.q.CreateTableTemplate(r.Context(), sqlc.CreateTableTemplateParams{Name: name, Description: desc, SheetData: service.EmptyWorkbook})
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, t)
		return nil
	}
	var t sqlc.ChecklistTemplate
	err := db.WithTx(r.Context(), s.db, func(q *sqlc.Queries) error {
		var err error
		if t, err = q.CreateTemplate(r.Context(), sqlc.CreateTemplateParams{Name: name, Description: desc}); err != nil {
			return err
		}
		if err := q.SetTemplateDisplay(r.Context(), sqlc.SetTemplateDisplayParams{Display: display, ID: t.ID}); err != nil {
			return err
		}
		t.Display = display
		for _, it := range items {
			it.TemplateID = t.ID
			if _, err := q.CreateTemplateItem(r.Context(), it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, t)
	return nil
}

func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	t, err := s.q.GetTemplate(r.Context(), id)
	if err != nil {
		return err
	}
	items, err := s.q.ListTemplateItems(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"template": t, "items": items})
	return nil
}

func (s *Server) updateTemplate(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req struct {
		Name        *string    `json:"name"`
		Description *string    `json:"description"`
		CategoryID  Opt[int64] `json:"category_id"`
		Display     *string    `json:"display"` // checklist templates only
	}
	if err := decode(w, r, &req); err != nil {
		return err
	}
	t, err := s.q.GetTemplate(r.Context(), id)
	if err != nil {
		return err
	}
	v := validator{}
	var display string
	if req.Display != nil {
		display = v.oneOf("display", *req.Display, displays...)
		if t.Kind == service.KindTable {
			v["display"] = "invalid_value"
		}
	}
	p := sqlc.UpdateTemplateParams{ID: id, Name: t.Name, Description: t.Description, CategoryID: t.CategoryID}
	if req.CategoryID.Set {
		p.CategoryID = nil
		if !req.CategoryID.Null {
			cid := req.CategoryID.V
			if _, err := s.q.GetTemplateCategory(r.Context(), cid); err != nil {
				v["category_id"] = "invalid_value"
			}
			p.CategoryID = &cid
		}
	}
	if req.Name != nil {
		p.Name = v.text("name", *req.Name, 1, 200)
	}
	if req.Description != nil {
		p.Description = v.text("description", *req.Description, 0, 10000)
	}
	if err := v.err(); err != nil {
		return err
	}
	err = db.WithTx(r.Context(), s.db, func(q *sqlc.Queries) error {
		var err error
		if t, err = q.UpdateTemplate(r.Context(), p); err != nil {
			return err
		}
		if req.Display != nil {
			if err := q.SetTemplateDisplay(r.Context(), sqlc.SetTemplateDisplayParams{Display: display, ID: id}); err != nil {
				return err
			}
			t.Display = display
		}
		return nil
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.q.GetTemplate(r.Context(), id); err != nil {
		return err
	}
	// Existing checklists are kept (template_id → NULL).
	if err := s.q.DeleteTemplate(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) createTemplateItem(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	templateID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if tmpl, err := s.q.GetTemplate(r.Context(), templateID); err != nil {
		return err
	} else if tmpl.Kind != service.KindChecklist {
		return service.ErrTemplateKind // table templates have a workbook, no items
	}
	var req templateItemReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	v := validator{}
	p := sqlc.CreateTemplateItemParams{TemplateID: templateID}
	req.fill(v, &p, "title")
	if req.Position != nil && *req.Position < 0 {
		v["position"] = "invalid_value"
	}
	if err := v.err(); err != nil {
		return err
	}
	it, err := service.InsertTemplateItem(r.Context(), s.db, p, req.Position)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, it)
	return nil
}

func (s *Server) updateTemplateItem(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req templateItemReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	it, err := s.q.GetTemplateItem(r.Context(), id)
	if err != nil {
		return err
	}
	v := validator{}
	if req.Position != nil {
		v["position"] = "invalid_value"
	}
	b := block{Kind: it.Kind, Title: it.Title, Description: it.Description, NoteColor: it.NoteColor, BgColor: it.BgColor, Indent: it.Indent, Lang: it.Lang}
	req.apply(&b)
	v.normalize(&b)
	p := sqlc.UpdateTemplateItemParams{
		ID: id, Kind: b.Kind, Title: b.Title, Description: b.Description, NoteColor: b.NoteColor, BgColor: b.BgColor, Indent: b.Indent, Lang: b.Lang,
	}
	if err := v.err(); err != nil {
		return err
	}
	it, err = s.q.UpdateTemplateItem(r.Context(), p)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, it)
	return nil
}

func (s *Server) deleteTemplateItem(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := s.q.GetTemplateItem(r.Context(), id); err != nil {
		return err
	}
	if err := s.q.DeleteTemplateItem(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) orderTemplateItems(w http.ResponseWriter, r *http.Request, _ authz.User) error {
	templateID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req orderReq
	if err := decode(w, r, &req); err != nil {
		return err
	}
	if err := req.validate(); err != nil {
		return err
	}
	if err := service.Reorder(r.Context(), s.db, service.ItemsOfTemplate, templateID, req.IDs); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
