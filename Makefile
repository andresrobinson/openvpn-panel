.PHONY: all build build-server build-auth-verify run clean embed linux

all: build

BIN_DIR = bin
SERVER_BIN = $(BIN_DIR)/ovpn-panel-server
AUTH_BIN = $(BIN_DIR)/auth-verify

build: build-server build-auth-verify

build-server:
	go build -o $(SERVER_BIN) ./cmd/server

build-auth-verify:
	go build -o $(AUTH_BIN) ./cmd/auth-verify

run: build-server
	$(SERVER_BIN) -addr 127.0.0.1:8080 -db panel.db -pki pki -jwt-secret "change-me-in-production"

run-with-status: build-server
	$(SERVER_BIN) -addr 127.0.0.1:8080 -db panel.db -pki pki -status /var/log/openvpn/status.log -mgmt 127.0.0.1:7505 -jwt-secret "change-me-in-production"

clean:
	rm -rf $(BIN_DIR) panel.db pki

test:
	go test ./...

lint:
	go vet ./...

deps:
	go mod tidy

web:
	cd web && npm install && npm run build

docker:
	docker build -t ovpn-panel .

# Copy the built frontend into the server so the binary is self-contained.
embed: web
	mkdir -p cmd/server/webdist
	cp -r web/dist/* cmd/server/webdist/

# Self-contained Linux binary (web UI embedded) for the guided installer.
linux: embed
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o $(BIN_DIR)/ovpn-panel-linux-amd64 ./cmd/server
