package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/cptn73m0/openvpn-panel/internal/api"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "panel.db", "path to sqlite database")
	pkiDir := flag.String("pki", "pki", "path to pki directory")
	statusFile := flag.String("status", "", "path to openvpn status file")
	mgmtAddr := flag.String("mgmt", "127.0.0.1:7505", "openvpn management address")
	jwtSecret := flag.String("jwt-secret", "", "jwt signing secret")
	caPass := flag.String("ca-pass", "", "ca key passphrase")
	flag.Parse()

	if *jwtSecret == "" {
		s := os.Getenv("JWT_SECRET")
		if s == "" {
			log.Fatal("jwt-secret or JWT_SECRET env required")
		}
		*jwtSecret = s
	}
	middleware.SetJWTSecret(*jwtSecret)

	if *caPass == "" {
		*caPass = os.Getenv("CA_PASSPHRASE")
	}

	store, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()

	pk := pki.NewPKI(*pkiDir)
	if err := pk.LoadOrCreateCA(*caPass); err != nil {
		log.Fatalf("pki: %v", err)
	}
	fmt.Println("CA loaded/created:", filepath.Join(*pkiDir, "ca.crt"))

	var watcher *monitor.StatusFileWatcher
	if *statusFile != "" {
		watcher = monitor.NewStatusFileWatcher(*statusFile, 5)
		watcher.Start()
		fmt.Println("status file watcher started:", *statusFile)
	}

	hub := ws.NewHub()
	go hub.Run()

	r := api.SetupRouter(store, pk, watcher, hub, *mgmtAddr)
	r.GET("/ws", hub.GinHandler)

	if err := r.Run(*addr); err != nil {
		log.Fatalf("serve: %v", err)
	}
}