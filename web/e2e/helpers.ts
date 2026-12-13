// Setup through the HTTP API, so a test spends its clicks on what it checks.
import { expect, type APIRequestContext } from '@playwright/test';

const EMAIL = process.env.E2E_EMAIL ?? '';
const PASSWORD = process.env.E2E_PASSWORD ?? '';

/** Signs the context in (cookie), as the test admin by default; returns its CSRF token for API writes. */
export async function login(request: APIRequestContext, email = EMAIL, password = PASSWORD): Promise<string> {
  const r = await request.post('/api/auth/login', { data: { email, password } });
  expect(r.ok(), `login as ${email}`).toBeTruthy();
  return (await r.json()).csrf_token;
}

/** A new user (by the admin); a unique email per call. Returns id, email, name and password. */
export async function newUser(request: APIRequestContext, csrf: string, role: 'admin' | 'member' | 'viewer') {
  const tag = `${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
  const email = `${role}-${tag}@example.test`;
  const name = `E2E ${role} ${tag}`;
  const r = await request.post('/api/users', { headers: { 'X-CSRF-Token': csrf }, data: { email, name, role, password: PASSWORD } });
  expect(r.ok(), `create ${email}`).toBeTruthy();
  return { id: (await r.json()).id as number, email, name, password: PASSWORD };
}

type Entry = { kind: 'item' | 'h2'; title: string };

/** A personal simple list with the given entries; returns its id and the entry ids by title. */
export async function newSimpleList(request: APIRequestContext, csrf: string, title: string, entries: Entry[]) {
  const headers = { 'X-CSRF-Token': csrf };
  const list = await request.post('/api/lists', { headers, data: { title, display: 'simple' } });
  expect(list.ok(), 'create list').toBeTruthy();
  const id: number = (await list.json()).id;
  const ids: Record<string, number> = {};
  for (const e of entries) {
    const r = await request.post(`/api/checklists/${id}/items`, { headers, data: e });
    expect(r.ok(), `create ${e.title}`).toBeTruthy();
    ids[e.title] = (await r.json()).id;
  }
  return { id, ids };
}

/** The synced prefs as the server has them. */
export async function serverPrefs(request: APIRequestContext): Promise<Record<string, unknown>> {
  return (await (await request.get('/api/sidebar')).json()).prefs ?? {};
}
