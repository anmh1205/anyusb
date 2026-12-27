package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipArchive(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	for name, body := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func tarGzArchive(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.tar.gz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, body := range entries {
		if err := tarWriter.WriteHeader(&tar.Header{Name: "pkg/" + name, Typeflag: tar.TypeReg, Size: int64(len(body)), Mode: 0o755}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func sha256sum(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestReleaseAssetNamed(t *testing.T) {
	assets := []releaseAsset{{Name: "anyusb-v1.0.0-windows-amd64.zip"}, {Name: "CHECKSUMS.txt"}}
	got, err := releaseAssetNamed(assets, "checksums.txt")
	if err != nil || got.Name != "CHECKSUMS.txt" {
		t.Fatalf("case-insensitive match failed: %v %v", got, err)
	}
	if _, err := releaseAssetNamed(assets, "anyusb-v1.0.0-linux-amd64.tar.gz"); err == nil {
		t.Fatal("missing asset should error")
	}
}

func TestVerifyChecksum(t *testing.T) {
	dir := t.TempDir()
	asset := filepath.Join(dir, "anyusb-v1.0.0-windows-amd64.zip")
	if err := os.WriteFile(asset, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "checksums.txt")
	entry := sha256sum(t, asset) + "  anyusb-v1.0.0-windows-amd64.zip\n" + strings.Repeat("0", 64) + "  other.zip\n"
	if err := os.WriteFile(good, []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksum(asset, good); err != nil {
		t.Fatalf("good checksums rejected: %v", err)
	}
	bad := filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(bad, []byte(strings.Repeat("a", 64)+"  anyusb-v1.0.0-windows-amd64.zip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyChecksum(asset, bad); err == nil {
		t.Fatal("bad checksum accepted")
	}
	missing := filepath.Join(dir, "absent.txt")
	if err := verifyChecksum(asset, missing); err == nil {
		t.Fatal("absent checksums file accepted")
	}
}

func TestExtractFiles(t *testing.T) {
	archive := zipArchive(t, map[string]string{
		"anyusbd.exe": "AGENT", "tools/anyusb.exe": "CLI", "notes.txt": "skip",
	})
	dir := t.TempDir()
	if err := extractFiles(archive, []string{"anyusbd.exe", "anyusb.exe"}, dir); err != nil {
		t.Fatalf("extract: %v", err)
	}
	for name, want := range map[string]string{"anyusbd.exe": "AGENT", "anyusb.exe": "CLI"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("entry %s: %v %q", name, err, data)
		}
	}
}

func TestExtractTarGz(t *testing.T) {
	archive := tarGzArchive(t, map[string]string{"anyusbd": "AGENT", "anyusb": "CLI", "docs": "skip"})
	dir := t.TempDir()
	if err := extractTarGz(archive, dir); err != nil {
		t.Fatalf("extract: %v", err)
	}
	for name, want := range map[string]string{"anyusbd": "AGENT", "anyusb": "CLI"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("entry %s: %v %q", name, err, data)
		}
	}
}

func TestDownloadAsset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("release-payload"))
		case "/short":
			w.Header().Set("Content-Length", "100")
			w.Write([]byte("tiny"))
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	okPath := filepath.Join(dir, "ok.zip")
	if err := downloadAsset(t.Context(), server.URL+"/ok", okPath, 15); err != nil {
		t.Fatalf("download: %v", err)
	}
	if data, err := os.ReadFile(okPath); err != nil || string(data) != "release-payload" {
		t.Fatalf("downloaded content: %v %q", err, data)
	}
	shortPath := filepath.Join(dir, "short.zip")
	if err := downloadAsset(t.Context(), server.URL+"/short", shortPath, 100); err == nil {
		t.Fatal("truncated download accepted")
	}
}
