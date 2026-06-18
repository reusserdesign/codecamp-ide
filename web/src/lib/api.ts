export type Pen = {
  id: string
  title: string
  html: string
  css: string
  js: string
  assetBase: string
  ownerId: string
  lesson: string
  updatedAt: string
}

export type User = {
  id: string
  email: string
  username: string
  role: 'student' | 'instructor'
  createdAt: string
}

const base = '/api'
const TOKEN_KEY = 'cc.token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
}

/** Thrown when the API rejects the session — App listens for it to bounce
 * back to sign-in. */
export class UnauthorizedError extends Error {
  constructor() {
    super('unauthorized')
  }
}

/** Thrown when a lesson is locked by an instructor. */
export class LockedError extends Error {
  constructor() {
    super('lesson locked')
  }
}

/** Thrown when the request never reached the server (DNS/VPN drop, offline).
 * App listens for `cc:offline`/`cc:online` to show a connection banner. */
export class NetworkError extends Error {
  constructor() {
    super('network unreachable')
  }
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers)
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (init.body) headers.set('Content-Type', 'application/json')
  let r: Response
  try {
    r = await fetch(`${base}${path}`, { ...init, headers })
  } catch {
    // fetch rejects only on network-level failure (DNS, offline, VPN drop) —
    // not on HTTP error statuses. Surface it so the UI can show "reconnecting".
    window.dispatchEvent(new Event('cc:offline'))
    throw new NetworkError()
  }
  // A completed response (any status) means we reached the server — back online.
  window.dispatchEvent(new Event('cc:online'))
  if (r.status === 401) {
    clearToken()
    window.dispatchEvent(new Event('cc:unauthorized'))
    throw new UnauthorizedError()
  }
  return r
}

// --- Auth ---

export type AuthCheck = {
  exists: boolean
  hasPassword: boolean
  username: string
}

export type Session = { user: User; token: string }

export async function authCheck(email: string): Promise<AuthCheck> {
  const r = await request('/auth/check', {
    method: 'POST',
    body: JSON.stringify({ email }),
  })
  if (!r.ok) throw new Error(`check failed: ${r.status}`)
  return r.json()
}

export async function register(
  email: string,
  username: string,
  password: string,
): Promise<Session> {
  const r = await request('/auth/register', {
    method: 'POST',
    body: JSON.stringify({ email, username, password }),
  })
  if (r.status === 404) {
    // Signups are paused — the server hides the feature behind a 404.
    throw new Error('Sign-ups are closed right now. Ask an instructor.')
  }
  if (!r.ok) {
    const body = await r.json().catch(() => ({}))
    throw new Error(body.error || `register failed: ${r.status}`)
  }
  return r.json()
}

export async function login(email: string, password: string): Promise<Session> {
  const r = await request('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
  if (!r.ok) {
    const body = await r.json().catch(() => ({}))
    throw new Error(body.error || `login failed: ${r.status}`)
  }
  return r.json()
}

export async function setPassword(
  email: string,
  password: string,
): Promise<Session> {
  const r = await request('/auth/set-password', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
  if (!r.ok) {
    const body = await r.json().catch(() => ({}))
    throw new Error(body.error || `set password failed: ${r.status}`)
  }
  return r.json()
}

export async function logout(): Promise<void> {
  try {
    await request('/auth/logout', { method: 'POST' })
  } catch {
    // Already signed out server-side — nothing to do.
  }
  clearToken()
}

// --- OIDC (optional single sign-on) ---

export type OidcConfig = {
  enabled: boolean
  endSessionUrl?: string
  providerName?: string
}

/** Probes whether OIDC is configured server-side. A 404 means it's disabled. */
export async function getOidcConfig(): Promise<OidcConfig> {
  try {
    const r = await request('/oidc/config')
    if (!r.ok) return { enabled: false }
    return r.json()
  } catch {
    return { enabled: false }
  }
}

/** Full-page navigation target that starts the OIDC flow. */
export const OIDC_LOGIN_URL = '/api/oidc/login'

export async function me(): Promise<User> {
  const r = await request('/auth/me')
  if (!r.ok) throw new Error(`me failed: ${r.status}`)
  const body = await r.json()
  return body.user
}

// --- Pens ---

export async function getUserLessonPen(
  userId: string,
  lesson: string,
): Promise<Pen | null> {
  const r = await request(`/users/${userId}/pens/${lesson}`)
  // 204 = no saved pen yet (load the starter). 404 kept for back-compat during
  // rollout / older API pods.
  if (r.status === 204 || r.status === 404) return null
  if (!r.ok) throw new Error(`get pen failed: ${r.status}`)
  return r.json()
}

export async function saveUserLessonPen(
  userId: string,
  lesson: string,
  p: Partial<Pen>,
): Promise<Pen> {
  const r = await request(`/users/${userId}/pens/${lesson}`, {
    method: 'PUT',
    body: JSON.stringify(p),
  })
  if (!r.ok) throw new Error(`save failed: ${r.status}`)
  return r.json()
}

// --- Lessons ---

export type LessonSummary = {
  slug: string
  title: string
  day: number
  groupLabel: string
  groupPos: number
  locked: boolean
}
export type Lesson = LessonSummary & {
  html: string
  css: string
  js: string
  assetBase: string
}

export async function listLessons(): Promise<LessonSummary[]> {
  const r = await request('/lessons')
  if (!r.ok) throw new Error(`list lessons failed: ${r.status}`)
  return r.json()
}

export async function getLesson(slug: string): Promise<Lesson> {
  const r = await request(`/lessons/${slug}`)
  if (r.status === 403) throw new LockedError()
  if (!r.ok) throw new Error(`get lesson failed: ${r.status}`)
  return r.json()
}

/** One asset in a lesson's file tree. `path` is lesson-relative (what you write
 * in code, e.g. "assets/space-cat.png"); `url` is the loadable public URL. */
export type AssetEntry = {
  path: string
  url: string
  contentType: string
}

export async function listLessonAssets(slug: string): Promise<AssetEntry[]> {
  const r = await request(`/lessons/${slug}/assets`)
  if (!r.ok) throw new Error(`list assets failed: ${r.status}`)
  return r.json()
}

/** Instructor: upload a file as a lesson asset (multipart). */
export async function adminUploadLessonAsset(
  slug: string,
  file: File,
  folder = '',
): Promise<AssetEntry> {
  const fd = new FormData()
  fd.append('file', file)
  if (folder.trim()) fd.append('folder', folder.trim())
  const token = getToken()
  // Raw fetch (not request()) so the browser sets the multipart boundary.
  const r = await fetch(`${base}/admin/lessons/${slug}/assets`, {
    method: 'POST',
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    body: fd,
  })
  if (r.status === 401) {
    clearToken()
    window.dispatchEvent(new Event('cc:unauthorized'))
    throw new UnauthorizedError()
  }
  if (!r.ok) {
    const b = await r.json().catch(() => ({}))
    throw new Error(b.error || `upload failed: ${r.status}`)
  }
  return r.json()
}

export async function adminDeleteLessonAsset(
  slug: string,
  path: string,
): Promise<void> {
  const r = await request(
    `/admin/lessons/${slug}/assets?path=${encodeURIComponent(path)}`,
    { method: 'DELETE' },
  )
  if (!r.ok) throw new Error(`delete asset failed: ${r.status}`)
}

// --- Snippets (instructor-curated copy-paste code, per lesson) ---

/** A copy-paste code snippet. `content` is plain text, rendered read-only. */
export type Snippet = {
  id: string
  folder: string
  name: string
  language: string
  content: string
  updatedAt: string
}

export async function listLessonSnippets(slug: string): Promise<Snippet[]> {
  const r = await request(`/lessons/${slug}/snippets`)
  if (!r.ok) throw new Error(`list snippets failed: ${r.status}`)
  return r.json()
}

/** Instructor: upload a .html/.css/.js/.txt file stored as a text snippet. */
export async function adminUploadSnippet(
  slug: string,
  file: File,
  folder = '',
): Promise<Snippet> {
  const fd = new FormData()
  fd.append('file', file)
  if (folder.trim()) fd.append('folder', folder.trim())
  const token = getToken()
  const r = await fetch(`${base}/admin/lessons/${slug}/snippets`, {
    method: 'POST',
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    body: fd,
  })
  if (r.status === 401) {
    clearToken()
    window.dispatchEvent(new Event('cc:unauthorized'))
    throw new UnauthorizedError()
  }
  if (!r.ok) {
    const b = await r.json().catch(() => ({}))
    throw new Error(b.error || `snippet upload failed: ${r.status}`)
  }
  return r.json()
}

export async function adminDeleteSnippet(
  slug: string,
  id: string,
): Promise<void> {
  const r = await request(
    `/admin/lessons/${slug}/snippets?id=${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
  if (!r.ok) throw new Error(`delete snippet failed: ${r.status}`)
}

// --- Admin (instructors only) ---

export async function adminSetLessonLock(
  slug: string,
  locked: boolean,
): Promise<void> {
  const r = await request(`/admin/lessons/${slug}/lock`, {
    method: 'PUT',
    body: JSON.stringify({ locked }),
  })
  if (!r.ok) throw new Error(`set lock failed: ${r.status}`)
}

/** Overwrite a lesson's starter content — what campers load until they save
 * their own pen. Instructor prep before campers arrive. */
export async function adminUpdateLesson(
  slug: string,
  content: { title: string; html: string; css: string; js: string },
): Promise<void> {
  const r = await request(`/admin/lessons/${slug}`, {
    method: 'PUT',
    body: JSON.stringify(content),
  })
  if (!r.ok) throw new Error(`update lesson failed: ${r.status}`)
}

export async function adminCreateLesson(payload: {
  slug: string
  title: string
  groupLabel: string
  groupPos: number
  html: string
  css: string
  js: string
  /** Share the source lesson's asset scope when duplicating, so its relative
   * image refs resolve. Omit for a from-scratch lesson. */
  assetBase?: string
}): Promise<void> {
  const r = await request('/admin/lessons', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  if (!r.ok) {
    const body = await r.json().catch(() => ({}))
    throw new Error(body.error || `create lesson failed: ${r.status}`)
  }
}

/** Rename a lesson (changes the display title only; slug/content unchanged). */
export async function adminRenameLesson(slug: string, title: string): Promise<void> {
  const r = await request(`/admin/lessons/${slug}/rename`, {
    method: 'PUT',
    body: JSON.stringify({ title }),
  })
  if (!r.ok) throw new Error(`rename failed: ${r.status}`)
}

export async function adminDeleteLesson(slug: string): Promise<void> {
  const r = await request(`/admin/lessons/${slug}`, { method: 'DELETE' })
  if (!r.ok) throw new Error(`delete lesson failed: ${r.status}`)
}

/** Reorder lessons within a group: pass the group's slugs in desired order. */
export async function adminReorderLessons(slugs: string[]): Promise<void> {
  const r = await request('/admin/lessons/reorder', {
    method: 'PUT',
    body: JSON.stringify({ slugs }),
  })
  if (!r.ok) throw new Error(`reorder failed: ${r.status}`)
}

/** Rename and/or reposition a whole group (relabels every lesson in it). */
export async function adminRenameGroup(
  from: string,
  to: string,
  position: number,
): Promise<void> {
  const r = await request('/admin/groups', {
    method: 'PUT',
    body: JSON.stringify({ from, to, position }),
  })
  if (!r.ok) throw new Error(`rename group failed: ${r.status}`)
}

export async function adminSetDayLock(
  day: number,
  locked: boolean,
): Promise<void> {
  const r = await request(`/admin/days/${day}/lock`, {
    method: 'PUT',
    body: JSON.stringify({ locked }),
  })
  if (!r.ok) throw new Error(`set day lock failed: ${r.status}`)
}

export type CamperPenSummary = {
  id: string
  lesson: string
  title: string
  featured: boolean
  updatedAt: string
}
export type Camper = {
  id: string
  email: string
  username: string
  role: 'student' | 'instructor'
  pens: CamperPenSummary[]
}

/** Roster of every account with a summary of the lesson work they've saved. */
export async function adminListCampers(): Promise<Camper[]> {
  const r = await request('/admin/campers')
  if (!r.ok) throw new Error(`list campers failed: ${r.status}`)
  return r.json()
}

/** Full saved pen for one camper + lesson, or null if they haven't saved it. */
export async function adminGetCamperPen(
  userId: string,
  lesson: string,
): Promise<Pen | null> {
  const r = await request(`/admin/campers/${userId}/pens/${lesson}`)
  if (r.status === 404) return null
  if (!r.ok) throw new Error(`get camper pen failed: ${r.status}`)
  return r.json()
}

/** Overwrite a camper's saved work for a lesson — the remote-fix path. */
export async function adminFixCamperPen(
  userId: string,
  lesson: string,
  p: Partial<Pen>,
): Promise<Pen> {
  const r = await request(`/admin/campers/${userId}/pens/${lesson}`, {
    method: 'PUT',
    body: JSON.stringify(p),
  })
  if (!r.ok) throw new Error(`fix camper pen failed: ${r.status}`)
  return r.json()
}

/** Clear a camper's password (instructor-mediated forgot-password reset). The
 * account becomes passwordless, so the camper sets a new one on next sign-in. */
export async function adminResetCamperPassword(userId: string): Promise<void> {
  const r = await request(`/admin/campers/${userId}/reset-password`, {
    method: 'POST',
  })
  if (!r.ok) throw new Error(`reset camper password failed: ${r.status}`)
}

/** Star/unstar a camper's pen (by id) for the public /showcase gallery. */
export async function adminFeaturePen(
  penId: string,
  featured: boolean,
): Promise<void> {
  const r = await request(`/admin/pens/${penId}/feature`, {
    method: 'PUT',
    body: JSON.stringify({ featured }),
  })
  if (!r.ok) throw new Error(`feature pen failed: ${r.status}`)
}

export type AdminSettings = { signupPaused: boolean }

export async function adminGetSettings(): Promise<AdminSettings> {
  const r = await request('/admin/settings')
  if (!r.ok) throw new Error(`get settings failed: ${r.status}`)
  return r.json()
}

export async function adminSetSignupPaused(paused: boolean): Promise<void> {
  const r = await request('/admin/settings', {
    method: 'PUT',
    body: JSON.stringify({ signupPaused: paused }),
  })
  if (!r.ok) throw new Error(`set settings failed: ${r.status}`)
}
