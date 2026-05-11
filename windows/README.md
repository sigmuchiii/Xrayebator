# Xrayebator Windows Server

Нативный MVP для Windows VPS / Windows Server. Эта версия ставит Xray-core на сам Windows-сервер, создает Windows Service, открывает порт в Windows Firewall и печатает `vless://` ссылку для Happ, v2rayN или NekoBox.

> TUN включается на клиентском ПК в Happ. Windows VPS в этой схеме работает как сервер VLESS Reality.

## Сборка

Через GitHub Actions:

1. Откройте вкладку Actions.
2. Запустите workflow `Build Windows CLI`.
3. Скачайте артефакт `xrayebator-windows-amd64`.

Локально, если установлен Go:

```powershell
cd windows\xrayebator-windows
go test ./...
go build -o xrayebator-windows.exe .
```

## Быстрый старт на Windows VPS

Откройте PowerShell от администратора:

```powershell
.\xrayebator-windows.exe install
.\xrayebator-windows.exe add --name happ --host 2.27.39.129 --port 443 --sni www.microsoft.com
.\xrayebator-windows.exe link --name happ
```

Если `--host` не передан, программа попробует определить публичный IP через `https://api.ipify.org`.

## Команды

```powershell
.\xrayebator-windows.exe install
```

Скачивает Xray-core для Windows, создает структуру `C:\ProgramData\Xrayebator`, пишет базовый конфиг и регистрирует службу `XrayebatorXray`.

```powershell
.\xrayebator-windows.exe add --name happ --host 2.27.39.129 --port 443 --sni www.microsoft.com --fp chrome
```

Создает профиль VLESS Reality TCP, открывает порт в Windows Firewall, перезапускает службу и печатает ссылку.

```powershell
.\xrayebator-windows.exe link --name happ
```

Печатает ссылку существующего профиля.

```powershell
.\xrayebator-windows.exe status
```

Показывает путь установки, состояние службы и список профилей.

```powershell
.\xrayebator-windows.exe uninstall
.\xrayebator-windows.exe uninstall --purge
```

Удаляет службу. С `--purge` также удаляет `C:\ProgramData\Xrayebator`.

## Файлы

```text
C:\ProgramData\Xrayebator\
├─ bin\xray.exe
├─ bin\geoip.dat
├─ bin\geosite.dat
├─ config\config.json
├─ data\server.json
├─ data\profiles\*.json
└─ logs\
```

## Ограничения MVP

- Один профиль на один порт.
- Только VLESS Reality TCP.
- Без AdGuard Home.
- Без GUI.
- Без TUN на сервере.
