package main

import (
	"strings"
	"testing"
)

func TestParseX25519(t *testing.T) {
	privateKey, publicKey := parseX25519("PrivateKey: private_value\nPassword (PublicKey): public_value\n")
	if privateKey != "private_value" {
		t.Fatalf("private key mismatch: %q", privateKey)
	}
	if publicKey != "public_value" {
		t.Fatalf("public key mismatch: %q", publicKey)
	}
}

func TestValidateProfileInput(t *testing.T) {
	if err := validateProfileInput("happ", 443, "www.microsoft.com", "chrome"); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	if err := validateProfileInput("bad name", 443, "www.microsoft.com", "chrome"); err == nil {
		t.Fatal("invalid profile name accepted")
	}
	if err := validateProfileInput("happ", 70000, "www.microsoft.com", "chrome"); err == nil {
		t.Fatal("invalid port accepted")
	}
	if err := validateProfileInput("happ", 443, "https://example.com", "chrome"); err == nil {
		t.Fatal("invalid SNI accepted")
	}
}

func TestBuildLink(t *testing.T) {
	link := buildLink(profile{
		Name:        "happ",
		ID:          "0e805ce9-9c76-443c-b5ac-475232ec7356",
		PublicHost:  "2.27.39.129",
		Port:        443,
		SNI:         "www.microsoft.com",
		Fingerprint: "chrome",
		ShortID:     "23fc3a8806babccf",
	}, serverData{PublicKey: "public_key"})
	for _, part := range []string{
		"vless://0e805ce9-9c76-443c-b5ac-475232ec7356@2.27.39.129",
		":443?",
		"security=reality",
		"sni=www.microsoft.com",
		"fp=chrome",
		"pbk=public_key",
		"sid=23fc3a8806babccf",
		"type=tcp",
		"#happ",
	} {
		if !strings.Contains(link, part) {
			t.Fatalf("link %q does not contain %q", link, part)
		}
	}
}
