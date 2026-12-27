package main

import (
	"errors"
	"io/fs"
	"strings"
)

// Distinct exit codes for the two operator mistakes the CLI can detect by
// itself: 3 = the AnyUSB service is not installed, 4 = the control pipe
// rejects a non-elevated client. Everything else keeps exit code 1.
const (
	exitServiceMissing = 3
	exitNeedsElevation = 4
)

// cliExit carries a Vietnamese operator message plus the process exit code
// through the ordinary error path; main() prints the message and exits with
// the code.
type cliExit struct {
	err  error
	code int
	vi   string
}

func (e *cliExit) Error() string { return e.err.Error() }

var (
	messageServiceMissing = "Chưa cài dịch vụ AnyUSB trên máy này — chạy installer hoặc scripts/install-windows.ps1 rồi thử lại."
	messageNeedsElevation = "Dịch vụ từ chối kết nối khi không nâng quyền — mở PowerShell (Run as administrator) rồi chạy lại lệnh."
)

// classifyPipeError maps the transport's dial failure to the two known
// operator mistakes. Any other error passes through unchanged.
func classifyPipeError(err error) *cliExit {
	if err == nil {
		return nil
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "cannot find the path specified"),
		strings.Contains(text, "cannot find the file specified"),
		strings.Contains(text, "file does not exist"),
		errors.Is(err, fs.ErrNotExist):
		return &cliExit{err: err, code: exitServiceMissing, vi: messageServiceMissing}
	case strings.Contains(text, "Access is denied"),
		strings.Contains(text, "permission denied"),
		errors.Is(err, fs.ErrPermission):
		return &cliExit{err: err, code: exitNeedsElevation, vi: messageNeedsElevation}
	}
	return nil
}
