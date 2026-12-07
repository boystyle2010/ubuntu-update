# --- Build Go ---
FROM golang:1.23.12-bookworm AS build
ARG APP_VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.appVersion=${APP_VERSION}" -o /out/server .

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
COPY icons/ ./icons/
COPY public/ ./public/
EXPOSE 5000
CMD ["./server"]
