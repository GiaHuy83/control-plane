# Stage 1: Build static Go binary
FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/control-plane ./cmd/server

# Stage 2: Minimal stateless runtime image
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/control-plane /app/control-plane
COPY AI_GUIDE.md /app/AI_GUIDE.md
COPY MCP_GUIDE.md /app/MCP_GUIDE.md
COPY migrations /app/migrations

ENV PORT=8090
EXPOSE 8090
ENTRYPOINT ["/app/control-plane"]
