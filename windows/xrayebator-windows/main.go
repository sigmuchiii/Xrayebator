package main

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	serviceName    = "XrayebatorXray"
	defaultXrayURL = "https://github.com/XTLS/Xray-core/releases/latest/download/Xray-windows-64.zip"
)

type paths struct {
	Root        string
	BinDir      string
	ConfigDir   string
	DataDir     string
	ProfilesDir string
	LogDir      string
	XrayExe     string
	ConfigFile  string
	ServerFile  string
}

type serverData struct {
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	CreatedAt  string `json:"created_at"`
}

type profile struct {
	Name        string `json:"name"`
	ID          string `json:"id"`
	PublicHost  string `json:"public_host"`
	Port        int    `json:"port"`
	SNI         string `json:"sni"`
	Fingerprint string `json:"fingerprint"`
	ShortID     string `json:"short_id"`
	Transport   string `json:"transport"`
	CreatedAt   string `json:"created_at"`
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "install":
		err = cmdInstall(os.Args[2:])
	case "add":
		err = cmdAdd(os.Args[2:])
	case "link":
		err = cmdLink(os.Args[2:])
	case "status":
		err = cmdStatus(os.Args[2:])
	case "uninstall":
		err = cmdUninstall(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	default:
		err = fmt.Errorf("неизвестная команда: %s", os.Args[1])
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Xrayebator Windows Server MVP

Использование:
  xrayebator-windows.exe install [--home C:\ProgramData\Xrayebator]
  xrayebator-windows.exe add --name happ --host 2.27.39.129 --port 443 --sni www.microsoft.com [--fp chrome]
  xrayebator-windows.exe link --name happ
  xrayebator-windows.exe status
  xrayebator-windows.exe uninstall [--purge]

Назначение:
  Эта версия ставится на Windows VPS/Windows Server. TUN включается на клиентском ПК в Happ.`)
}

func cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	home := fs.String("home", defaultRoot(), "каталог данных Xrayebator")
	xrayURL := fs.String("xray-url", defaultXrayURL, "URL ZIP-архива Xray-core для Windows")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := requireWindows(); err != nil {
		return err
	}

	p := makePaths(*home)
	if err := ensureDirs(p); err != nil {
		return err
	}
	if err := downloadAndExtractXray(*xrayURL, p); err != nil {
		return err
	}
	if _, err := ensureServerData(p); err != nil {
		return err
	}
	if err := rewriteConfig(p); err != nil {
		return err
	}
	if err := installService(p); err != nil {
		return err
	}
	if err := startService(); err != nil {
		fmt.Printf("Служба создана, но не стартовала: %v\n", err)
		fmt.Println("Если профилей еще нет, создайте профиль командой add и служба будет перезапущена.")
	}

	fmt.Printf("Установлено в %s\n", p.Root)
	fmt.Println("Следующий шаг: xrayebator-windows.exe add --name happ --port 443 --sni www.microsoft.com")
	return nil
}

func cmdAdd(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	home := fs.String("home", defaultRoot(), "каталог данных Xrayebator")
	name := fs.String("name", "happ", "имя профиля")
	host := fs.String("host", "", "публичный IP или домен Windows VPS")
	port := fs.Int("port", 443, "порт входящего VLESS")
	sni := fs.String("sni", "www.microsoft.com", "Reality SNI")
	fp := fs.String("fp", "chrome", "fingerprint клиента")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := requireWindows(); err != nil {
		return err
	}

	p := makePaths(*home)
	if err := ensureInstalled(p); err != nil {
		return err
	}
	if err := validateProfileInput(*name, *port, *sni, *fp); err != nil {
		return err
	}
	publicHost := strings.TrimSpace(*host)
	if publicHost == "" {
		publicHost, _ = detectPublicHost()
	}
	if publicHost == "" {
		return errors.New("не удалось определить публичный IP: передайте --host <IP или домен VPS>")
	}
	if strings.Contains(publicHost, "/") {
		return errors.New("host должен быть IP или доменом без схемы")
	}

	profiles, err := loadProfiles(p)
	if err != nil {
		return err
	}
	for _, existing := range profiles {
		if strings.EqualFold(existing.Name, *name) {
			return fmt.Errorf("профиль %q уже существует", *name)
		}
		if existing.Port == *port {
			return fmt.Errorf("порт %d уже занят профилем %q", *port, existing.Name)
		}
	}

	if _, err := ensureServerData(p); err != nil {
		return err
	}
	id, err := generateUUID(p)
	if err != nil {
		return err
	}
	shortID, err := randomHex(8)
	if err != nil {
		return err
	}

	pr := profile{
		Name:        *name,
		ID:          id,
		PublicHost:  publicHost,
		Port:        *port,
		SNI:         *sni,
		Fingerprint: *fp,
		ShortID:     shortID,
		Transport:   "tcp",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	if err := saveProfile(p, pr); err != nil {
		return err
	}
	if err := rewriteConfig(p); err != nil {
		return err
	}
	if err := allowFirewallPort(pr.Port); err != nil {
		return err
	}
	if err := restartService(); err != nil {
		return err
	}

	server, err := loadServerData(p)
	if err != nil {
		return err
	}
	fmt.Println("Профиль создан.")
	fmt.Println(buildLink(pr, server))
	return nil
}

func cmdLink(args []string) error {
	fs := flag.NewFlagSet("link", flag.ContinueOnError)
	home := fs.String("home", defaultRoot(), "каталог данных Xrayebator")
	name := fs.String("name", "happ", "имя профиля")
	if err := fs.Parse(args); err != nil {
		return err
	}

	p := makePaths(*home)
	pr, err := loadProfile(p, *name)
	if err != nil {
		return err
	}
	server, err := loadServerData(p)
	if err != nil {
		return err
	}
	fmt.Println(buildLink(pr, server))
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	home := fs.String("home", defaultRoot(), "каталог данных Xrayebator")
	if err := fs.Parse(args); err != nil {
		return err
	}

	p := makePaths(*home)
	fmt.Printf("Каталог: %s\n", p.Root)

	if _, err := os.Stat(p.XrayExe); err != nil {
		fmt.Println("Xray: не установлен")
	} else {
		fmt.Printf("Xray: %s\n", p.XrayExe)
	}

	if out, err := runCommand("sc.exe", "query", serviceName); err == nil {
		fmt.Println("Служба:")
		fmt.Println(strings.TrimSpace(out))
	} else {
		fmt.Println("Служба: не найдена")
	}

	profiles, err := loadProfiles(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Println("Профили: нет")
			return nil
		}
		return err
	}
	if len(profiles) == 0 {
		fmt.Println("Профили: нет")
		return nil
	}
	fmt.Println("Профили:")
	for _, pr := range profiles {
		fmt.Printf("  - %s: host=%s port=%d sni=%s fp=%s\n", pr.Name, pr.PublicHost, pr.Port, pr.SNI, pr.Fingerprint)
	}
	return nil
}

func cmdUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	home := fs.String("home", defaultRoot(), "каталог данных Xrayebator")
	purge := fs.Bool("purge", false, "удалить каталог данных")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := requireWindows(); err != nil {
		return err
	}

	p := makePaths(*home)
	profiles, _ := loadProfiles(p)
	for _, pr := range profiles {
		_ = deleteFirewallRule(pr.Port)
	}
	_, _ = runCommand("sc.exe", "stop", serviceName)
	_, _ = runCommand("sc.exe", "delete", serviceName)

	if *purge {
		if err := os.RemoveAll(p.Root); err != nil {
			return err
		}
		fmt.Println("Служба удалена, данные очищены.")
		return nil
	}
	fmt.Println("Служба удалена. Данные оставлены на диске.")
	return nil
}

func defaultRoot() string {
	if programData := os.Getenv("ProgramData"); programData != "" {
		return filepath.Join(programData, "Xrayebator")
	}
	return `C:\ProgramData\Xrayebator`
}

func makePaths(root string) paths {
	return paths{
		Root:        root,
		BinDir:      filepath.Join(root, "bin"),
		ConfigDir:   filepath.Join(root, "config"),
		DataDir:     filepath.Join(root, "data"),
		ProfilesDir: filepath.Join(root, "data", "profiles"),
		LogDir:      filepath.Join(root, "logs"),
		XrayExe:     filepath.Join(root, "bin", "xray.exe"),
		ConfigFile:  filepath.Join(root, "config", "config.json"),
		ServerFile:  filepath.Join(root, "data", "server.json"),
	}
}

func requireWindows() error {
	if runtime.GOOS != "windows" {
		return errors.New("эта команда предназначена для запуска на Windows Server")
	}
	return nil
}

func ensureDirs(p paths) error {
	for _, dir := range []string{p.Root, p.BinDir, p.ConfigDir, p.DataDir, p.ProfilesDir, p.LogDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return nil
}

func ensureInstalled(p paths) error {
	if err := ensureDirs(p); err != nil {
		return err
	}
	if _, err := os.Stat(p.XrayExe); err != nil {
		return fmt.Errorf("xray.exe не найден: сначала выполните install")
	}
	return nil
}

func downloadAndExtractXray(downloadURL string, p paths) error {
	fmt.Println("Скачиваю Xray-core...")
	tmp, err := os.CreateTemp(p.Root, "xray-*.zip")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	defer tmp.Close()

	client := http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(downloadURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("скачивание Xray завершилось статусом %s", resp.Status)
	}
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	archive, err := zip.OpenReader(tmpName)
	if err != nil {
		return err
	}
	defer archive.Close()

	needed := map[string]bool{
		"xray.exe":    false,
		"geoip.dat":   false,
		"geosite.dat": false,
	}
	for _, file := range archive.File {
		name := strings.ToLower(filepath.Base(file.Name))
		if _, ok := needed[name]; !ok {
			continue
		}
		if err := extractZipFile(file, filepath.Join(p.BinDir, name)); err != nil {
			return err
		}
		needed[name] = true
	}
	for name, found := range needed {
		if !found {
			return fmt.Errorf("в архиве Xray не найден %s", name)
		}
	}
	return nil
}

func extractZipFile(file *zip.File, target string) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()

	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, reader)
	return err
}

func installService(p paths) error {
	binPath := fmt.Sprintf(`"%s" run -config "%s"`, p.XrayExe, p.ConfigFile)
	if _, err := runCommand("sc.exe", "query", serviceName); err == nil {
		if _, err := runCommand("sc.exe", "config", serviceName, "binPath=", binPath, "start=", "auto"); err != nil {
			return err
		}
		return nil
	}
	if _, err := runCommand("sc.exe", "create", serviceName, "binPath=", binPath, "start=", "auto", "DisplayName=", "Xrayebator Xray"); err != nil {
		return err
	}
	_, _ = runCommand("sc.exe", "description", serviceName, "Xray-core managed by Xrayebator Windows")
	return nil
}

func startService() error {
	_, err := runCommand("sc.exe", "start", serviceName)
	return err
}

func restartService() error {
	_, _ = runCommand("sc.exe", "stop", serviceName)
	time.Sleep(1500 * time.Millisecond)
	return startService()
}

func allowFirewallPort(port int) error {
	_ = deleteFirewallRule(port)
	ruleName := firewallRuleName(port)
	_, err := runCommand("netsh.exe", "advfirewall", "firewall", "add", "rule",
		"name="+ruleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport="+strconv.Itoa(port),
	)
	return err
}

func deleteFirewallRule(port int) error {
	_, err := runCommand("netsh.exe", "advfirewall", "firewall", "delete", "rule", "name="+firewallRuleName(port))
	return err
}

func firewallRuleName(port int) string {
	return fmt.Sprintf("Xrayebator-%d-tcp", port)
}

func ensureServerData(p paths) (serverData, error) {
	existing, err := loadServerData(p)
	if err == nil && existing.PrivateKey != "" && existing.PublicKey != "" {
		return existing, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return serverData{}, err
	}

	privateKey, publicKey, err := generateRealityKeys(p)
	if err != nil {
		return serverData{}, err
	}
	data := serverData{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if err := writeJSONFile(p.ServerFile, data); err != nil {
		return serverData{}, err
	}
	return data, nil
}

func loadServerData(p paths) (serverData, error) {
	var data serverData
	err := readJSONFile(p.ServerFile, &data)
	return data, err
}

func generateUUID(p paths) (string, error) {
	out, err := runCommand(p.XrayExe, "uuid")
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	id := re.FindString(out)
	if id == "" {
		return "", fmt.Errorf("не удалось разобрать UUID из вывода xray: %s", out)
	}
	return strings.ToLower(id), nil
}

func generateRealityKeys(p paths) (string, string, error) {
	out, err := runCommand(p.XrayExe, "x25519")
	if err != nil {
		return "", "", err
	}
	privateKey, publicKey := parseX25519(out)
	if privateKey == "" || publicKey == "" {
		return "", "", fmt.Errorf("не удалось разобрать ключи Reality из вывода xray: %s", out)
	}
	return privateKey, publicKey, nil
}

func parseX25519(out string) (string, string) {
	var privateKey, publicKey string
	for _, line := range strings.Split(out, "\n") {
		lower := strings.ToLower(line)
		value := strings.TrimSpace(line)
		if idx := strings.LastIndex(value, ":"); idx >= 0 {
			value = strings.TrimSpace(value[idx+1:])
		}
		if strings.Contains(lower, "private") {
			privateKey = value
		}
		if strings.Contains(lower, "public") || strings.Contains(lower, "password") {
			publicKey = value
		}
	}
	return privateKey, publicKey
}

func randomHex(bytesCount int) (string, error) {
	buf := make([]byte, bytesCount)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func saveProfile(p paths, pr profile) error {
	return writeJSONFile(profilePath(p, pr.Name), pr)
}

func loadProfile(p paths, name string) (profile, error) {
	var pr profile
	err := readJSONFile(profilePath(p, name), &pr)
	if err != nil {
		return profile{}, fmt.Errorf("профиль %q не найден", name)
	}
	return pr, nil
}

func loadProfiles(p paths) ([]profile, error) {
	entries, err := os.ReadDir(p.ProfilesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	var profiles []profile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		var pr profile
		if err := readJSONFile(filepath.Join(p.ProfilesDir, entry.Name()), &pr); err != nil {
			return nil, err
		}
		profiles = append(profiles, pr)
	}
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].Name < profiles[j].Name
	})
	return profiles, nil
}

func profilePath(p paths, name string) string {
	return filepath.Join(p.ProfilesDir, name+".json")
}

func rewriteConfig(p paths) error {
	server, err := ensureServerData(p)
	if err != nil {
		return err
	}
	profiles, err := loadProfiles(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	inbounds := make([]any, 0, len(profiles))
	for _, pr := range profiles {
		client := map[string]any{
			"id":    pr.ID,
			"email": pr.Name,
		}
		inbound := map[string]any{
			"tag":      "profile-" + pr.Name,
			"listen":   "0.0.0.0",
			"port":     pr.Port,
			"protocol": "vless",
			"settings": map[string]any{
				"clients":    []any{client},
				"decryption": "none",
			},
			"streamSettings": map[string]any{
				"network":  "tcp",
				"security": "reality",
				"realitySettings": map[string]any{
					"show":        false,
					"dest":        pr.SNI + ":443",
					"xver":        0,
					"serverNames": []string{pr.SNI},
					"privateKey":  server.PrivateKey,
					"shortIds":    []string{pr.ShortID},
				},
			},
			"sniffing": map[string]any{
				"enabled":      true,
				"destOverride": []string{"http", "tls", "quic"},
			},
		}
		inbounds = append(inbounds, inbound)
	}

	config := map[string]any{
		"log": map[string]any{
			"access":   filepath.Join(p.LogDir, "access.log"),
			"error":    filepath.Join(p.LogDir, "error.log"),
			"loglevel": "warning",
		},
		"inbounds": inbounds,
		"outbounds": []any{
			map[string]any{"tag": "direct", "protocol": "freedom"},
			map[string]any{"tag": "block", "protocol": "blackhole"},
		},
	}
	return writeJSONFile(p.ConfigFile, config)
}

func buildLink(pr profile, server serverData) string {
	values := url.Values{}
	values.Set("encryption", "none")
	values.Set("security", "reality")
	values.Set("sni", pr.SNI)
	values.Set("fp", pr.Fingerprint)
	values.Set("pbk", server.PublicKey)
	values.Set("sid", pr.ShortID)
	values.Set("type", "tcp")
	values.Set("headerType", "none")
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s",
		pr.ID,
		pr.PublicHost,
		pr.Port,
		values.Encode(),
		url.QueryEscape(pr.Name),
	)
}

func detectPublicHost() (string, error) {
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://api.ipify.org")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("api.ipify.org вернул %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

func validateProfileInput(name string, port int, sni string, fp string) error {
	if ok, _ := regexp.MatchString(`^[A-Za-z0-9._-]{1,64}$`, name); !ok {
		return errors.New("имя профиля может содержать только латиницу, цифры, точку, подчеркивание и дефис")
	}
	if port < 1 || port > 65535 {
		return errors.New("порт должен быть в диапазоне 1..65535")
	}
	if strings.TrimSpace(sni) == "" || strings.Contains(sni, "/") || strings.Contains(sni, ":") {
		return errors.New("SNI должен быть доменом без схемы и порта")
	}
	if strings.TrimSpace(fp) == "" {
		return errors.New("fingerprint не может быть пустым")
	}
	return nil
}

func readJSONFile(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return json.NewDecoder(file).Decode(target)
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err == nil {
		return nil
	}

	backup := path + ".bak"
	_ = os.Remove(backup)
	if _, err := os.Stat(path); err == nil {
		if err := os.Rename(path, backup); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Rename(backup, path)
			return err
		}
		_ = os.Remove(backup)
		return nil
	}
	return os.Rename(tmp, path)
}

func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		return text, fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(text))
	}
	return text, nil
}
