# Windows Server

For Linux see [Installation](installation.md).

A ready-made **setup.exe** installer for Windows Server is built automatically
by GitHub Actions on every push (and on manual `workflow_dispatch` runs).
Grab the artifact from the latest build or from a tagged release.

## What the installer does

- Installs `ovpn-panel.exe` (with the web UI embedded — a single self-contained
  binary) and `auth-verify.exe` to `C:\Program Files\OVPN Panel\`
- Generates a random JWT secret and writes `panel.conf`
- Registers and starts a **Windows service** named `OVPNPanel` (auto start)
- Creates the first admin account during the wizard
- Uninstall removes everything, including the service

## Building it yourself

```
# from a Windows machine with Go 1.22+ and Node 20+
cd web && npm ci && npm run build
mkdir -p ../cmd/server/webdist
copy /Y web\dist\* ..\cmd\server\webdist\
cd ..
go build -o bin\ovpn-panel.exe ./cmd/server
go build -o bin\auth-verify.exe ./cmd/auth-verify
# then compile install\panel.iss with Inno Setup 6
```

## Service commands

```
ovpn-panel.exe -service install -config "C:\Program Files\OVPN Panel\panel.conf"
ovpn-panel.exe -service remove
```

## First start

Once installed, open `http://localhost:8080` (the panel listens on loopback by default) and log in with the admin
credentials you picked during setup. Point the panel at your OpenVPN server in
Settings. For auth-user-pass support, reference the installed `auth-verify.exe`
in the OpenVPN config.
