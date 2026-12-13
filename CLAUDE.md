# ProjectList

- **Toolchains run in Docker only**: the host has no Go, Node or Python. Checks: `scripts/test-go.sh` and `scripts/test-web.sh` (each takes an optional command, e.g. one test file); their last line is `RESULT: ok` or `RESULT: FAIL` with the failing lines. CI runs the same checks through the Dockerfile's `test` target.
- **Browser behaviour** (clicks, pickers, what another device sees): `scripts/test-e2e.sh` runs Playwright (`web/e2e`) against a throwaway app container.
- **Changes with side effects** go through `service.Lifecycle`: projects (status, board moves, tags, create/duplicate, from-template, reordering, activity log) in `internal/service/lifecycle.go`, checklists (create, link, share, delete, check off, who can be assigned) in `internal/service/checklists.go`.
- **Single-entity reads** check customer access in `internal/httpapi/scope.go` (`load*` / `requireScope`); what a user may do with a checklist is `rightsOf` there, sent as `can` (the web app only reads it).
- **HTTP contract**: after changing a response type, enum or error code in Go, run `scripts/test-go.sh "go run ./cmd/gentypes"` to regenerate `web/src/lib/api.gen.ts`.
- **Frontend read model and writes**: `web/src/lib/workspace.svelte.ts`; synced per-user prefs: `web/src/lib/syncedPref.svelte.ts`; overview/tasks filtering and sorting: `web/src/lib/projectQuery.ts`; calendar and timeline (colors, zoom, groups, week bars): `web/src/lib/schedule.ts`; progress, complete/open and sections: `web/src/lib/sections.ts`; the checklist menu: `ChecklistMenu.svelte`; the page header of the main pages: `PageHeader.svelte` (props in `web/src/lib/pageHeader.ts`, full and compact layout).
- Review rules: `CODING_STANDARDS.md`.
