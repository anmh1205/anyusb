package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxReleaseBytes = 512 << 20 // hard cap on one downloaded asset
	copyRetryDelay  = 4 * time.Second
	copyAttempts    = 8
)

var errNotElevated = errors.New("run anyusb update from an elevated terminal (service control and Program Files writes need it)")

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

func releaseAssetNamed(assets []releaseAsset, suffix string) (releaseAsset, error) {
	for _, asset := range assets {
		if strings.EqualFold(asset.Name, suffix) {
			return asset, nil
		}
	}
	return releaseAsset{}, fmt.Errorf("release %q is missing the asset %q", suffix, suffix)
}

func downloadAsset(ctx context.Context, url string, destination string, size int64) error {
	client := &http.Client{Timeout: 15 * time.Minute}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("asset download returned HTTP %d", response.StatusCode)
	}
	if size > 0 && size > maxReleaseBytes {
		return fmt.Errorf("asset %s is larger than %d bytes", filepath.Base(destination), maxReleaseBytes)
	}
	reader := io.Reader(response.Body)
	if size <= 0 {
		reader = io.LimitReader(response.Body, maxReleaseBytes+1)
	}
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if size > 0 && written != size {
		return fmt.Errorf("asset %s truncated: got %d of %d bytes", filepath.Base(destination), written, size)
	}
	if written > maxReleaseBytes {
		return fmt.Errorf("asset %s exceeds the %d byte cap", filepath.Base(destination), maxReleaseBytes)
	}
	return nil
}

func verifyChecksum(assetPath string, checksumsPath string) error {
	data, err := os.ReadFile(checksumsPath)
	if err != nil {
		return fmt.Errorf("read checksums: %w", err)
	}
	base := filepath.Base(assetPath)
	want := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 2 && strings.EqualFold(filepath.Base(strings.Trim(fields[1], "*")), base) {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("checksums.txt has no entry for %s", base)
	}
	file, err := os.Open(assetPath)
	if err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		file.Close()
		return err
	}
	file.Close()
	got := hex.EncodeToString(hash.Sum(nil))
	if got != want {
		return fmt.Errorf("checksum mismatch for %s: got %s want %s", base, got, want)
	}
	return nil
}

func extractFiles(archivePath string, names []string, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, name := range names {
		var found *zip.File
		for index := range reader.File {
			if strings.EqualFold(filepath.Base(reader.File[index].Name), name) {
				found = reader.File[index]
				break
			}
		}
		if found == nil {
			return fmt.Errorf("%s is missing %s", filepath.Base(archivePath), name)
		}
		if err := extractOne(found, filepath.Join(destination, name)); err != nil {
			return err
		}
	}
	return nil
}

func extractOne(entry *zip.File, destination string) error {
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	if entry.UncompressedSize64 > maxReleaseBytes {
		return fmt.Errorf("entry %s exceeds the size cap", entry.Name)
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	written, err := io.Copy(file, source)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if written != int64(entry.UncompressedSize64) {
		return fmt.Errorf("entry %s truncated", entry.Name)
	}
	return nil
}

func applyUpdate(ctx context.Context, workDir string, binaryNames []string) error {
	elevated, err := currentIsElevated()
	if err != nil {
		return err
	}
	if !elevated {
		return errNotElevated
	}
	// Windows keeps the image of a running executable locked, so the service
	// binary must be stopped before the first copy starts; the service comes
	// back up after the last copy landed.
	if runtime.GOOS == "windows" {
		if err := stopService(ctx, "anyusbd"); err != nil {
			return err
		}
	}
	for _, name := range binaryNames {
		source := filepath.Join(workDir, name)
		destination := filepath.Join(installDirectory(), name)
		moved := false
		var lastErr error
		for attempt := 0; attempt < copyAttempts; attempt++ {
			lastErr = copyFile(source, destination)
			if lastErr == nil {
				moved = true
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(copyRetryDelay):
			}
		}
		if !moved {
			return fmt.Errorf("could not replace %s after %d attempts: %w", destination, copyAttempts, lastErr)
		}
	}
	if runtime.GOOS == "windows" {
		return startService(ctx, "anyusbd")
	}
	cmd := exec.CommandContext(ctx, "systemctl", "restart", "anyusbd.service", "anyusb-usbipd.service")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func installDirectory() string {
	executable, err := os.Executable()
	if err == nil {
		return filepath.Dir(executable)
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("ProgramFiles"), "AnyUSB")
	}
	return "/usr/bin"
}

// applyLatestRelease downloads the latest release's platform archive plus
// checksums.txt, verifies the archive hash, extracts the two binaries into a
// temp directory, and replaces the installed copies after a service restart.
func applyLatestRelease(ctx context.Context, report updateReport) (updateReport, error) {
	// Refuse before downloading: the apply path restarts the local service and
	// writes to the install directory, which needs elevation anyway.
	if elevated, err := currentIsElevated(); err != nil {
		return report, err
	} else if !elevated {
		return report, errNotElevated
	}
	info, err := fetchLatestRelease(ctx, nil)
	if err != nil {
		return report, err
	}
	report.Latest = info.Tag
	report.HTMLURL = info.HTMLURL
	platform := runtime.GOOS + "-" + runtime.GOARCH
	archiveName := fmt.Sprintf("anyusb-%s-%s.zip", info.Tag, platform)
	if runtime.GOOS != "windows" {
		archiveName = fmt.Sprintf("anyusb-%s-%s.tar.gz", info.Tag, platform)
	}
	asset, err := releaseAssetNamed(info.Assets, archiveName)
	if err != nil {
		return report, err
	}
	checksums, err := releaseAssetNamed(info.Assets, "checksums.txt")
	if err != nil {
		return report, err
	}
	workDir, err := os.MkdirTemp("", "anyusb-update-")
	if err != nil {
		return report, err
	}
	defer os.RemoveAll(workDir)
	archivePath := filepath.Join(workDir, archiveName)
	if err := downloadAsset(ctx, asset.BrowserDownloadURL, archivePath, asset.Size); err != nil {
		return report, fmt.Errorf("download %s: %w", archiveName, err)
	}
	checksumsPath := filepath.Join(workDir, "checksums.txt")
	if err := downloadAsset(ctx, checksums.BrowserDownloadURL, checksumsPath, checksums.Size); err != nil {
		return report, fmt.Errorf("download checksums.txt: %w", err)
	}
	if err := verifyChecksum(archivePath, checksumsPath); err != nil {
		return report, err
	}
	binaryNames := []string{"anyusbd.exe", "anyusb.exe"}
	if runtime.GOOS != "windows" {
		binaryNames = []string{"anyusbd", "anyusb"}
	}
	if runtime.GOOS == "windows" {
		if err := extractFiles(archivePath, binaryNames, workDir); err != nil {
			return report, err
		}
	} else if err := extractTarGz(archivePath, workDir); err != nil {
		return report, err
	}
	for _, name := range binaryNames {
		if _, err := os.Stat(filepath.Join(workDir, name)); err != nil {
			return report, fmt.Errorf("archive is missing %s: %w", name, err)
		}
	}
	if err := applyUpdate(ctx, workDir, binaryNames); err != nil {
		return report, err
	}
	report.Note = "applied"
	return report, nil
}

func extractTarGz(archivePath string, destination string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Base(header.Name)
		if name != "anyusbd" && name != "anyusb" {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		out, err := os.OpenFile(filepath.Join(destination, name), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(reader, maxReleaseBytes+1))
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written != header.Size {
			return fmt.Errorf("entry %s truncated", header.Name)
		}
	}
}

func copyFile(source, destination string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if runtime.GOOS == "windows" {
		mode = 0o755
	}
	if err := os.Chmod(destination, 0o666); err != nil && !os.IsNotExist(err) {
		// A read-only destination blocks the replace; clear it and retry below.
	}
	err = os.WriteFile(destination, data, mode)
	if err != nil && isReplaceLockedFile(err) {
		// Windows keeps the image of a running executable locked, so the
		// updater cannot write over its own binary — but renaming it away
		// is allowed. Park the old file, then write the fresh copy.
		if renameErr := os.Rename(destination, destination+".previous"); renameErr == nil {
			err = os.WriteFile(destination, data, mode)
		}
	}
	if err != nil {
		return err
	}
	return os.Chmod(destination, mode)
}
