# syntax=docker/dockerfile:1
#
# Single image: the Go binary embeds the built web app (served as an SPA) and
# a neutral sample course (api/internal/seed/source, used by `app seed`). Build
# context is the repo root. Operators ship their own course at runtime by
# pointing SEED_SOURCE_DIR at a mounted directory — no rebuild needed.

# --- build the web app ---
FROM node:20-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build   # -> /web/dist

# --- build the Go binary (with web + lessons embedded) ---
FROM golang:1.25-alpine AS api
WORKDIR /src/api
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
# Embedded web root: replace the dev placeholder with the real build.
RUN rm -rf cmd/api/webroot && mkdir -p cmd/api/webroot
COPY --from=web /web/dist/ ./cmd/api/webroot/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/api

# --- runtime ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/app /app
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app"]
CMD ["serve"]
