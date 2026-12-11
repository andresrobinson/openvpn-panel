package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/api"
	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/service"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
	"golang.org/x/crypto/bcrypt"
)

var Version = "dev"

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "panel.db", "path to sqlite database")
	pkiDir := flag.String("pki", "pki", "path to pki directory")
	statusFile := flag.String("status", "", "path to openvpn status file")
	mgmtAddr := flag.String("mgmt", "127.0.0.1:7505", "openvpn management address")
	jwtSecret := flag.String("jwt-secret", "", "jwt signing secret")
	caPass := flag.String("ca-pass", "", "ca key passphrase")
	webDir := flag.String("web", "web/dist", "frontend dist directory")
	configPath := flag.String("config", "", "config file path")
	createAdmin := flag.String("create-admin", "", "create admin user: username:password")
	serviceMode := flag.String("service", "", "manage windows service: install | remove")
	flag.Parse()

	cfg := map[string]*string{
		"addr":       addr,
		"db":         dbPath,
		"pki":        pkiDir,
		"status":     statusFile,
		"mgmt":       mgmtAddr,
		"jwt_secret": jwtSecret,
		"jwt-secret": jwtSecret,
		"ca_pass":    caPass,
		"ca-pass":    caPass,
		"web":        webDir,
	}
	loadConfig(*configPath, cfg)

	if *configPath != "" {
		resolvePaths(dbPath, pkiDir, statusFile)
	}

	if *createAdmin != "" {
		// Prefer "-create-admin username" with ADMIN_PASSWORD set, so the password stays out of the process list.
		username, password, ok := strings.Cut(*createAdmin, ":")
		if !ok {
			password = os.Getenv("ADMIN_PASSWORD")
		}
		if username == "" || password == "" {
			log.Fatal("-create-admin requires username:password, or username with ADMIN_PASSWORD set")
		}
		os.MkdirAll(filepath.Dir(*dbPath), 0700)
		store, err := db.Open(*dbPath)
		if err != nil {
			log.Fatalf("db: %v", err)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			log.Fatalf("hash: %v", err)
		}
		if _, err := store.AdminCreate(username, string(hash)); err != nil {
			log.Fatalf("create admin: %v", err)
		}
		fmt.Println("admin user created:", username)
		os.Exit(0)
	}

	switch *serviceMode {
	case "install":
		if err := service.Install(*configPath); err != nil {
			log.Fatalf("install service: %v", err)
		}
		fmt.Println("service installed")
		os.Exit(0)
	case "remove":
		if err := service.Remove(); err != nil {
			log.Fatalf("remove service: %v", err)
		}
		fmt.Println("service removed")
		os.Exit(0)
	case "":
	default:
		log.Fatalf("unknown service mode: %s", *serviceMode)
	}

	if *configPath == "" && service.IsWindowsService() {
		if p := service.DiscoverConfigPath(); p != "" {
			*configPath = p
			loadConfig(p, cfg)
			resolvePaths(dbPath, pkiDir, statusFile)
		}
	}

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
	fmt.Println("OVPN Panel", Version)
	fmt.Println("CA loaded/created:", filepath.Join(*pkiDir, "ca.crt"))

	var watcher *monitor.StatusFileWatcher
	if *statusFile != "" {
		watcher = monitor.NewStatusFileWatcher(*statusFile, 5)
		watcher.Start()
		fmt.Println("status file watcher started:", *statusFile)
	}

	hub := ws.NewHub()
	go hub.Run()

	r := api.SetupRouter(store, pk, watcher, hub, *mgmtAddr, Version)
	r.GET("/ws", hub.GinHandler)
	serveWeb(r, *webDir)

	if service.IsWindowsService() {
		var srv *http.Server
		service.RunAsService("OVPNPanel",
			func() error {
				srv = &http.Server{Addr: *addr, Handler: r}
				go func() {
					if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
						log.Printf("serve: %v", err)
					}
				}()
				fmt.Println("listening on", *addr)
				return nil
			},
			func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if srv != nil {
					srv.Shutdown(ctx)
				}
				hub.Close()
				store.Close()
			},
		)
		return
	}

	fmt.Println("listening on", *addr)
	if err := r.Run(*addr); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

func resolvePaths(dbPath, pkiDir, statusFile *string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	exeDir := filepath.Dir(exe)
	resolve := func(p *string) {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(exeDir, *p)
		}
	}
	resolve(dbPath)
	resolve(pkiDir)
	if *statusFile != "" {
		resolve(statusFile)
	}
}

func loadConfig(path string, targets map[string]*string) {
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		log.Printf("config: %v", err)
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val := strings.TrimSpace(kv[1])
		if t, ok := targets[key]; ok {
			*t = val
		}
	}
}