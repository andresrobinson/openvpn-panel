// release-sign creates keys and signs release checksums with Ed25519.
//
//	release-sign keygen            prints a private key (keep secret) and the public key (embed in builds)
//	release-sign sign checksums.txt   reads the private key from RELEASE_SIGNING_KEY, writes checksums.txt.sig
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: release-sign keygen | sign <file>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		fmt.Println("PRIVATE (store as the RELEASE_SIGNING_KEY secret, never commit):")
		fmt.Println(base64.StdEncoding.EncodeToString(priv))
		fmt.Println("PUBLIC (store as the RELEASE_PUBLIC_KEY variable; built into the panel):")
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
	case "sign":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: release-sign sign <file>")
			os.Exit(2)
		}
		raw, err := base64.StdEncoding.DecodeString(os.Getenv("RELEASE_SIGNING_KEY"))
		if err != nil || len(raw) != ed25519.PrivateKeySize {
			fmt.Fprintln(os.Stderr, "RELEASE_SIGNING_KEY missing or invalid")
			os.Exit(1)
		}
		msg, err := os.ReadFile(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(raw), msg))
		if err := os.WriteFile(os.Args[2]+".sig", []byte(sig), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		os.Exit(2)
	}
}
