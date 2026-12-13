package httpapi_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/seals187/projectList/internal/db/sqlc"
)

func (c *client) meID() int64 {
	c.e.t.Helper()
	var me struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if st := c.do("GET", "/api/auth/me", nil, &me); st != 200 {
		c.e.t.Fatalf("me: %d", st)
	}
	return me.User.ID
}

type listResp struct {
	ID        int64  `json:"id"`
	ProjectID *int64 `json:"project_id"`
	OwnerID   *int64 `json:"owner_id"`
	Display   string `json:"display"`
}

func (c *client) listIDs() map[int64]bool {
	c.e.t.Helper()
	var sb struct {
		Lists []struct {
			ID int64 `json:"id"`
		} `json:"lists"`
	}
	if st := c.do("GET", "/api/sidebar", nil, &sb); st != 200 {
		c.e.t.Fatalf("sidebar: %d", st)
	}
	out := map[int64]bool{}
	for _, l := range sb.Lists {
		out[l.ID] = true
	}
	return out
}

// A personal list is visible only to its owner and the users it is shared
// with, admins included. Shared users edit entries; only the owner deletes,
// shares and links. Every role may own personal lists.
func TestPersonalListAccess(t *testing.T) {
	e := newEnv(t)
	owner := e.user("viewer@example.com", "viewer")
	admin := e.user("admin@example.com", "admin")
	mate := e.user("mate@example.com", "member")
	mateID := mate.meID()
	adminID := admin.meID()

	var l listResp
	expect(t, "viewer creates personal list", owner.do("POST", "/api/lists", map[string]any{"title": "Einkauf"}, &l), 201)
	if l.ProjectID != nil || l.OwnerID == nil || l.Display != "simple" {
		t.Fatalf("new list: %+v", l)
	}
	path := fmt.Sprintf("/api/checklists/%d", l.ID)
	var it idResp
	expect(t, "owner adds entry", owner.do("POST", path+"/items", map[string]any{"title": "Milch"}, &it), 201)
	expect(t, "owner checks entry", owner.do("POST", fmt.Sprintf("/api/items/%d/done", it.ID), map[string]any{"done": true}, nil), 200)
	expect(t, "owner switches display", owner.do("PATCH", path, map[string]any{"display": "detailed"}, nil), 200)
	expect(t, "invalid display", owner.do("PATCH", path, map[string]any{"display": "table"}, nil), 400)

	expect(t, "admin does not see personal list", admin.do("GET", path, nil, nil), 404)
	expect(t, "other user does not see it", mate.do("GET", path, nil, nil), 404)
	expect(t, "other user cannot add", mate.do("POST", path+"/items", map[string]any{"title": "x"}, nil), 404)
	expect(t, "admin cannot favorite it", admin.do("PUT", fmt.Sprintf("/api/favorites/checklist/%d", l.ID), nil, nil), 404)
	if admin.listIDs()[l.ID] {
		t.Fatal("personal list in the admin's lists")
	}

	expect(t, "owner shares with mate", owner.do("PUT", path+"/shares", shareWith(mateID), nil), 200)
	expect(t, "mate sees shared list", mate.do("GET", path, nil, nil), 200)
	if !mate.listIDs()[l.ID] || !owner.listIDs()[l.ID] {
		t.Fatal("shared list missing in the lists of owner or mate")
	}
	var it2 idResp
	expect(t, "mate adds entry", mate.do("POST", path+"/items", map[string]any{"title": "Brot", "assignee_id": mateID}, &it2), 201)
	expect(t, "mate edits entry", mate.do("PATCH", fmt.Sprintf("/api/items/%d", it2.ID), map[string]any{"description": "Vollkorn"}, nil), 200)
	var bad struct {
		Fields map[string]string `json:"fields"`
	}
	expect(t, "assignee without access", mate.do("PATCH", fmt.Sprintf("/api/items/%d", it2.ID), map[string]any{"assignee_id": adminID}, &bad), 400)
	if bad.Fields["assignee_id"] != "no_list_access" {
		t.Fatalf("assignee error: %v", bad.Fields)
	}
	expect(t, "mate cannot delete", mate.do("DELETE", path, nil, nil), 403)
	expect(t, "mate cannot share", mate.do("PUT", path+"/shares", shareWith(), nil), 403)
	expect(t, "mate cannot link", mate.do("PUT", path+"/project", map[string]any{"project_id": nil}, nil), 403)

	var tasks []struct {
		ID        int64 `json:"id"`
		ProjectID int64 `json:"project_id"`
	}
	expect(t, "mate's tasks", mate.do("GET", "/api/my-tasks", nil, &tasks), 200)
	if len(tasks) != 1 || tasks[0].ID != it2.ID || tasks[0].ProjectID != 0 {
		t.Fatalf("tasks from shared list: %+v", tasks)
	}
	var found struct {
		Checklists []struct {
			ID int64 `json:"id"`
		} `json:"checklists"`
	}
	expect(t, "mate searches", mate.do("GET", "/api/search?q=einkauf", nil, &found), 200)
	if len(found.Checklists) != 1 || found.Checklists[0].ID != l.ID {
		t.Fatalf("search: %+v", found)
	}
	expect(t, "admin searches", admin.do("GET", "/api/search?q=einkauf", nil, &found), 200)
	if len(found.Checklists) != 0 {
		t.Fatal("admin finds a personal list of someone else")
	}

	expect(t, "owner unshares", owner.do("PUT", path+"/shares", shareWith(), nil), 200)
	expect(t, "mate lost access", mate.do("GET", path, nil, nil), 404)
	expect(t, "mate's tasks after unshare", mate.do("GET", "/api/my-tasks", nil, &tasks), 200)
	if len(tasks) != 0 {
		t.Fatalf("task of an unshared list still listed: %+v", tasks)
	}
	expect(t, "owner deletes", owner.do("DELETE", path, nil, nil), 204)
}

// The owner links a personal list to a project: it becomes customer-scoped
// (project rules, activity log) and can be made personal again.
func TestLinkPersonalList(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c, _ := e.q.CreateCustomer(ctx, sqlc.CreateCustomerParams{Name: "Kunde"})
	p, _ := e.q.CreateProject(ctx, sqlc.CreateProjectParams{CustomerID: c.ID, Name: "P", Status: "active"})
	other, _ := e.q.CreateCustomer(ctx, sqlc.CreateCustomerParams{Name: "Fremd"})
	op, _ := e.q.CreateProject(ctx, sqlc.CreateProjectParams{CustomerID: other.ID, Name: "Q", Status: "active"})
	owner := e.user("m@example.com", "member", c.ID)
	colleague := e.user("k@example.com", "member", c.ID)
	viewer := e.user("v@example.com", "viewer", c.ID)

	var l listResp
	expect(t, "create", owner.do("POST", "/api/lists", map[string]any{"title": "Go-Live"}, &l), 201)
	path := fmt.Sprintf("/api/checklists/%d", l.ID)
	expect(t, "link to project without access", owner.do("PUT", path+"/project", map[string]any{"project_id": op.ID}, nil), 404)
	expect(t, "link", owner.do("PUT", path+"/project", map[string]any{"project_id": p.ID}, &l), 200)
	if l.ProjectID == nil || *l.ProjectID != p.ID {
		t.Fatalf("linked list: %+v", l)
	}
	expect(t, "colleague sees linked list", colleague.do("GET", path, nil, nil), 200)
	expect(t, "colleague edits linked list", colleague.do("POST", path+"/items", map[string]any{"title": "x"}, nil), 201)
	expect(t, "viewer reads linked list", viewer.do("GET", path, nil, nil), 200)
	expect(t, "viewer cannot edit linked list", viewer.do("POST", path+"/items", map[string]any{"title": "x"}, nil), 403)
	expect(t, "colleague cannot unlink", colleague.do("PUT", path+"/project", map[string]any{"project_id": nil}, nil), 403)

	var act []struct {
		Kind string `json:"kind"`
	}
	expect(t, "activity", owner.do("GET", fmt.Sprintf("/api/projects/%d/activity", p.ID), nil, &act), 200)
	if len(act) == 0 || act[0].Kind != "checklist_created" {
		t.Fatalf("activity after link: %+v", act)
	}

	expect(t, "unlink", owner.do("PUT", path+"/project", map[string]any{"project_id": nil}, &l), 200)
	if l.ProjectID != nil {
		t.Fatal("still linked")
	}
	expect(t, "colleague lost access", colleague.do("GET", path, nil, nil), 404)

	var vl listResp
	expect(t, "viewer creates own list", viewer.do("POST", "/api/lists", map[string]any{"title": "Notizen"}, &vl), 201)
	expect(t, "viewer cannot link", viewer.do("PUT", fmt.Sprintf("/api/checklists/%d/project", vl.ID), map[string]any{"project_id": p.ID}, nil), 403)

	// checklists made in a project have no owner and cannot be detached
	var pc listResp
	expect(t, "project checklist", owner.do("POST", fmt.Sprintf("/api/projects/%d/checklists", p.ID), map[string]any{"title": "Fix", "display": "simple"}, &pc), 201)
	if pc.Display != "simple" {
		t.Fatalf("display of project checklist: %q", pc.Display)
	}
	expect(t, "unlink project checklist", owner.do("PUT", fmt.Sprintf("/api/checklists/%d/project", pc.ID), map[string]any{"project_id": nil}, nil), 403)
}

// Deleting a user deletes their personal lists or hands them over.
func TestDeleteUserPersonalLists(t *testing.T) {
	e := newEnv(t)
	admin := e.user("admin@example.com", "admin")
	gone := e.user("gone@example.com", "member")
	heir := e.user("heir@example.com", "member")
	gone2 := e.user("gone2@example.com", "member")
	goneID, heirID, gone2ID := gone.meID(), heir.meID(), gone2.meID()

	var a, b listResp
	gone.do("POST", "/api/lists", map[string]any{"title": "A"}, &a)
	gone.do("POST", "/api/lists", map[string]any{"title": "B"}, &b)
	expect(t, "share with heir", gone.do("PUT", fmt.Sprintf("/api/checklists/%d/shares", a.ID), shareWith(heirID), nil), 200)

	var sum struct {
		Total  int `json:"total"`
		Shared int `json:"shared"`
	}
	expect(t, "summary", admin.do("GET", fmt.Sprintf("/api/users/%d/lists", goneID), nil, &sum), 200)
	if sum.Total != 2 || sum.Shared != 1 {
		t.Fatalf("summary: %+v", sum)
	}
	expect(t, "transfer to self rejected", admin.do("DELETE", fmt.Sprintf("/api/users/%d?transfer_to=%d", goneID, goneID), nil, nil), 400)
	expect(t, "delete with transfer", admin.do("DELETE", fmt.Sprintf("/api/users/%d?transfer_to=%d", goneID, heirID), nil, nil), 204)
	var got struct {
		Can struct {
			Share bool `json:"share"`
			Link  bool `json:"link"`
		} `json:"can"`
		Shares []struct {
			ID int64 `json:"id"`
		} `json:"shares"`
	}
	expect(t, "heir owns A", heir.do("GET", fmt.Sprintf("/api/checklists/%d", a.ID), nil, &got), 200)
	if !got.Can.Share || !got.Can.Link || len(got.Shares) != 0 {
		t.Fatalf("handed over list: %+v", got)
	}
	expect(t, "heir owns B", heir.do("GET", fmt.Sprintf("/api/checklists/%d", b.ID), nil, nil), 200)

	var c listResp
	gone2.do("POST", "/api/lists", map[string]any{"title": "C"}, &c)
	expect(t, "delete without transfer", admin.do("DELETE", fmt.Sprintf("/api/users/%d", gone2ID), nil, nil), 204)
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM checklists WHERE id = ?`, c.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("list of deleted user kept: %d %v", n, err)
	}
}

// A template carries the display of the checklists made from it, also when a
// personal list is made from it.
func TestTemplateDisplay(t *testing.T) {
	e := newEnv(t)
	u := e.user("m@example.com", "member")
	var tpl struct {
		ID      int64  `json:"id"`
		Display string `json:"display"`
	}
	expect(t, "create simple template", u.do("POST", "/api/templates", map[string]any{
		"name": "Einkauf", "display": "simple", "items": []map[string]any{{"title": "Milch"}},
	}, &tpl), 201)
	if tpl.Display != "simple" {
		t.Fatalf("template display: %q", tpl.Display)
	}
	var l struct {
		listResp
		Total int `json:"total"`
	}
	expect(t, "personal list from template", u.do("POST", "/api/lists", map[string]any{"template_id": tpl.ID}, &l), 201)
	if l.Display != "simple" || l.ProjectID != nil || l.Total != 1 {
		t.Fatalf("list from template: %+v", l)
	}
	expect(t, "switch template display", u.do("PATCH", fmt.Sprintf("/api/templates/%d", tpl.ID), map[string]any{"display": "detailed"}, &tpl), 200)
	if tpl.Display != "detailed" {
		t.Fatalf("display after patch: %q", tpl.Display)
	}
	var saved struct {
		Display string `json:"display"`
	}
	expect(t, "save list as template", u.do("POST", fmt.Sprintf("/api/checklists/%d/save-as-template", l.ID), map[string]any{"name": "Kopie"}, &saved), 201)
	if saved.Display != "simple" {
		t.Fatalf("saved template display: %q", saved.Display)
	}
}

// shareWith: the body of PUT …/shares for these users, each with the access
// 'edit' (the default); shareAs sets the access per user.
func shareWith(ids ...int64) map[string]any {
	out := map[int64]string{}
	for _, id := range ids {
		out[id] = ""
	}
	return shareAs(out)
}

func shareAs(access map[int64]string) map[string]any {
	shares := []map[string]any{}
	for id, a := range access {
		shares = append(shares, map[string]any{"user_id": id, "access": a})
	}
	return map[string]any{"shares": shares}
}

// The access of a share: 'view' reads only (no entry, title, display or
// check-off changes; not assignable), 'edit' changes like the owner, whatever
// the role. Losing 'edit' removes the user's assignments in the list.
func TestShareAccess(t *testing.T) {
	e := newEnv(t)
	owner := e.user("owner@example.com", "member")
	editor := e.user("editor@example.com", "viewer") // role viewer, access edit
	reader := e.user("reader@example.com", "member") // role member, access view
	editorID, readerID := editor.meID(), reader.meID()

	var l listResp
	expect(t, "create", owner.do("POST", "/api/lists", map[string]any{"title": "Umzug"}, &l), 201)
	path := fmt.Sprintf("/api/checklists/%d", l.ID)
	var it idResp
	expect(t, "entry", owner.do("POST", path+"/items", map[string]any{"title": "Kisten"}, &it), 201)
	item := fmt.Sprintf("/api/items/%d", it.ID)

	expect(t, "invalid access", owner.do("PUT", path+"/shares", shareAs(map[int64]string{readerID: "admin"}), nil), 400)
	var shares []struct {
		ID     int64  `json:"id"`
		Access string `json:"access"`
	}
	expect(t, "share", owner.do("PUT", path+"/shares", shareAs(map[int64]string{editorID: "", readerID: "view"}), &shares), 200)
	got := map[int64]string{}
	for _, s := range shares {
		got[s.ID] = s.Access
	}
	if got[editorID] != "edit" || got[readerID] != "view" {
		t.Fatalf("shares: %+v", shares)
	}

	var detail struct {
		Can struct {
			Edit bool `json:"edit"`
		} `json:"can"`
		Assignees []struct {
			ID int64 `json:"id"`
		} `json:"assignees"`
	}
	expect(t, "reader reads", reader.do("GET", path, nil, &detail), 200)
	if detail.Can.Edit {
		t.Fatal("reader may edit")
	}
	for _, a := range detail.Assignees {
		if a.ID == readerID {
			t.Fatal("reader offered as assignee")
		}
	}
	expect(t, "reader cannot add", reader.do("POST", path+"/items", map[string]any{"title": "x"}, nil), 403)
	expect(t, "reader cannot edit entry", reader.do("PATCH", item, map[string]any{"title": "x"}, nil), 403)
	expect(t, "reader cannot check off", reader.do("POST", item+"/done", map[string]any{"done": true}, nil), 403)
	expect(t, "reader cannot delete entry", reader.do("DELETE", item, nil, nil), 403)
	expect(t, "reader cannot rename", reader.do("PATCH", path, map[string]any{"title": "x"}, nil), 403)
	expect(t, "reader cannot reorder", reader.do("PUT", path+"/items/order", map[string]any{"ids": []int64{it.ID}}, nil), 403)
	expect(t, "reader cannot be assigned", owner.do("PATCH", item, map[string]any{"assignee_id": readerID}, nil), 400)

	expect(t, "editor (role viewer) reads", editor.do("GET", path, nil, &detail), 200)
	if !detail.Can.Edit {
		t.Fatal("editor may not edit")
	}
	expect(t, "editor checks off", editor.do("POST", item+"/done", map[string]any{"done": true}, nil), 200)
	expect(t, "editor assigns self", editor.do("PATCH", item, map[string]any{"assignee_id": editorID}, nil), 200)

	canEdit := func(c *client) bool {
		t.Helper()
		var sb struct {
			Lists []struct {
				ID  int64 `json:"id"`
				Can struct {
					Edit bool `json:"edit"`
				} `json:"can"`
			} `json:"lists"`
		}
		expect(t, "sidebar", c.do("GET", "/api/sidebar", nil, &sb), 200)
		for _, x := range sb.Lists {
			if x.ID == l.ID {
				return x.Can.Edit
			}
		}
		t.Fatal("list missing in the lists")
		return false
	}
	if !canEdit(owner) || !canEdit(editor) || canEdit(reader) {
		t.Fatal("can.edit of the lists entries")
	}

	expect(t, "downgrade editor", owner.do("PUT", path+"/shares", shareAs(map[int64]string{editorID: "view", readerID: "view"}), nil), 200)
	var after struct {
		Checklist struct {
			Items []struct {
				AssigneeID *int64 `json:"assignee_id"`
			} `json:"items"`
		} `json:"checklist"`
	}
	expect(t, "entry after downgrade", owner.do("GET", path, nil, &after), 200)
	if len(after.Checklist.Items) != 1 || after.Checklist.Items[0].AssigneeID != nil {
		t.Fatalf("assignment kept after downgrade: %+v", after.Checklist.Items)
	}
	expect(t, "downgraded editor cannot edit", editor.do("PATCH", item, map[string]any{"title": "x"}, nil), 403)
}

// Linking and unlinking change who may be assigned: whoever may no longer be
// assigned is unassigned from the list and its entries.
func TestLinkReconcilesAssignees(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c, _ := e.q.CreateCustomer(ctx, sqlc.CreateCustomerParams{Name: "Kunde"})
	p, _ := e.q.CreateProject(ctx, sqlc.CreateProjectParams{CustomerID: c.ID, Name: "P", Status: "active"})
	owner := e.user("m@example.com", "member", c.ID)
	colleague := e.user("k@example.com", "member", c.ID)
	outsider := e.user("o@example.com", "member")
	ownerID, colleagueID, outsiderID := owner.meID(), colleague.meID(), outsider.meID()

	var l listResp
	expect(t, "create", owner.do("POST", "/api/lists", map[string]any{"title": "Umzug"}, &l), 201)
	path := fmt.Sprintf("/api/checklists/%d", l.ID)
	expect(t, "share with outsider", owner.do("PUT", path+"/shares", shareWith(outsiderID), nil), 200)
	var a, b idResp
	expect(t, "entry a", owner.do("POST", path+"/items", map[string]any{"title": "a", "assignee_id": outsiderID}, &a), 201)
	expect(t, "entry b", owner.do("POST", path+"/items", map[string]any{"title": "b", "assignee_id": ownerID}, &b), 201)
	expect(t, "list to outsider", owner.do("PATCH", path, map[string]any{"assignee_id": outsiderID}, nil), 200)

	assignee := func(q string, id int64) *int64 {
		t.Helper()
		var v *int64
		if err := e.db.QueryRow(q, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	const item, list = `SELECT assignee_id FROM checklist_items WHERE id = ?`, `SELECT assignee_id FROM checklists WHERE id = ?`

	expect(t, "link", owner.do("PUT", path+"/project", map[string]any{"project_id": p.ID}, nil), 200)
	if assignee(item, a.ID) != nil || assignee(list, l.ID) != nil {
		t.Fatal("outsider without customer access still assigned after linking")
	}
	if v := assignee(item, b.ID); v == nil || *v != ownerID {
		t.Fatal("owner lost the assignment")
	}
	expect(t, "colleague assigned", owner.do("PATCH", fmt.Sprintf("/api/items/%d", a.ID), map[string]any{"assignee_id": colleagueID}, nil), 200)

	expect(t, "unlink", owner.do("PUT", path+"/project", map[string]any{"project_id": nil}, nil), 200)
	if assignee(item, a.ID) != nil {
		t.Fatal("colleague still assigned after unlinking")
	}
	if v := assignee(item, b.ID); v == nil || *v != ownerID {
		t.Fatal("owner lost the assignment after unlinking")
	}
}
