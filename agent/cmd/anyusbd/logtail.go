package main

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/anmh1205/anyusb/agent/mesh"
)

// logTailFile names the log file the process currently writes; empty means
// console-only output (interactive runs without a file log), and the peer
// plane then answers that the log is not exposed.
var logTailFile string

var errLogTailUnavailable = errors.New("this agent logs to its console only; start the Windows service or a development run to keep a file log")

// openAgentLog opens a file log in dir for runs that have no service log
// (development and desktop-launched agents) and points the remote log-tail
// provider at it.
func openAgentLog(dir string) (interface{ Close() error }, error) {
	file, err := openServiceLog(dir)
	if err != nil {
		return nil, err
	}
	logTailFile = logPath(dir)
	return file, nil
}

const (
	logTailBytes = 64 << 10
	logTailLines = 400
)

// tailServiceLog returns the last lines of the agent's own log file. The
// service keeps its rotating file in ProgramData; development runs keep one
// next to their state. The file is opened read-only, so a concurrent writer
// is never disturbed.
func tailServiceLog(context.Context) (mesh.LogTail, error) {
	if logTailFile == "" {
		return mesh.LogTail{}, errLogTailUnavailable
	}
	file, err := os.Open(logTailFile)
	if err != nil {
		return mesh.LogTail{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return mesh.LogTail{}, err
	}
	offset := int64(0)
	if info.Size() > logTailBytes {
		offset = info.Size() - logTailBytes
	}
	data := make([]byte, info.Size()-offset)
	if _, err := file.ReadAt(data, offset); err != nil {
		return mesh.LogTail{}, err
	}
	return mesh.LogTail{Text: trimTail(data, offset > 0), Source: logTailFile}, nil
}

// trimTail drops the first, possibly cut line when the window starts
// mid-file, and keeps at most the newest logTailLines lines.
func trimTail(data []byte, startedMidFile bool) string {
	text := string(data)
	if startedMidFile {
		if index := strings.IndexByte(text, '\n'); index >= 0 {
			text = text[index+1:]
		}
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > logTailLines {
		lines = lines[len(lines)-logTailLines:]
	}
	return strings.Join(lines, "\n")
}
