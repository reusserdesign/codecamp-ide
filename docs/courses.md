# Courses

A course is **data, not code**: a `catalog.json` manifest plus the HTML/CSS/JS
and asset files it references. The engine ships a neutral sample course embedded
at `api/internal/seed/source`, and you can run your own without rebuilding.

## Bring your own course

Lay out a directory with `catalog.json` at its root and point the app at it:

```sh
SEED_SOURCE_DIR=/path/to/your/course go run ./cmd/api seed
```

In Kubernetes, the Helm chart can clone a course repo for you — see
[Deploy → Bring your own course](deploy.md#bring-your-own-course).

## `catalog.json`

```json
{
  "module": "sample",
  "lessons": [
    {
      "slug": "starter-site-1",
      "title": "Starter Site — 1. Header",
      "day": 1,
      "html": "site/index.html",
      "css": "site/styles.css",
      "variant": "sectioned",
      "step": 1
    },
    {
      "slug": "click-counter-broken",
      "title": "Click Counter — Fix the Bug",
      "day": 2,
      "html": "fixit/index.html",
      "css": "fixit/styles.css",
      "js": "fixit/script.js",
      "break": { "find": "count += 1;", "replace": "count -= 1; // BUG: should ADD" }
    }
  ]
}
```

### Fields

| Field | Required | Meaning |
|---|---|---|
| `module` | yes | URL-safe id used in asset URLs (`/api/assets/<module>/…`) |
| `lessons[].slug` | yes | Stable id for the lesson (used in routes and saved work) |
| `lessons[].title` | yes | Display title |
| `lessons[].day` | yes | Groups lessons into days in the picker |
| `lessons[].html` / `css` / `js` | no | Source file paths, relative to the course root |
| `lessons[].variant` + `step` | no | Truncation (see below) |
| `lessons[].break` | no | `{find, replace}` injected into the rendered JS for fix-it lessons |

Unknown fields are rejected, so typos surface as errors instead of silent no-ops.

## Transforms

Lessons are **pre-rendered at seed time**: transforms run once and the final
HTML/CSS/JS is stored per slug, so the runtime just reads rows.

### Cumulative build-up (`variant: "sectioned"`)

With `variant: "sectioned"` and `step: N`, the lesson keeps only the first `N`
of these top-level sections, letting one source file produce a build-up series:

1. `<header>`
2. `<section class="hero">`
3. `<section class="cards-section">`
4. `<footer>`

So `step: 1` shows just the header; `step: 4` shows the complete page.

### Fix-it bugs (`break`)

`break: {find, replace}` replaces the first occurrence of `find` in the rendered
JS with `replace`. Use it to ship a deliberately broken starter next to the
finished version — campers find and fix the bug.

## Assets

Any image/font file under the course directory (`.png`, `.svg`, `.woff2`, …) is
stored in the DB and served from `/api/assets/<module>/<path>` with long-lived
cache headers. The sandboxed preview loads them, and the IDE lists them in a
read-only `assets/` tree.

## Self-references

Relative `<link rel="stylesheet">` and `<script src>` in lesson HTML are
rewritten to the canonical editor filenames (`styles.css` / `script.js`) so the
preview applies the camper's CSS/JS.
