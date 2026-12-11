package main

import (
	"log"

	"github.com/cptn73m0/openvpn-panel/internal/installer"
)

func runInstaller(install, rollback, access, doUpdate, yes bool, uo installer.UpdateOptions) {
	env := installer.NewEnv(yes)
	var err error
	switch {
	case rollback:
		err = installer.Rollback(env)
	case doUpdate:
		err = installer.Update(env, uo)
	case access:
		err = installer.SetAccess(env)
	case install:
		err = installer.Install(env)
	}
	if err != nil {
		log.Fatalf("installer: %v", err)
	}
}

func runInstallManaged(yes bool) {
	if err := installer.EnableManaged(installer.NewEnv(yes)); err != nil {
		log.Fatalf("installer: %v", err)
	}
}
