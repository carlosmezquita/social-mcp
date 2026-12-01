FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/social-mcp ./cmd/server

# Export a native Linux binary with docker build --target binary --output type=local,dest=bin .
FROM scratch AS binary
COPY --from=build /out/social-mcp /

FROM alpine:3.23 AS demo
RUN apk add --no-cache caddy curl python3 tzdata
WORKDIR /demo
COPY --from=build /out/social-mcp /usr/local/bin/social-mcp
COPY deployments/Caddyfile deployments/Caddyfile
COPY tests/smoke.py tests/smoke.py
USER 65534:65534
ENTRYPOINT ["python3", "-u", "tests/smoke.py", "--binary", "/usr/local/bin/social-mcp"]
