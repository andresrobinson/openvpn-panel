//go:build windows

package service

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	Name        = "OVPNPanel"
	DisplayName = "OVPN Panel"
	Description = "OpenVPN management web panel"
)

func Install(configPath string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager: %w", err)
	}
	defer m.Disconnect()

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}

	s, err := m.CreateService(Name, exe, mgr.Config{
		StartType:   mgr.StartAutomatic,
		DisplayName: DisplayName,
		Description: Description,
	}, "-config", configPath)
	if err != nil {
		return fmt.Errorf("create service: %w", err)
	}
	defer s.Close()

	if err := s.Start("-config", configPath); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	return nil
}

func Remove() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to service manager: %w", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(Name)
	if err != nil {
		return fmt.Errorf("open service: %w", err)
	}
	defer s.Close()

	if err := s.Delete(); err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	return nil
}

type PanelService struct {
	Start func() error
	Stop  func()
}

func (ps *PanelService) Execute(args []string, r <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	if err := ps.Start(); err != nil {
		return false, 1
	}
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				ps.Stop()
				return false, 0
			}
		}
	}
}

func RunAsService(serviceName string, start func() error, stop func()) {
	ok, err := svc.IsWindowsService()
	if err != nil {
		log.Fatalf("service check: %v", err)
	}
	if !ok {
		return
	}
	ps := &PanelService{Start: start, Stop: stop}
	if err := svc.Run(serviceName, ps); err != nil {
		log.Fatalf("service run: %v", err)
	}
	os.Exit(0)
}

func IsWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return ok && err == nil
}

func DiscoverConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	cfg := filepath.Join(dir, "panel.conf")
	if _, err := os.Stat(cfg); err == nil {
		return cfg
	}

	lower := strings.ToLower(cfg)
	if _, err := os.Stat(lower); err == nil {
		return lower
	}
	return ""
}