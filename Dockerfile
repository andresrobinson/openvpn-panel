# Build stage
FROM golang:1.22-alpine AS builder
RUN apk add --no-cache git nodejs npm
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /out/server ./cmd/server
RUN go build -o /out/auth-verify ./cmd/auth-verify

# Frontend
WORKDIR /app/web
RUN npm install && npm run build

# Runtime stage
FROM alpine:3.20
RUN apk add --no-cache openvpn ca-certificates tzdata
RUN mkdir -p /opt/ovpn-panel/bin /opt/ovpn-panel/pki /opt/ovpn-panel/web

COPY --from=builder /out/server /opt/ovpn-panel/bin/
COPY --from=builder /out/auth-verify /opt/ovpn-panel/bin/
COPY --from=builder /app/web/dist /opt/ovpn-panel/web/

EXPOSE 8080
VOLUME ["/opt/ovpn-panel/pki", "/opt/ovpn-panel/data"]

ENV JWT_SECRET=""
ENV CA_PASSPHRASE=""

WORKDIR /opt/ovpn-panel
# In a container the published port must be reachable from outside: restrict it with your own network rules.
CMD ["/opt/ovpn-panel/bin/server", "-access", "direct", "-addr", ":8080", "-db", "data/panel.db", "-pki", "pki"]