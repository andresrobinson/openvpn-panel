package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/cptn73m0/openvpn-panel/internal/db"
	"github.com/cptn73m0/openvpn-panel/internal/gate"
)

// listenPlan is the outcome of the access-mode decision.
type listenPlan struct {
	Addr string
	TLS  bool
	Note string // why the requested mode was not honoured, if it was not
}

// planListen turns the requested access mode into a safe listener:
//
//	local  - loopback only (default); reach it through a local proxy or SSH tunnel
//	direct - plain HTTP on the given address; the person must restrict it with a firewall
//	public - HTTPS on the given address, only if the ASVS-based gate passes; otherwise
//	         the panel stays local and says what is missing
func planListen(access, addr, certPath, keyPath, hostname string, store *db.Store) listenPlan {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		log.Fatalf("invalid -addr %q: %v", addr, err)
	}
	local := listenPlan{Addr: net.JoinHostPort("127.0.0.1", port)}

	switch strings.ToLower(access) {
	case "", "local":
		if host != "" && host != "127.0.0.1" && host != "localhost" && host != "::1" {
			local.Note = fmt.Sprintf("access mode is local: ignoring non-loopback address %q", host)
		} else if host == "" {
			local.Note = "access mode is local: listening on 127.0.0.1 only"
		}
		return local
	case "direct":
		log.Printf("WARNING: direct access serves plain HTTP on %s; restrict it with a firewall rule for a trusted source", addr)
		return listenPlan{Addr: addr}
	case "public":
		res := gate.Evaluate(gate.Inputs{Store: store, TLSCertPath: certPath, TLSKeyPath: keyPath, Hostname: hostname})
		if !res.Pass {
			local.Note = "public access REFUSED, staying on 127.0.0.1. Missing:\n  - " + strings.Join(res.Missing, "\n  - ")
			return local
		}
		return listenPlan{Addr: addr, TLS: true}
	default:
		log.Fatalf("invalid -access %q (use local, direct or public)", access)
	}
	return local
}

func newServer(p listenPlan, h http.Handler) *http.Server {
	srv := &http.Server{
		Addr: p.Addr, Handler: h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if p.TLS {
		srv.TLSConfig = &tls.Config{MinVersion: gate.MinTLSVersion}
	}
	return srv
}

func serve(srv *http.Server, p listenPlan, cert, key string) error {
	if p.TLS {
		return srv.ListenAndServeTLS(cert, key)
	}
	return srv.ListenAndServe()
}
