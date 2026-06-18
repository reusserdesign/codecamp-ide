package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("not found")

type Pen struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	HTML      string    `json:"html"`
	CSS       string    `json:"css"`
	JS        string    `json:"js"`
	AssetBase string    `json:"assetBase"`
	OwnerID   string    `json:"ownerId"`
	Lesson    string    `json:"lesson"`
	Featured  bool      `json:"featured"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LessonRow is a pre-rendered lesson as stored in the DB — html/css/js are the
// final form a camper sees, transforms already applied at seed time.
type LessonRow struct {
	Slug       string    `json:"slug"`
	Title      string    `json:"title"`
	Day        int       `json:"day"`
	Position   int       `json:"position"`
	GroupLabel string    `json:"groupLabel"`
	GroupPos   int       `json:"groupPos"`
	HTML       string    `json:"html"`
	CSS        string    `json:"css"`
	JS         string    `json:"js"`
	AssetBase  string    `json:"assetBase"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Asset is a binary lesson asset (image, etc.) stored in the DB.
type Asset struct {
	Module      string
	Path        string
	ContentType string
	Bytes       []byte
}

// AssetInfo is the metadata-only view used for listings (no bytes).
type AssetInfo struct {
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
}

// Snippet is an instructor-curated bit of code campers copy-paste. Content is
// plain text — always rendered read-only, never served as a same-origin file.
type Snippet struct {
	ID         string    `json:"id"`
	LessonSlug string    `json:"-"`
	Folder     string    `json:"folder"`
	Name       string    `json:"name"`
	Language   string    `json:"language"`
	Content    string    `json:"content"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

const (
	RoleStudent    = "student"
	RoleInstructor = "instructor"
)

// SettingSignupPaused, when "true", blocks creation of any new account (email
// register or first-time SSO). Existing accounts are unaffected.
const SettingSignupPaused = "signup_paused"

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"createdAt"`
	PasswordHash string    `json:"-"`
}

type Store interface {
	// Pen lifecycle by id (legacy share-by-link flow).
	List() ([]Pen, error)
	Get(id string) (Pen, error)
	Create(p Pen) (Pen, error)
	Update(id string, p Pen) (Pen, error)
	Delete(id string) error

	// Showcase. SetPenFeatured stars/unstars a pen for the public gallery;
	// ListFeaturedPens returns the starred ones, newest first.
	SetPenFeatured(id string, featured bool) error
	ListFeaturedPens() ([]Pen, error)

	// app_settings key/value flags (e.g. "signup_paused"). GetSetting returns
	// ErrNotFound when the key was never set.
	GetSetting(key string) (string, error)
	SetSetting(key, value string) error

	// Email-keyed user accounts. Username is set on first creation and is
	// kept stable on subsequent calls (pass empty to leave unchanged).
	UpsertUser(email, username string) (User, error)

	// ListUsers returns every account, for the instructor roster.
	ListUsers() ([]User, error)

	// Auth. GetUserByEmail returns ErrNotFound when no account exists.
	// PromoteToInstructor creates a passwordless instructor row when the
	// email hasn't registered yet, so seeding works before sign-up.
	GetUserByEmail(email string) (User, error)
	CreateUser(email, username, passwordHash, role string) (User, error)
	SetPasswordHash(userID, hash string) error
	PromoteToInstructor(email string) error

	// Sessions. GetSessionUser returns ErrNotFound for missing or expired
	// tokens.
	CreateSession(userID string, ttl time.Duration) (token string, err error)
	GetSessionUser(token string) (User, error)
	DeleteSession(token string) error

	// Lesson locks, keyed by slug.
	LockedSlugs() (map[string]bool, error)
	SetLock(slug string, locked bool) error

	// Lessons (DB-backed catalog + pre-rendered content). ListLessons returns
	// rows ordered by (day, position). UpsertLesson is used by the seeder.
	ListLessons() ([]LessonRow, error)
	GetLesson(slug string) (LessonRow, error)
	UpsertLesson(l LessonRow) error
	DeleteLesson(slug string) error
	// RenameGroup relabels and/or repositions every lesson currently in
	// oldLabel — used to rename or reorder a group.
	RenameGroup(oldLabel, newLabel string, newPos int) error
	// SetLessonPosition sets a lesson's order within its group.
	SetLessonPosition(slug string, position int) error

	// Lesson assets. ListAssets returns metadata for every asset in a module
	// whose path starts with prefix (prefix "" lists all). GetAsset returns the
	// bytes. UpsertAsset is used by the seeder.
	ListAssets(module, prefix string) ([]AssetInfo, error)
	GetAsset(module, path string) (Asset, error)
	UpsertAsset(a Asset) error
	DeleteAsset(module, path string) error

	// (user, lesson)-scoped pen save slot. One row per pair.
	GetUserLessonPen(userID, lesson string) (Pen, error)
	UpsertUserLessonPen(userID, lesson string, p Pen) (Pen, error)

	// Per-lesson copy-paste snippets. ListSnippets returns them ordered by
	// (folder, name). UpsertSnippet keys on (lesson, folder, name).
	ListSnippets(lessonSlug string) ([]Snippet, error)
	UpsertSnippet(s Snippet) (Snippet, error)
	DeleteSnippet(id string) error
}

// normalizeEmail lowercases and trims an email, returning an error when it
// doesn't look like one.
func normalizeEmail(email string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" || !strings.Contains(norm, "@") {
		return "", errors.New("invalid email")
	}
	return norm, nil
}

type memorySession struct {
	UserID    string
	ExpiresAt time.Time
}

type MemoryStore struct {
	mu              sync.RWMutex
	pens            map[string]Pen
	users           map[string]User          // by id
	usersByEmail    map[string]string        // normalized email → user id
	userLessonIndex map[string]string        // "userID|lesson" → pen id
	sessions        map[string]memorySession // token → session
	locks           map[string]bool          // lesson slug → locked
	lessons         map[string]LessonRow     // slug → lesson
	assets          map[string]Asset         // "module|path" → asset
	settings        map[string]string        // app_settings key → value
	snippets        map[string]Snippet       // id → snippet
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		pens:            map[string]Pen{},
		users:           map[string]User{},
		usersByEmail:    map[string]string{},
		userLessonIndex: map[string]string{},
		sessions:        map[string]memorySession{},
		locks:           map[string]bool{},
		lessons:         map[string]LessonRow{},
		assets:          map[string]Asset{},
		settings:        map[string]string{},
		snippets:        map[string]Snippet{},
	}
}

func (m *MemoryStore) List() ([]Pen, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Pen, 0, len(m.pens))
	for _, p := range m.pens {
		out = append(out, p)
	}
	return out, nil
}

func (m *MemoryStore) Get(id string) (Pen, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.pens[id]
	if !ok {
		return Pen{}, ErrNotFound
	}
	return p, nil
}

func (m *MemoryStore) Create(p Pen) (Pen, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createLocked(p), nil
}

func (m *MemoryStore) createLocked(p Pen) Pen {
	p.ID = newID()
	p.UpdatedAt = time.Now().UTC()
	m.pens[p.ID] = p
	return p
}

func (m *MemoryStore) Update(id string, p Pen) (Pen, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.pens[id]
	if !ok {
		return Pen{}, ErrNotFound
	}
	p.ID = existing.ID
	p.OwnerID = existing.OwnerID
	p.Lesson = existing.Lesson
	p.Featured = existing.Featured // featured is sticky across edits/saves
	p.UpdatedAt = time.Now().UTC()
	m.pens[id] = p
	return p, nil
}

func (m *MemoryStore) SetPenFeatured(id string, featured bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pens[id]
	if !ok {
		return ErrNotFound
	}
	p.Featured = featured
	m.pens[id] = p
	return nil
}

func (m *MemoryStore) ListFeaturedPens() ([]Pen, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Pen{}
	for _, p := range m.pens {
		if p.Featured {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (m *MemoryStore) GetSetting(key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.settings[key]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (m *MemoryStore) SetSetting(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings[key] = value
	return nil
}

func (m *MemoryStore) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.pens[id]
	if !ok {
		return ErrNotFound
	}
	delete(m.pens, id)
	if existing.OwnerID != "" && existing.Lesson != "" {
		delete(m.userLessonIndex, userLessonKey(existing.OwnerID, existing.Lesson))
	}
	return nil
}

func (m *MemoryStore) UpsertUser(email, username string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	uname := strings.TrimSpace(username)
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.usersByEmail[norm]; ok {
		existing := m.users[id]
		// Adopt a username only if the existing record doesn't have one yet.
		// This keeps a kid's public name stable even if they re-sign-in.
		if existing.Username == "" && uname != "" {
			existing.Username = uname
			m.users[id] = existing
		}
		return existing, nil
	}
	u := m.createUserLocked(norm, uname, "", RoleStudent)
	return u, nil
}

func (m *MemoryStore) ListUsers() ([]User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, nil
}

func (m *MemoryStore) createUserLocked(email, username, passwordHash, role string) User {
	u := User{
		ID:           newID(),
		Email:        email,
		Username:     username,
		Role:         role,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
	}
	m.users[u.ID] = u
	m.usersByEmail[email] = u.ID
	return u
}

func (m *MemoryStore) GetUserByEmail(email string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.usersByEmail[norm]
	if !ok {
		return User{}, ErrNotFound
	}
	return m.users[id], nil
}

func (m *MemoryStore) CreateUser(email, username, passwordHash, role string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if role == "" {
		role = RoleStudent
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.usersByEmail[norm]; ok {
		return User{}, errors.New("email already registered")
	}
	return m.createUserLocked(norm, strings.TrimSpace(username), passwordHash, role), nil
}

func (m *MemoryStore) SetPasswordHash(userID, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return ErrNotFound
	}
	u.PasswordHash = hash
	m.users[userID] = u
	return nil
}

func (m *MemoryStore) PromoteToInstructor(email string) error {
	norm, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.usersByEmail[norm]; ok {
		u := m.users[id]
		u.Role = RoleInstructor
		m.users[id] = u
		return nil
	}
	m.createUserLocked(norm, "", "", RoleInstructor)
	return nil
}

func (m *MemoryStore) CreateSession(userID string, ttl time.Duration) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[userID]; !ok {
		return "", ErrNotFound
	}
	token := newToken()
	m.sessions[token] = memorySession{
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}
	return token, nil
}

func (m *MemoryStore) GetSessionUser(token string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[token]
	if !ok || time.Now().UTC().After(s.ExpiresAt) {
		return User{}, ErrNotFound
	}
	u, ok := m.users[s.UserID]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (m *MemoryStore) DeleteSession(token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, token)
	return nil
}

func (m *MemoryStore) LockedSlugs() (map[string]bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]bool, len(m.locks))
	for slug, locked := range m.locks {
		if locked {
			out[slug] = true
		}
	}
	return out, nil
}

func (m *MemoryStore) SetLock(slug string, locked bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if locked {
		m.locks[slug] = true
	} else {
		delete(m.locks, slug)
	}
	return nil
}

func (m *MemoryStore) GetUserLessonPen(userID, lesson string) (Pen, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	penID, ok := m.userLessonIndex[userLessonKey(userID, lesson)]
	if !ok {
		return Pen{}, ErrNotFound
	}
	p, ok := m.pens[penID]
	if !ok {
		return Pen{}, ErrNotFound
	}
	return p, nil
}

func (m *MemoryStore) UpsertUserLessonPen(userID, lesson string, p Pen) (Pen, error) {
	if userID == "" || lesson == "" {
		return Pen{}, errors.New("user and lesson required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := userLessonKey(userID, lesson)
	if existingID, ok := m.userLessonIndex[key]; ok {
		existing := m.pens[existingID]
		existing.Title = p.Title
		existing.HTML = p.HTML
		existing.CSS = p.CSS
		existing.JS = p.JS
		existing.AssetBase = p.AssetBase
		existing.UpdatedAt = time.Now().UTC()
		m.pens[existingID] = existing
		return existing, nil
	}
	p.OwnerID = userID
	p.Lesson = lesson
	created := m.createLocked(p)
	m.userLessonIndex[key] = created.ID
	return created, nil
}

func (m *MemoryStore) ListSnippets(lessonSlug string) ([]Snippet, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Snippet{}
	for _, s := range m.snippets {
		if s.LessonSlug == lessonSlug {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Folder != out[j].Folder {
			return out[i].Folder < out[j].Folder
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *MemoryStore) UpsertSnippet(s Snippet) (Snippet, error) {
	if s.LessonSlug == "" || s.Name == "" {
		return Snippet{}, errors.New("lesson and name required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s.UpdatedAt = time.Now().UTC()
	// Replace any existing snippet with the same (lesson, folder, name).
	for id, ex := range m.snippets {
		if ex.LessonSlug == s.LessonSlug && ex.Folder == s.Folder && ex.Name == s.Name {
			s.ID = id
			m.snippets[id] = s
			return s, nil
		}
	}
	if s.ID == "" {
		s.ID = newID()
	}
	m.snippets[s.ID] = s
	return s, nil
}

func (m *MemoryStore) DeleteSnippet(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.snippets[id]; !ok {
		return ErrNotFound
	}
	delete(m.snippets, id)
	return nil
}

func (m *MemoryStore) ListLessons() ([]LessonRow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]LessonRow, 0, len(m.lessons))
	for _, l := range m.lessons {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GroupPos != out[j].GroupPos {
			return out[i].GroupPos < out[j].GroupPos
		}
		return out[i].Position < out[j].Position
	})
	return out, nil
}

func (m *MemoryStore) DeleteLesson(slug string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.lessons[slug]; !ok {
		return ErrNotFound
	}
	delete(m.lessons, slug)
	return nil
}

func (m *MemoryStore) SetLessonPosition(slug string, position int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.lessons[slug]
	if !ok {
		return ErrNotFound
	}
	l.Position = position
	m.lessons[slug] = l
	return nil
}

func (m *MemoryStore) RenameGroup(oldLabel, newLabel string, newPos int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for slug, l := range m.lessons {
		if l.GroupLabel == oldLabel {
			l.GroupLabel = newLabel
			l.GroupPos = newPos
			m.lessons[slug] = l
		}
	}
	return nil
}

func (m *MemoryStore) GetLesson(slug string) (LessonRow, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.lessons[slug]
	if !ok {
		return LessonRow{}, ErrNotFound
	}
	return l, nil
}

func (m *MemoryStore) UpsertLesson(l LessonRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.UpdatedAt = time.Now().UTC()
	m.lessons[l.Slug] = l
	return nil
}

func (m *MemoryStore) ListAssets(module, prefix string) ([]AssetInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []AssetInfo{}
	for _, a := range m.assets {
		if a.Module == module && strings.HasPrefix(a.Path, prefix) {
			out = append(out, AssetInfo{Path: a.Path, ContentType: a.ContentType})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (m *MemoryStore) GetAsset(module, path string) (Asset, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.assets[assetKey(module, path)]
	if !ok {
		return Asset{}, ErrNotFound
	}
	return a, nil
}

func (m *MemoryStore) UpsertAsset(a Asset) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.assets[assetKey(a.Module, a.Path)] = a
	return nil
}

func (m *MemoryStore) DeleteAsset(module, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := assetKey(module, path)
	if _, ok := m.assets[key]; !ok {
		return ErrNotFound
	}
	delete(m.assets, key)
	return nil
}

func assetKey(module, path string) string { return module + "|" + path }

func userLessonKey(userID, lesson string) string { return userID + "|" + lesson }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// newToken returns a 32-byte hex session token — long enough to be
// unguessable, unlike the short ids used for pens/users.
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
