# --- Build Go ---
FROM golang:1.23.12-bookworm AS build
ARG APP_VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.appVersion=${APP_VERSION}" -o /out/server .

# --- Build CSS (Tailwind v4, no CDN at runtime) ---
FROM --platform=$BUILDPLATFORM node:22-alpine AS css
WORKDIR /src
COPY static/ ./static/
COPY templates/ ./templates/
RUN npm init -y >/dev/null \
 && npm install --no-audit --no-fund @tailwindcss/cli@4.3.5 tailwindcss@4.3.5 \
 && npx tailwindcss -i static/css/tailwind.input.css -o /out/tailwind.css --minify

# --- Runtime: Ubuntu 24.04 (for nsenter, apt-utils) ---
FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y \
    ca-certificates \
    curl \
    util-linux \
    procps \
    apt-utils \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/server ./server
COPY templates/ ./templates/
COPY static/ ./static/
COPY --from=css /out/tailwind.css ./static/css/tailwind.css
COPY icons/ ./icons/
COPY public/ ./public/
EXPOSE 5000
CMD ["./server"]
