package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// The Windows service process has no console, so its log output needs a file.
// The log rotates at startup: when the previous run outgrew logMaxBytes, it
// becomes anyusbd.N.log (oldest deleted), and the new run appends to a fresh
// anyusbd.log. Rotation happens while no writer holds the file.
const (
	logMaxBytes = 5 << 20
	logKept     = 4
)

func logPath(dir string) string { return filepath.Join(dir, "anyusbd.log") }

func rotateLog(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Size() < logMaxBytes {
		return nil
	}
	if err := os.Remove(fmt.Sprintf("%s.%d", path, logKept)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for number := logKept - 1; number >= 1; number-- {
		from := fmt.Sprintf("%s.%d", path, number)
		if err := os.Rename(from, fmt.Sprintf("%s.%d", path, number+1)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return os.Rename(path, path+".1")
}

func openServiceLog(dir string) (io.Closer, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := logPath(dir)
	if err := rotateLog(path); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.SetOutput(file)
	return file, nil
}
