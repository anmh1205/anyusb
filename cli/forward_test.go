package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anmh1205/anyusb/agent/mesh"
)

func TestServiceCommandListAllowRemove(t *testing.T) {
	var lastBody map[string]any
	client := jsonClient(func(request *http.Request) (int, any) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == meshPath+"/services":
			return http.StatusOK, mesh.ServiceCatalogView{
				Services: []mesh.ServiceStatus{{ServiceTarget: mesh.ServiceTarget{Name: "pyocd", Host: "127.0.0.1", Port: 5555, Description: "pyOCD remote probe"}}},
				Catalog:  []mesh.ServicePreset{{Name: "pyocd", DefaultPort: 5555}},
			}
		case request.Method == http.MethodPut && request.URL.EscapedPath() == meshPath+"/services/pyocd":
			if err := json.NewDecoder(request.Body).Decode(&lastBody); err != nil {
				t.Fatal(err)
			}
			return http.StatusOK, mesh.ServiceStatus{ServiceTarget: mesh.ServiceTarget{Name: "pyocd", Host: "127.0.0.1", Port: 5556}}
		case request.Method == http.MethodDelete && request.URL.EscapedPath() == meshPath+"/services/pyocd":
			return http.StatusOK, map[string]any{}
		default:
			t.Fatalf("unexpected request %s %s", request.Method, request.URL.EscapedPath())
			return http.StatusNotFound, nil
		}
	})
	var output bytes.Buffer
	if err := serviceCommand(t.Context(), client, []string{"list"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if text := output.String(); !strings.Contains(text, "pyocd") || !strings.Contains(text, "127.0.0.1:5555") {
		t.Fatalf("service list = %q", text)
	}
	output.Reset()
	if err := serviceCommand(t.Context(), client, []string{"allow", "pyocd", "--port", "5556"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if lastBody["port"] != float64(5556) || !strings.Contains(output.String(), "Allowed service pyocd -> 127.0.0.1:5556") {
		t.Fatalf("allow body = %v, output = %q", lastBody, output.String())
	}
	output.Reset()
	if err := serviceCommand(t.Context(), client, []string{"remove", "pyocd"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Removed service pyocd") {
		t.Fatalf("remove output = %q", output.String())
	}
	for _, args := range [][]string{
		nil,
		{"allow"},
		{"allow", "pyocd", "--port", "0"},
		{"allow", "pyocd", "--port", "abc"},
		{"remove"},
		{"unknown"},
	} {
		if err := serviceCommand(t.Context(), client, args, &output, false); err == nil {
			t.Fatalf("arguments %v were accepted", args)
		}
	}
}

func TestServiceCommandEmptyListShowsCatalog(t *testing.T) {
	client := jsonClient(func(*http.Request) (int, any) {
		return http.StatusOK, mesh.ServiceCatalogView{
			Services: []mesh.ServiceStatus{},
			Catalog:  []mesh.ServicePreset{{Name: "pyocd", DefaultPort: 5555}, {Name: "openocd-gdb", DefaultPort: 3333}},
		}
	})
	var output bytes.Buffer
	if err := serviceCommand(t.Context(), client, []string{"list"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if text := output.String(); !strings.Contains(text, "pyocd (5555)") || !strings.Contains(text, "openocd-gdb (3333)") || !strings.Contains(text, "service allow") {
		t.Fatalf("empty service list = %q", text)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(data)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestForwardCommandPrintsHintAndStopsOnCancel(t *testing.T) {
	var mu sync.Mutex
	deleted := false
	var body map[string]any
	client := jsonClient(func(request *http.Request) (int, any) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case request.Method == http.MethodPost && request.URL.Path == meshPath+"/forwards":
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			return http.StatusOK, mesh.Forward{ID: "fwd1", Peer: "peer1", Device: "board", Service: "pyocd",
				Local: "127.0.0.1:5555", Hint: "pyocd gdbserver -uremote:127.0.0.1:5555", LeaseID: "lease1", State: "active"}
		case request.Method == http.MethodGet && request.URL.Path == meshPath+"/forwards":
			return http.StatusOK, []mesh.Forward{{ID: "fwd1", State: "active"}}
		case request.Method == http.MethodDelete && request.URL.Path == meshPath+"/forwards/fwd1":
			deleted = true
			return http.StatusOK, map[string]any{}
		default:
			t.Fatalf("unexpected request %s %s", request.Method, request.URL.Path)
			return http.StatusNotFound, nil
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	var output syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- forwardCommand(ctx, client, []string{"--peer", "peer1", "--device", "board", "--service", "pyocd"}, &output, false)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(output.String(), "pyocd gdbserver -uremote:127.0.0.1:5555") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(output.String(), "Forwarding pyocd") {
		t.Fatalf("forward output = %q", output.String())
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("forward after cancel = %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !deleted || body["peer"] != "peer1" || body["device"] != "board" || body["service"] != "pyocd" || body["local_port"] != float64(0) {
		t.Fatalf("forward request = %v, deleted = %v", body, deleted)
	}
}

func TestForwardCommandReportsFailedForward(t *testing.T) {
	deleted := false
	client := jsonClient(func(request *http.Request) (int, any) {
		switch {
		case request.Method == http.MethodPost && request.URL.Path == meshPath+"/forwards":
			return http.StatusOK, mesh.Forward{ID: "fwd2", Peer: "peer1", Device: "board", Service: "pyocd", Local: "127.0.0.1:5555", State: "active"}
		case request.Method == http.MethodGet && request.URL.Path == meshPath+"/forwards":
			return http.StatusOK, []mesh.Forward{{ID: "fwd2", State: "failed", Error: "lease not found"}}
		case request.Method == http.MethodDelete && request.URL.Path == meshPath+"/forwards/fwd2":
			deleted = true
			return http.StatusOK, map[string]any{}
		default:
			t.Fatalf("unexpected request %s %s", request.Method, request.URL.Path)
			return http.StatusNotFound, nil
		}
	})
	var output bytes.Buffer
	err := forwardCommand(t.Context(), client, []string{"--peer", "peer1", "--device", "board", "--service", "pyocd"}, &output, true)
	if err == nil || !strings.Contains(err.Error(), "failed") || !strings.Contains(err.Error(), "lease not found") {
		t.Fatalf("failed forward error = %v", err)
	}
	if !deleted {
		t.Fatal("failed forward was not cleaned up")
	}
}

func TestForwardCommandRejectsBadArguments(t *testing.T) {
	client := jsonClient(func(*http.Request) (int, any) {
		t.Fatal("invalid arguments must not reach the agent")
		return http.StatusOK, nil
	})
	for _, args := range [][]string{
		{},
		{"--peer", "p", "--device", "d"},
		{"--peer", "p", "--device", "d", "--service", "s", "--local-port", "70000"},
		{"--peer", "p", "--peer", "q", "--device", "d", "--service", "s"},
		{"--peer", "p", "--device", "d", "--service", "s", "extra"},
	} {
		var output bytes.Buffer
		if err := forwardCommand(t.Context(), client, args, &output, false); err == nil {
			t.Fatalf("arguments %v were accepted", args)
		}
	}
}
