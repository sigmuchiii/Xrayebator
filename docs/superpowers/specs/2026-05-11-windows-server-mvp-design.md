# Windows Server MVP Design

## Goal

Add a native Windows Server version of Xrayebator that installs and manages Xray-core on a Windows VPS and prints VLESS Reality links for clients such as Happ, v2rayN, and NekoBox.

## Scope

The first Windows version is a CLI, not a GUI. It does not try to run the existing Bash scripts on Windows. It creates a separate Windows implementation under `windows/xrayebator-windows` while leaving the Linux scripts unchanged.

## Commands

- `install`: download Xray-core for Windows, create `C:\ProgramData\Xrayebator`, write a base config, and register a Windows service.
- `add`: create one VLESS Reality TCP profile, open the Windows Firewall port, rewrite the Xray config, and restart the service.
- `link`: print the `vless://` link for a profile.
- `status`: show service status and configured profiles.
- `uninstall`: stop and remove the Windows service, with optional data purge.

## Storage

The Windows data directory is `C:\ProgramData\Xrayebator` by default:

- `bin\xray.exe`: Xray binary.
- `config\config.json`: generated Xray config.
- `data\server.json`: Reality key pair shared by profiles.
- `data\profiles\*.json`: profile metadata.
- `logs\access.log` and `logs\error.log`: Xray logs.

## Architecture

The CLI is written in Go using only the standard library. Windows integration is intentionally simple and shell-based:

- service management via `sc.exe`;
- firewall management via `netsh advfirewall`;
- Xray key and UUID generation via `xray.exe uuid` and `xray.exe x25519`.

The generated Xray config contains VLESS + REALITY + TCP inbounds. The MVP uses one profile per port to avoid ambiguous SNI and Reality settings.

## Non-Goals

- No Windows TUN on the VPS. Happ runs TUN on the user's PC; the VPS only accepts VLESS connections.
- No AdGuard Home integration in the first version.
- No multi-profile shared-port support in the first version.
- No GUI in the first version.
