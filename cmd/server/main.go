package main

import (
	"bufio"
	"context"
	"encoding/json"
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
	"github.com/cptn73m0/openvpn-panel/internal/detect"
	"github.com/cptn73m0/openvpn-panel/internal/easyrsa"
	"github.com/cptn73m0/openvpn-panel/internal/gate"
	"github.com/cptn73m0/openvpn-panel/internal/installer"
	"github.com/cptn73m0/openvpn-panel/internal/middleware"
	"github.com/cptn73m0/openvpn-panel/internal/monitor"
	"github.com/cptn73m0/openvpn-panel/internal/pki"
	"github.com/cptn73m0/openvpn-panel/internal/service"
	"github.com/cptn73m0/openvpn-panel/internal/update"
	"github.com/cptn73m0/openvpn-panel/internal/ws"
	"golang.org/x/crypto/bcrypt"
)

var Version = "dev"

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	access := flag.String("access", "local", "who can reach the panel: local | direct | public (public needs HTTPS and passes the security gate)")
	tlsCert := flag.String("tls-cert", "", "TLS certificate (PEM) for public access")
	tlsKey := flag.String("tls-key", "", "TLS private key (PEM) for public access")
	publicHost := flag.String("public-host", "", "public hostname the TLS certificate must cover")
	showVersion := flag.Bool("version", false, "print the version and exit")
	updateRepo := flag.String("update-repo", update.DefaultRepo, "GitHub owner/name used by the update check")
	helperMode := flag.Bool("pki-helper", false, "run the privileged certificate helper (root service; see -install-managed)")
	helperConf := flag.String("pki-helper-config", "/etc/ovpn-panel/pki-helper.conf", "pki-helper: its root-owned config file")
	selftest := flag.Bool("pki-selftest", false, "prove issue/revoke/CRL work with this Easy-RSA on a throwaway PKI (changes nothing real)")
	easyrsaPath := flag.String("easyrsa-dir", "", "pki-selftest: directory containing the easyrsa script")
	installManaged := flag.Bool("install-managed", false, "enable issuing and revoking certificates through a privileged helper (runs the self-test first)")
	helperSocket := flag.String("pki-helper-socket", "/run/ovpn-panel-pki/pki.sock", "socket of the certificate helper")
	detectOnly := flag.Bool("detect", false, "print what was detected about the local OpenVPN installation (read-only) and exit")
	gateOnly := flag.Bool("security-gate", false, "evaluate the public-access security gate, print the result and exit (code 1 if it fails)")
	installMode := flag.Bool("install", false, "run the guided Linux installer")
	rollback := flag.Bool("install-rollback", false, "undo the changes recorded by the installer (all, or one by one)")
	installAccess := flag.Bool("install-access", false, "review or change who can reach the panel (public access is gated)")
	installUpdate := flag.Bool("install-update", false, "install a newer, verified release (downloads the latest unless -update-file is given)")
	updateFile := flag.String("update-file", "", "install-update: use this binary instead of downloading")
	updateSHA := flag.String("update-sha256", "", "install-update: expected SHA-256 of -update-file")
	updateUnsigned := flag.Bool("update-allow-unsigned", false, "install-update: accept a release this build cannot authenticate")
	installUpdater := flag.Bool("install-updater", false, "install the root update unit that lets Settings start a verified update")
	updateRun := flag.Bool("update-run-request", false, "run a pending update request (started by the ovpn-panel-update unit)")
	updateForce := flag.Bool("update-force", false, "install-update: allow reinstalling the same or an older version")
	assumeYes := flag.Bool("yes", false, "installer: take the recommended answer to every question (never accepts risky defaults)")
	dbPath := flag.String("db", "panel.db", "path to sqlite database")
	pkiDir := flag.String("pki", "pki", "path to pki directory")
	pkiMode := flag.String("pki-mode", "", "CA handling: readonly | managed | new (default: saved setup choice, else managed if a CA exists, else readonly)")
	statusFile := flag.String("status", "", "path to openvpn status file")
	mgmtAddr := flag.String("mgmt", "127.0.0.1:7505", "openvpn management address")
	jwtSecret := flag.String("jwt-secret", "", "jwt signing secret")
	caPass := flag.String("ca-pass", "", "ca key passphrase")
	webDir := flag.String("web", "web/dist", "frontend dist directory")
	configPath := flag.String("config", "", "config file path")
	createAdmin := flag.String("create-admin", "", "create admin user: username:password")
	serviceMode := flag.String("service", "", "manage windows service: install | remove")
	flag.Parse()
	// Values that only come from the config file (written by the installer).
	var easyrsaDir, serverCertName, installedBy string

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
		"pki_mode":   pkiMode,
		"access":     access,
		"tls_cert":   tlsCert,
		"tls-cert":   tlsCert,
		"tls_key":    tlsKey,
		"tls-key":    tlsKey,
		"public_host": publicHost,
		"update_repo": updateRepo,
		"update-repo": updateRepo,
		"easyrsa_pki_dir":  &easyrsaDir,
		"server_cert_name": &serverCertName,
		"installed_by":     &installedBy,
		"pki_helper_socket": helperSocket,
		"pki-helper-socket": helperSocket,
		"pki-mode":   pkiMode,
		"web":        webDir,
	}
	loadConfig(*configPath, cfg)

	if *configPath != "" {
		resolvePaths(dbPath, pkiDir, statusFile)
	}

	if *showVersion {
		fmt.Println(Version)
		return
	}
	if *detectOnly {
		json.NewEncoder(os.Stdout).Encode(detect.Run(detect.Options{}))
		return
	}
	if *helperMode {
		runHelper(*helperConf)
		return
	}
	if *selftest {
		runSelftest(*easyrsaPath)
		return
	}
	if *installUpdater {
		if err := installer.EnableUpdater(installer.NewEnv(*assumeYes)); err != nil {
			log.Fatalf("installer: %v", err)
		}
		return
	}
	if *updateRun {
		if err := installer.RunUpdateRequest(installer.NewEnv(true), update.DefaultPaths); err != nil {
			log.Fatalf("update: %v", err)
		}
		return
	}
	if *installManaged {
		runInstallManaged(*assumeYes)
		return
	}
	if *installMode || *rollback || *installAccess || *installUpdate {
		runInstaller(*installMode, *rollback, *installAccess, *installUpdate, *assumeYes, installer.UpdateOptions{
			File: *updateFile, SHA256: *updateSHA, AllowUnsigned: *updateUnsigned, Force: *updateForce, Repo: *updateRepo,
		})
		return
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
	if _, err := os.Stat(*helperSocket); err == nil || strings.HasPrefix(*helperSocket, "/run/") {
		pk.HelperSocket = *helperSocket
	}
	applyPKIMode(pk, store, *pkiMode, *caPass)
	seedFromConfig(store, pk, easyrsaDir, serverCertName, installedBy, *statusFile)
	fmt.Println("OVPN Panel", Version)
	fmt.Println("PKI mode:", pk.Mode())

	// The watcher always exists so the setup wizard can point it at a file later.
	if *statusFile == "" {
		if saved, err := store.SettingsGet("status_file"); err == nil {
			*statusFile = saved
		}
	}
	watcher := monitor.NewStatusFileWatcher(*statusFile, 5*time.Second)
	if *statusFile != "" {
		watcher.Start()
		fmt.Println("status file watcher started:", *statusFile)
	}

	if *gateOnly {
		res := gate.Evaluate(gate.Inputs{Store: store, TLSCertPath: *tlsCert, TLSKeyPath: *tlsKey, Hostname: *publicHost})
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(res)
		if !res.Pass {
			os.Exit(1)
		}
		return
	}

	// Keep connection history and traffic samples so the graphs have data.
	go monitor.NewRecorder(store, watcher).Run(context.Background())

	plan := planListen(*access, *addr, *tlsCert, *tlsKey, *publicHost, store)
	if plan.Note != "" {
		log.Println(plan.Note)
	}
	*addr = plan.Addr

	hub := ws.NewHub()
	go hub.Run()

	if !update.ValidRepo(*updateRepo) {
		log.Fatalf("invalid -update-repo %q (expected owner/name)", *updateRepo)
	}
	checker := update.NewChecker(*updateRepo, Version)
	go autoUpdateCheck(store, checker)

	r := api.SetupRouter(store, pk, watcher, hub, *mgmtAddr, Version, api.RouterOptions{TLS: plan.TLS, Updates: checker})
	r.GET("/ws", hub.GinHandler)
	serveWeb(r, *webDir)

	if service.IsWindowsService() {
		var srv *http.Server
		service.RunAsService("OVPNPanel",
			func() error {
				srv = newServer(plan, r)
				go func() {
					if err := serve(srv, plan, *tlsCert, *tlsKey); err != nil && err != http.ErrServerClosed {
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

	fmt.Println("listening on", *addr, map[bool]string{true: "(https)", false: "(http)"}[plan.TLS])
	if err := serve(newServer(plan, r), plan, *tlsCert, *tlsKey); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

// autoUpdateCheck looks for a new release once a day, but only when an admin switched
// "check for updates" on in Settings. It never installs anything.
func autoUpdateCheck(store *db.Store, c *update.Checker) {
	for {
		time.Sleep(time.Minute)
		if on, _ := store.SettingsGet("update_check"); on == "on" && time.Since(c.Last().CheckedAt) > 24*time.Hour {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			c.Check(ctx)
			cancel()
		}
		time.Sleep(59 * time.Minute)
	}
}

// seedFromConfig applies installer-provided settings and keeps the certificate inventory
// of an existing Easy-RSA PKI fresh. It only reads the PKI.
func seedFromConfig(store *db.Store, pk *pki.PKI, pkiDir, serverCert, installedBy, statusFile string) {
	if serverCert != "" {
		store.SettingsSet("server_cert_name", serverCert)
	}
	if statusFile != "" {
		store.SettingsSet("status_file", statusFile)
	}
	if installedBy != "" && !store.SetupIsFinished() {
		store.SetupSetFinished("installer", map[string]any{"status_file": statusFile, "pki_dir": pkiDir})
	}
	if pkiDir == "" {
		return
	}
	store.SettingsSet("easyrsa_pki_dir", pkiDir)
	go func() {
		warned := false
		for {
			var added, updated int
			var err error
			if ext := pk.External(); ext != nil {
				// In Easy-RSA mode the helper reads the PKI (the panel user may not).
				var entries []pki.IndexEntry
				if entries, err = ext.Inventory(); err == nil {
					added, updated, err = api.SyncEntries(store, entries)
				}
			} else {
				added, updated, err = api.SyncInventory(store, pkiDir)
			}
			if err != nil {
				if !warned {
					log.Printf("certificate inventory: %v", err)
					warned = true
				}
			} else {
				warned = false
				if added+updated > 0 {
					log.Printf("certificate inventory synced: %d new, %d updated", added, updated)
				}
			}
			time.Sleep(5 * time.Minute)
		}
	}()
}

// applyPKIMode decides how the panel treats the CA. A CA is never created unless
// "new" was chosen explicitly (flag/config or the setup wizard).
func applyPKIMode(pk *pki.PKI, store *db.Store, flagValue, passphrase string) {
	value, explicit := flagValue, flagValue != ""
	if value == "" {
		if saved, err := store.SettingsGet("pki_mode"); err == nil {
			value = saved
		}
	}
	if value == "" {
		// Legacy/auto: use an existing CA, otherwise stay read-only.
		if pk.CAExists() {
			value = string(pki.ModeManaged)
		} else {
			value = string(pki.ModeReadOnly)
		}
	}

	mode, ok := pki.ParseMode(value)
	if !ok {
		log.Fatalf("invalid pki mode %q (use readonly, managed, new or easyrsa)", value)
	}
	if mode == pki.ModeEasyRSA {
		// The helper may start after the panel: never fail hard, stay read-only until it answers.
		if err := pk.UseExternal(easyrsa.NewClient(pk.HelperSocket)); err != nil {
			log.Printf("certificate helper unavailable, staying read-only: %v", err)
			pk.Apply(pki.ModeReadOnly, "")
			go retryHelper(pk)
		}
		return
	}
	if mode == pki.ModeNew && pk.CAExists() {
		// "new" already happened on an earlier start: just load that CA.
		mode = pki.ModeManaged
	}
	if err := pk.Apply(mode, passphrase); err != nil {
		if explicit {
			log.Fatalf("pki (%s): %v", mode, err)
		}
		log.Printf("pki (%s) unavailable, continuing read-only: %v", mode, err)
		pk.Apply(pki.ModeReadOnly, "")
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
// retryHelper reconnects to the certificate helper after a slow start, but only while the
// panel is still read-only because of it.
func retryHelper(pk *pki.PKI) {
	for i := 0; i < 60; i++ {
		time.Sleep(10 * time.Second)
		if pk.Mode() != pki.ModeReadOnly {
			return
		}
		if err := pk.UseExternal(easyrsa.NewClient(pk.HelperSocket)); err == nil {
			log.Println("certificate helper connected")
			return
		}
	}
}
