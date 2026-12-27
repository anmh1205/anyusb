package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotateLogLeavesSmallFilesAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "anyusbd.log")
	if err := os.WriteFile(path, []byte("small"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateLog(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("small log was rotated away: %v", err)
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatal("small log produced a backup")
	}
}

func TestRotateLogShiftsBoundedBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "anyusbd.log")
	large := strings.Repeat("x", logMaxBytes+1)
	for expected := 1; expected <= logKept+1; expected++ {
		if err := os.WriteFile(path, []byte(large), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := rotateLog(path); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("rotation %d left the active log in place", expected)
		}
		for number := 1; number <= expected && number <= logKept; number++ {
			if _, err := os.Stat(path + "." + string(rune('0'+number))); err != nil {
				t.Fatalf("rotation %d lost backup %d: %v", expected, number, err)
			}
		}
		if expected > logKept {
			if _, err := os.Stat(path + "." + string(rune('0'+logKept+1))); !os.IsNotExist(err) {
				t.Fatalf("rotation %d kept a backup beyond the bound", expected)
			}
		}
	}
}

func TestOpenServiceLogWritesAndLimits(t *testing.T) {
	dir := t.TempDir()
	for round := 0; round < 2; round++ {
		closer, err := openServiceLog(dir)
		if err != nil {
			t.Fatal(err)
		}
		log.Print("round ", round)
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(logPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "round 1") {
		t.Fatalf("second run content missing: %q", string(data))
	}
	log.SetOutput(os.Stderr)
}
