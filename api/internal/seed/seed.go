// Package seed loads a lesson catalog and its assets into the DB.
//
// The catalog is data: a catalog.json manifest plus the html/css/js/asset files
// it references. By default the engine embeds a small neutral sample course (the
// source/ tree below) so a fresh install runs out of the box. Operators ship
// their own course by pointing SEED_SOURCE_DIR at a directory with the same
// layout (catalog.json at its root) — no rebuild required.
package seed

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"codecamp-ide/api/internal/lessons"
	"codecamp-ide/api/internal/store"
)

//go:embed source
var sampleFS embed.FS

// sourceFS returns the seed source: the operator-supplied SEED_SOURCE_DIR if
// set, otherwise the embedded sample course. Both are rooted so catalog.json
// lives at the root and lesson paths are relative to it.
func sourceFS() (fs.FS, error) {
	if dir := os.Getenv("SEED_SOURCE_DIR"); dir != "" {
		return os.DirFS(dir), nil
	}
	return fs.Sub(sampleFS, "source")
}

// assetExts are the file types stored as binary lesson assets. Source files
// (html/css/js) become lesson content, not assets, and are skipped here.
var assetExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true,
	".webp": true, ".ico": true, ".mp3": true, ".wav": true, ".ogg": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true,
}

// Run seeds lessons that don't already exist, leaving any the instructors have
// edited in place. Safe as a deploy hook — it won't clobber customized starters.
func Run(s store.Store) error { return run(s, false) }

// ForceReseed overwrites every lesson with the source, discarding instructor
// edits. Exposed via `app seed --force` for an intentional reset.
func ForceReseed(s store.Store) error { return run(s, true) }

func run(s store.Store, force bool) error {
	src, err := sourceFS()
	if err != nil {
		return fmt.Errorf("open seed source: %w", err)
	}
	catBytes, err := fs.ReadFile(src, "catalog.json")
	if err != nil {
		return fmt.Errorf("read catalog.json: %w", err)
	}
	cat, err := lessons.ParseCatalog(catBytes)
	if err != nil {
		return fmt.Errorf("parse catalog: %w", err)
	}
	read := func(relPath string) ([]byte, error) {
		return fs.ReadFile(src, relPath)
	}

	rendered := cat.Render(read)
	seeded, kept := 0, 0
	for _, r := range rendered {
		if !force {
			// Skip lessons that already exist so instructor edits survive deploys.
			if _, err := s.GetLesson(r.Slug); err == nil {
				kept++
				continue
			} else if !errors.Is(err, store.ErrNotFound) {
				return fmt.Errorf("check lesson %s: %w", r.Slug, err)
			}
		}
		if err := s.UpsertLesson(store.LessonRow{
			Slug: r.Slug, Title: r.Title, Day: r.Day, Position: r.Position,
			GroupLabel: r.GroupLabel, GroupPos: r.GroupPos,
			HTML: r.HTML, CSS: r.CSS, JS: r.JS, AssetBase: r.AssetBase,
		}); err != nil {
			return fmt.Errorf("upsert lesson %s: %w", r.Slug, err)
		}
		seeded++
	}
	log.Printf("seed: %d lessons written, %d kept (existing)", seeded, kept)

	// Assets are source-owned (no in-app editor), so always upsert them.
	assets, err := storeAssets(s, src, cat.Module)
	if err != nil {
		return err
	}
	log.Printf("seed: %d assets", assets)
	return nil
}

func storeAssets(s store.Store, src fs.FS, module string) (int, error) {
	count := 0
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(path.Ext(p))
		if !assetExts[ext] {
			return nil
		}
		bytes, err := fs.ReadFile(src, p)
		if err != nil {
			return fmt.Errorf("read asset %s: %w", p, err)
		}
		if err := s.UpsertAsset(store.Asset{
			Module:      module,
			Path:        p, // source-relative, e.g. site/assets/star.svg
			ContentType: contentType(ext, bytes),
			Bytes:       bytes,
		}); err != nil {
			return fmt.Errorf("upsert asset %s: %w", p, err)
		}
		count++
		return nil
	})
	return count, err
}

func contentType(ext string, b []byte) string {
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return http.DetectContentType(b)
}
