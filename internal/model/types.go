package model

type AdminUser struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	TotpSecret   string `json:"-"`
	Role         string `json:"role"`
	CreatedAt    string `json:"created_at"`
}

type VpnUser struct {
	ID         int    `json:"id"`
	CommonName string `json:"common_name"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Email      string `json:"email,omitempty"`
	Enabled    bool   `json:"enabled"`
	CreatedAt  string `json:"created_at"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type Certificate struct {
	ID              int    `json:"id"`
	UserID          int    `json:"user_id"`
	SerialHex       string `json:"serial_hex"`
	Type            string `json:"type"`
	Status          string `json:"status"`
	IssuedAt        string `json:"issued_at"`
	ExpiresAt       string `json:"expires_at"`
	FingerprintSHA256 string `json:"fingerprint_sha256,omitempty"`
}

type Connection struct {
	ID               int    `json:"id"`
	UserID           int    `json:"user_id"`
	CommonName       string `json:"common_name"`
	VirtualAddr      string `json:"virtual_addr,omitempty"`
	RealAddr         string `json:"real_addr,omitempty"`
	ConnectedAt      string `json:"connected_at"`
	DisconnectedAt   string `json:"disconnected_at,omitempty"`
	BytesIn          int64  `json:"bytes_in"`
	BytesOut         int64  `json:"bytes_out"`
	DurationSeconds  int    `json:"duration_seconds,omitempty"`
}

type ActiveConnection struct {
	CommonName  string `json:"common_name"`
	RealAddr    string `json:"real_addr"`
	VirtualAddr string `json:"virtual_addr"`
	BytesIn     int64  `json:"bytes_in"`
	BytesOut    int64  `json:"bytes_out"`
	ConnectedSince string `json:"connected_since"`
	Username    string `json:"username"`
	ClientID    int    `json:"client_id"`
	Cipher      string `json:"cipher"`
}

type TrafficSample struct {
	ID          int    `json:"id"`
	ConnectionID int   `json:"connection_id"`
	UserID      int    `json:"user_id"`
	Timestamp   string `json:"ts"`
	BytesIn     int64  `json:"bytes_in"`
	BytesOut    int64  `json:"bytes_out"`
}

type ServerInfo struct {
	Version    string `json:"version"`
	Uptime     int    `json:"uptime"`
	Clients    int    `json:"clients"`
	Status     string `json:"status"`
}

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	TotpCode string `json:"totp_code,omitempty"`
}

type CreateUserRequest struct {
	CommonName string `json:"common_name" binding:"required"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Email      string `json:"email"`
	ExpiresAt  string `json:"expires_at"`
	Notes      string `json:"notes"`
}

type Settings struct {
	ServerHost string `json:"server_host"`
	ServerPort int    `json:"server_port"`
	Protocol   string `json:"protocol"`
	DnsServers string `json:"dns_servers"`
}