# Windows Server MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a native Windows Server CLI that installs Xray-core, manages a Windows service, creates VLESS Reality TCP profiles, and prints Happ-compatible links.

**Architecture:** Add an isolated Go module under `windows/xrayebator-windows` so Linux Bash functionality remains untouched. The CLI stores generated state in `C:\ProgramData\Xrayebator` and uses Windows built-in tools for service and firewall management.

**Tech Stack:** Go standard library, Xray-core Windows release ZIP, `sc.exe`, `netsh advfirewall`, GitHub Actions for Windows binary builds.

---

### Task 1: CLI Foundation

**Files:**
- Create: `windows/xrayebator-windows/go.mod`
- Create: `windows/xrayebator-windows/main.go`

- [ ] Implement argument parsing for `install`, `add`, `link`, `status`, `uninstall`.
- [ ] Implement default paths and common helpers.
- [ ] Implement profile metadata structs and JSON read/write helpers.

### Task 2: Xray Install and Service

**Files:**
- Modify: `windows/xrayebator-windows/main.go`

- [ ] Download `Xray-windows-64.zip` from the latest Xray-core release.
- [ ] Extract `xray.exe`, `geoip.dat`, and `geosite.dat`.
- [ ] Create or update the `XrayebatorXray` Windows service via `sc.exe`.
- [ ] Start, stop, restart, and query the service.

### Task 3: Profile and Link Generation

**Files:**
- Modify: `windows/xrayebator-windows/main.go`

- [ ] Generate and persist Reality keys.
- [ ] Generate profile UUID and short ID.
- [ ] Rewrite the complete Xray config from profile metadata.
- [ ] Open the profile port in Windows Firewall.
- [ ] Print Happ-compatible `vless://` links.

### Task 4: Documentation and Builds

**Files:**
- Create: `windows/README.md`
- Create: `.github/workflows/windows-build.yml`
- Modify: `README.md`

- [ ] Document Windows VPS usage and command examples.
- [ ] Add a GitHub Actions workflow that builds `xrayebator-windows.exe`.
- [ ] Add a short Windows section to the main README.

### Task 5: Verification

**Files:**
- All changed files.

- [ ] Run `gofmt`.
- [ ] Run `go test ./...` if Go is available locally.
- [ ] Build `xrayebator-windows.exe` locally if Go is available locally.
- [ ] Commit and push branch `windows-server-mvp`.
