package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver
)

// PostgresStore is the durable Store implementation backing real events.
type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

const userCols = `id, email, username, COALESCE(password_hash, ''), role, created_at`
const penCols = `id, title, html, css, js, asset_base, COALESCE(owner_id, ''), lesson, featured, updated_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func scanPen(row interface{ Scan(...any) error }) (Pen, error) {
	var p Pen
	err := row.Scan(&p.ID, &p.Title, &p.HTML, &p.CSS, &p.JS, &p.AssetBase, &p.OwnerID, &p.Lesson, &p.Featured, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Pen{}, ErrNotFound
	}
	return p, err
}

// --- Pens (legacy share-by-link flow) ---

func (s *PostgresStore) List() ([]Pen, error) {
	rows, err := s.db.Query(`SELECT ` + penCols + ` FROM pens ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pen{}
	for rows.Next() {
		p, err := scanPen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PostgresStore) Get(id string) (Pen, error) {
	return scanPen(s.db.QueryRow(`SELECT `+penCols+` FROM pens WHERE id = $1`, id))
}

func (s *PostgresStore) Create(p Pen) (Pen, error) {
	p.ID = newID()
	p.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO pens (id, title, html, css, js, asset_base, owner_id, lesson, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9)`,
		p.ID, p.Title, p.HTML, p.CSS, p.JS, p.AssetBase, p.OwnerID, p.Lesson, p.UpdatedAt,
	)
	return p, err
}

func (s *PostgresStore) Update(id string, p Pen) (Pen, error) {
	// Owner and lesson are immutable, matching MemoryStore semantics.
	row := s.db.QueryRow(
		`UPDATE pens SET title = $2, html = $3, css = $4, js = $5, asset_base = $6, updated_at = now()
		 WHERE id = $1
		 RETURNING `+penCols, id, p.Title, p.HTML, p.CSS, p.JS, p.AssetBase,
	)
	return scanPen(row)
}

func (s *PostgresStore) Delete(id string) error {
	res, err := s.db.Exec(`DELETE FROM pens WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) SetPenFeatured(id string, featured bool) error {
	res, err := s.db.Exec(`UPDATE pens SET featured = $2 WHERE id = $1`, id, featured)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListFeaturedPens() ([]Pen, error) {
	rows, err := s.db.Query(`SELECT ` + penCols + ` FROM pens WHERE featured ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pen{}
	for rows.Next() {
		p, err := scanPen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- app_settings ---

func (s *PostgresStore) GetSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = $1`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

func (s *PostgresStore) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO app_settings (key, value, updated_at) VALUES ($1, $2, now())
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		key, value,
	)
	return err
}

// --- Users ---

func (s *PostgresStore) UpsertUser(email, username string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	uname := strings.TrimSpace(username)
	u, err := s.GetUserByEmail(norm)
	if err == nil {
		// Adopt a username only if the existing record doesn't have one yet.
		if u.Username == "" && uname != "" {
			if _, err := s.db.Exec(`UPDATE users SET username = $2 WHERE id = $1`, u.ID, uname); err != nil {
				return User{}, err
			}
			u.Username = uname
		}
		return u, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return User{}, err
	}
	return s.CreateUser(norm, uname, "", RoleStudent)
}

func (s *PostgresStore) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY username, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetUserByEmail(email string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	return scanUser(s.db.QueryRow(
		`SELECT `+userCols+` FROM users WHERE lower(email) = $1`, norm,
	))
}

func (s *PostgresStore) CreateUser(email, username, passwordHash, role string) (User, error) {
	norm, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if role == "" {
		role = RoleStudent
	}
	u := User{
		ID:           newID(),
		Email:        norm,
		Username:     strings.TrimSpace(username),
		Role:         role,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
	}
	_, err = s.db.Exec(
		`INSERT INTO users (id, email, username, password_hash, role, created_at)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6)`,
		u.ID, u.Email, u.Username, u.PasswordHash, u.Role, u.CreatedAt,
	)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *PostgresStore) SetPasswordHash(userID, hash string) error {
	res, err := s.db.Exec(`UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) PromoteToInstructor(email string) error {
	norm, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE users SET role = 'instructor' WHERE lower(email) = $1`, norm)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	// Pre-seed a passwordless instructor row so promotion works before the
	// instructor has signed up.
	_, err = s.CreateUser(norm, "", "", RoleInstructor)
	return err
}

// --- Sessions ---

func (s *PostgresStore) CreateSession(userID string, ttl time.Duration) (string, error) {
	token := newToken()
	_, err := s.db.Exec(
		`INSERT INTO sessions (token, user_id, expires_at) VALUES ($1, $2, $3)`,
		token, userID, time.Now().UTC().Add(ttl),
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *PostgresStore) GetSessionUser(token string) (User, error) {
	return scanUser(s.db.QueryRow(
		`SELECT u.id, u.email, u.username, COALESCE(u.password_hash, ''), u.role, u.created_at
		 FROM sessions se JOIN users u ON u.id = se.user_id
		 WHERE se.token = $1 AND se.expires_at > now()`, token,
	))
}

func (s *PostgresStore) DeleteSession(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = $1`, token)
	return err
}

// --- Lesson locks ---

func (s *PostgresStore) LockedSlugs() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT slug FROM lesson_locks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		out[slug] = true
	}
	return out, rows.Err()
}

// --- Lessons + assets ---

const lessonCols = `slug, title, day, position, group_label, group_pos, html, css, js, asset_base, updated_at`

func scanLesson(row interface{ Scan(...any) error }) (LessonRow, error) {
	var l LessonRow
	err := row.Scan(&l.Slug, &l.Title, &l.Day, &l.Position, &l.GroupLabel, &l.GroupPos, &l.HTML, &l.CSS, &l.JS, &l.AssetBase, &l.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LessonRow{}, ErrNotFound
	}
	return l, err
}

func (s *PostgresStore) ListLessons() ([]LessonRow, error) {
	rows, err := s.db.Query(`SELECT ` + lessonCols + ` FROM lessons ORDER BY group_pos, position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LessonRow{}
	for rows.Next() {
		l, err := scanLesson(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetLesson(slug string) (LessonRow, error) {
	return scanLesson(s.db.QueryRow(`SELECT `+lessonCols+` FROM lessons WHERE slug = $1`, slug))
}

func (s *PostgresStore) UpsertLesson(l LessonRow) error {
	_, err := s.db.Exec(
		`INSERT INTO lessons (slug, title, day, position, group_label, group_pos, html, css, js, asset_base, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
		 ON CONFLICT (slug) DO UPDATE SET
		   title = EXCLUDED.title, day = EXCLUDED.day, position = EXCLUDED.position,
		   group_label = EXCLUDED.group_label, group_pos = EXCLUDED.group_pos,
		   html = EXCLUDED.html, css = EXCLUDED.css, js = EXCLUDED.js,
		   asset_base = EXCLUDED.asset_base, updated_at = now()`,
		l.Slug, l.Title, l.Day, l.Position, l.GroupLabel, l.GroupPos, l.HTML, l.CSS, l.JS, l.AssetBase,
	)
	return err
}

func (s *PostgresStore) DeleteLesson(slug string) error {
	res, err := s.db.Exec(`DELETE FROM lessons WHERE slug = $1`, slug)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) SetLessonPosition(slug string, position int) error {
	res, err := s.db.Exec(`UPDATE lessons SET position = $2 WHERE slug = $1`, slug, position)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) RenameGroup(oldLabel, newLabel string, newPos int) error {
	_, err := s.db.Exec(
		`UPDATE lessons SET group_label = $2, group_pos = $3 WHERE group_label = $1`,
		oldLabel, newLabel, newPos,
	)
	return err
}

func (s *PostgresStore) ListAssets(module, prefix string) ([]AssetInfo, error) {
	rows, err := s.db.Query(
		`SELECT path, content_type FROM lesson_assets
		 WHERE module = $1 AND path LIKE $2 || '%' ORDER BY path`, module, prefix,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetInfo{}
	for rows.Next() {
		var a AssetInfo
		if err := rows.Scan(&a.Path, &a.ContentType); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetAsset(module, path string) (Asset, error) {
	a := Asset{Module: module, Path: path}
	err := s.db.QueryRow(
		`SELECT content_type, bytes FROM lesson_assets WHERE module = $1 AND path = $2`,
		module, path,
	).Scan(&a.ContentType, &a.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return Asset{}, ErrNotFound
	}
	return a, err
}

func (s *PostgresStore) UpsertAsset(a Asset) error {
	_, err := s.db.Exec(
		`INSERT INTO lesson_assets (module, path, content_type, bytes, updated_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (module, path) DO UPDATE SET
		   content_type = EXCLUDED.content_type, bytes = EXCLUDED.bytes, updated_at = now()`,
		a.Module, a.Path, a.ContentType, a.Bytes,
	)
	return err
}

func (s *PostgresStore) DeleteAsset(module, path string) error {
	res, err := s.db.Exec(`DELETE FROM lesson_assets WHERE module = $1 AND path = $2`, module, path)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) SetLock(slug string, locked bool) error {
	if locked {
		_, err := s.db.Exec(
			`INSERT INTO lesson_locks (slug) VALUES ($1) ON CONFLICT (slug) DO NOTHING`, slug,
		)
		return err
	}
	_, err := s.db.Exec(`DELETE FROM lesson_locks WHERE slug = $1`, slug)
	return err
}

// --- (user, lesson) pens ---

func (s *PostgresStore) GetUserLessonPen(userID, lesson string) (Pen, error) {
	return scanPen(s.db.QueryRow(
		`SELECT `+penCols+` FROM pens WHERE owner_id = $1 AND lesson = $2`, userID, lesson,
	))
}

func (s *PostgresStore) UpsertUserLessonPen(userID, lesson string, p Pen) (Pen, error) {
	if userID == "" || lesson == "" {
		return Pen{}, errors.New("user and lesson required")
	}
	row := s.db.QueryRow(
		`INSERT INTO pens (id, title, html, css, js, asset_base, owner_id, lesson, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		 ON CONFLICT (owner_id, lesson) WHERE owner_id IS NOT NULL AND lesson <> ''
		 DO UPDATE SET title = EXCLUDED.title, html = EXCLUDED.html, css = EXCLUDED.css,
		               js = EXCLUDED.js, asset_base = EXCLUDED.asset_base, updated_at = now()
		 RETURNING `+penCols,
		newID(), p.Title, p.HTML, p.CSS, p.JS, p.AssetBase, userID, lesson,
	)
	return scanPen(row)
}

// --- Lesson snippets ---

const snippetCols = `id, folder, name, language, content, updated_at`

func scanSnippet(row interface{ Scan(...any) error }) (Snippet, error) {
	var s Snippet
	err := row.Scan(&s.ID, &s.Folder, &s.Name, &s.Language, &s.Content, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Snippet{}, ErrNotFound
	}
	return s, err
}

func (s *PostgresStore) ListSnippets(lessonSlug string) ([]Snippet, error) {
	rows, err := s.db.Query(
		`SELECT `+snippetCols+` FROM lesson_snippets WHERE lesson_slug = $1
		 ORDER BY folder, name`, lessonSlug,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snippet{}
	for rows.Next() {
		sn, err := scanSnippet(rows)
		if err != nil {
			return nil, err
		}
		sn.LessonSlug = lessonSlug
		out = append(out, sn)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpsertSnippet(sn Snippet) (Snippet, error) {
	if sn.LessonSlug == "" || sn.Name == "" {
		return Snippet{}, errors.New("lesson and name required")
	}
	row := s.db.QueryRow(
		`INSERT INTO lesson_snippets (id, lesson_slug, folder, name, language, content, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now())
		 ON CONFLICT (lesson_slug, folder, name)
		 DO UPDATE SET language = EXCLUDED.language, content = EXCLUDED.content, updated_at = now()
		 RETURNING `+snippetCols,
		newID(), sn.LessonSlug, sn.Folder, sn.Name, sn.Language, sn.Content,
	)
	out, err := scanSnippet(row)
	if err != nil {
		return Snippet{}, err
	}
	out.LessonSlug = sn.LessonSlug
	return out, nil
}

func (s *PostgresStore) DeleteSnippet(id string) error {
	res, err := s.db.Exec(`DELETE FROM lesson_snippets WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
