package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestClassifyPipeError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		vi   string
	}{
		{"windows-missing-pipe",
			fmt.Errorf(`Get "http://anyusb/v1/devices": open \\.\pipe\anyusb-control: The system cannot find the path specified.`),
			exitServiceMissing, "Chưa cài dịch vụ AnyUSB"},
		{"windows-access-denied",
			fmt.Errorf(`Get "http://anyusb/v1/devices": open \\.\pipe\anyusb-control: Access is denied.`),
			exitNeedsElevation, "Run as administrator"},
		{"linux-socket-missing",
			&url.Error{Op: "Get", URL: "http://anyusb/v1/devices", Err: os.ErrNotExist},
			exitServiceMissing, "Chưa cài dịch vụ AnyUSB"},
		{"linux-permission-denied",
			&url.Error{Op: "Get", URL: "http://anyusb/v1/devices", Err: os.ErrPermission},
			exitNeedsElevation, "Run as administrator"},
	}
	for _, item := range cases {
		got := classifyPipeError(item.err)
		if got == nil {
			t.Fatalf("%s: expected a classification", item.name)
		}
		if got.code != item.code {
			t.Fatalf("%s: code=%d want %d", item.name, got.code, item.code)
		}
		if !strings.Contains(got.vi, item.vi) {
			t.Fatalf("%s: message %q missing %q", item.name, got.vi, item.vi)
		}
		if !strings.Contains(got.err.Error(), item.err.Error()) {
			t.Fatalf("%s: detail %q missing %q", item.name, got.err, item.err)
		}
	}
	if classifyPipeError(nil) != nil {
		t.Fatal("nil input must not classify")
	}
	if unknown := classifyPipeError(io.EOF); unknown != nil {
		t.Fatalf("unknown errors pass through, got %+v", unknown)
	}
}

func TestCliExitErrorRoundTrip(t *testing.T) {
	exit := classifyPipeError(errors.New("Access is denied."))
	if exit == nil || exit.Error() != "Access is denied." {
		t.Fatalf("cliExit must preserve the original text: %+v", exit)
	}
}
