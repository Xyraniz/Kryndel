package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathContains(t *testing.T) {
	if !pathContains(`C:\\Windows;C:\\Kryndel\\bin`, `c:\\kryndel\\bin`) {
		t.Fatal("expected PATH entry to be found case-insensitively")
	}
	if pathContains(`C:\\Windows;C:\\Kryndel\\bin-old`, `C:\\Kryndel\\bin`) {
		t.Fatal("must not match a PATH prefix")
	}
	if pathContains(`C:\\Windows`, `C:\\Kryndel\\bin`) {
		t.Fatal("unexpected PATH entry")
	}
}

func TestVerifiedReleaseRequiresMatchingChecksum(t *testing.T) {
	const asset = "kry-windows-amd64.exe"
	payload := []byte("example executable")
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	checksums := hash + "  " + asset + "\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + asset:
			_, _ = w.Write(payload)
		case "/SHA256SUMS":
			_, _ = w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base := server.URL + "/"
	data, err := verifiedRelease(base, asset, "")
	if err != nil || string(data) != string(payload) {
		t.Fatalf("verified release = %q, %v", data, err)
	}
	checksums = strings.Repeat("0", 64) + "  " + asset + "\n"
	if _, err := verifiedRelease(base, asset, ""); err == nil {
		t.Fatal("accepted a checksum mismatch")
	}
	checksums = hash + "  another-file.exe\n"
	if _, err := verifiedRelease(base, asset, ""); err == nil {
		t.Fatal("accepted a checksum manifest without the executable")
	}
	checksums = hash + "  " + asset + "\n" + hash + "  " + asset + "\n"
	if _, err := verifiedRelease(base, asset, ""); err == nil {
		t.Fatal("accepted duplicate checksums for the executable")
	}
	if _, err := verifiedRelease(base, asset, strings.ToUpper(hash)); err != nil {
		t.Fatalf("explicit checksum was rejected: %v", err)
	}
	if _, err := verifiedRelease(base, asset, "invalid"); err == nil {
		t.Fatal("accepted an invalid explicit checksum")
	}
}

func TestDownloadRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer server.Close()
	if _, err := download(server.URL, 4); err == nil {
		t.Fatal("accepted a response larger than its limit")
	}
}

func TestReplaceExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kry.exe")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Fatalf("installed binary = %q, %v", data, err)
	}
}
