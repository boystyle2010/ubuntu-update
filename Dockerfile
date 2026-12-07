# --- Build Go ---
FROM golang:1.23.12-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/server .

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
# HOST MODE: container runs privileged + pid: host (see docker-compose.yml)
# so it can use `nsenter --target 1 ... apt-get` and update the real host.
EXPOSE 5000
CMD ["./server"]
