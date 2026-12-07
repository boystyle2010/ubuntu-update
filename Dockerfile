# --- Build Go ---
FROM golang:1.23-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/server .

# --- Runtime: Ubuntu 24.04 (để có nsenter, apt-utils) ---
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
# HOST MODE: container chạy privileged + pid: host (xem docker-compose.yml)
# để dùng `nsenter --target 1 ... apt-get` và cập nhật máy host thật.
EXPOSE 5000
CMD ["./server"]
