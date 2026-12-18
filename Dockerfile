# --- Build Go ---
FROM golang:1.27.5-bookworm AS build
ARG APP_VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.appVersion=${APP_VERSION}" -o /out/server .

# --- Build CSS (Tailwind v4, no CDN at runtime) ---
FROM --platform=$BUILDPLATFORM node:24-alpine AS css
WORKDIR /src
COPY static/ ./static/
COPY templates/ ./templates/
RUN npm init -y >/dev/null \
 && npm install --no-audit --no-fund @tailwindcss/cli@4.3.5 tailwindcss@4.3.5 \
 && npx tailwindcss -i static/css/tailwind.input.css -o /out/tailwind.css --minify

# --- Runtime: Ubuntu 26.04 LTS (for nsenter, apt-utils) ---
FROM ubuntu:26.04
ARG APP_VERSION=dev
# The ubuntu base image labels its own version (26.04); override it so update
# checkers (AppManager Pro, Watchtower...) see the app version and the source repo.
LABEL org.opencontainers.image.title="Ubuntu Update" \
      org.opencontainers.image.description="Check and install Ubuntu Server host updates from a web UI" \
      org.opencontainers.image.version="${APP_VERSION}" \
      org.opencontainers.image.ref.name="ubuntu-update" \
      org.opencontainers.image.source="https://github.com/boystyle2010/ubuntu-update" \
      org.opencontainers.image.url="https://github.com/boystyle2010/ubuntu-update" \
      org.opencontainers.image.licenses="MIT"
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
