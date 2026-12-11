package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/easyrsa"
)

// runHelper is the privileged certificate service. It is started by systemd as root with a
// root-owned config, and serves only the panel's own user over a Unix socket.
func runHelper(confPath string) {
	if os.Geteuid() != 0 {
		log.Fatal("the certificate helper must run as root")
	}
	cfg, err := easyrsa.LoadConfig(confPath)
	if err != nil {
		log.Fatalf("pki-helper config: %v", err)
	}
	h := easyrsa.NewHelper(cfg)
	for _, c := range h.Status() {
		log.Printf("check %-20s ok=%v %s", c.Name, c.OK, c.Detail)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Easy-RSA CRLs last 180 days and OpenVPN rejects everyone once one expires: renew early.
	go h.Maintain(ctx, 6*time.Hour, 45*24*time.Hour, log.Printf)
	log.Println("pki-helper listening on", cfg.SocketPath)
	if err := h.Serve(ctx); err != nil {
		log.Fatalf("pki-helper: %v", err)
	}
}

// runSelftest exercises issue, profile, revoke and CRL publishing on a throwaway PKI.
func runSelftest(dir string) {
	if dir == "" {
		log.Fatal("-easyrsa-dir is required")
	}
	checks, err := easyrsa.Selftest(dir, nil)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(checks)
	if err != nil {
		fmt.Fprintln(os.Stderr, "SELF-TEST FAILED:", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "self-test passed: issue, profile, revoke and CRL publishing all work with this Easy-RSA")
}
