# Single-service image: builds the web app, then the Go server that serves it.
# Build context = repo root:  docker build -f backend/Dockerfile -t ramadan .
# Render: Root Directory empty, Dockerfile Path ./backend/Dockerfile
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# Firebase web config is baked in at build time. On Render, set these as env vars (they reach the build as ARGs).
ARG VITE_FIREBASE_API_KEY
ARG VITE_FIREBASE_AUTH_DOMAIN
ARG VITE_FIREBASE_PROJECT_ID
ARG VITE_FIREBASE_APP_ID
ARG VITE_DEFAULT_SLUG
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
COPY --from=web /web/dist /app/web
ENV WEB_DIR=/app/web
ENTRYPOINT ["/server"]
