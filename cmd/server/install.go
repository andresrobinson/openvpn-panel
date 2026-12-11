package main

import (
	"log"

	"github.com/cptn73m0/openvpn-panel/internal/installer"
)

func runInstaller(install, rollback, access, yes bool) {
	env := installer.NewEnv(yes)
	var err error
	switch {
	case rollback:
		err = installer.Rollback(env)
	case access:
		err = installer.SetAccess(env)
	case install:
		err = installer.Install(env)
	}
	if err != nil {
		log.Fatalf("installer: %v", err)
	}
}
