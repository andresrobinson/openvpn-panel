.PHONY: all build build-server build-auth-verify run clean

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
	$(SERVER_BIN) -addr :8080 -db panel.db -pki pki -jwt-secret "change-me-in-production"

run-with-status: build-server
	$(SERVER_BIN) -addr :8080 -db panel.db -pki pki -status /var/log/openvpn/status.log -mgmt 127.0.0.1:7505 -jwt-secret "change-me-in-production"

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