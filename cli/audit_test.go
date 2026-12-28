package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anmh1205/anyusb/agent/mesh"
)

func TestAuditCommandBuildsQueryAndRendersTable(t *testing.T) {
	at := time.Date(2026, 12, 28, 4, 30, 0, 0, time.UTC)
	client := jsonClient(func(request *http.Request) (int, any) {
		if request.Method != http.MethodGet || request.URL.Path != meshPath+"/audit" {
			t.Fatalf("unexpected request %s %s", request.Method, request.URL.Path)
		}
		query := request.URL.Query()
		if query.Get("since") != "24h" || query.Get("peer") != "peer-a" || query.Get("device") != "board" || query.Get("action") != "lease" || query.Get("limit") != "5" {
			t.Fatalf("unexpected query %v", query)
		}
		return http.StatusOK, []mesh.AuditRecord{
			{Time: at, Actor: "peer-a", Action: "lease.acquire", Device: "board", Mode: "usbip", Result: "ok"},
			{Time: at.Add(time.Second), Actor: "local", Action: "lease.release", Device: "board", Mode: "usbip", Result: "ok", Detail: "released"},
		}
	})
	var output bytes.Buffer
	err := auditCommand(t.Context(), client, []string{"--since", "24h", "--peer", "peer-a", "--device", "board", "--action", "lease", "--limit", "5"}, &output, false)
	if err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"TIME", "ACTOR", "ACTION", "lease.acquire", "lease.release", "board", "usbip", "released"} {
		if !strings.Contains(text, want) {
			t.Fatalf("audit table missing %q:\n%s", want, text)
		}
	}
	output.Reset()
	if err := auditCommand(t.Context(), client, []string{"--since", "24h", "--peer", "peer-a", "--device", "board", "--action", "lease", "--limit", "5"}, &output, true); err != nil {
		t.Fatal(err)
	}
	var records []mesh.AuditRecord
	if err := json.Unmarshal(output.Bytes(), &records); err != nil || len(records) != 2 || records[0].Action != "lease.acquire" {
		t.Fatalf("audit JSON output = %q, %v", output.String(), err)
	}
}

func TestAuditCommandRejectsBadArguments(t *testing.T) {
	client := jsonClient(func(*http.Request) (int, any) {
		t.Fatal("invalid arguments must not reach the agent")
		return http.StatusOK, nil
	})
	for _, args := range [][]string{
		{"--limit", "0"},
		{"--limit", "many"},
		{"--since"},
		{"positional"},
	} {
		var output bytes.Buffer
		if err := auditCommand(t.Context(), client, args, &output, false); err == nil {
			t.Fatalf("arguments %v were accepted", args)
		}
	}
}

func TestPeerPolicyCommandListSetClear(t *testing.T) {
	var lastBody mesh.PeerPolicy
	client := jsonClient(func(request *http.Request) (int, any) {
		switch {
		case request.Method == http.MethodGet && request.URL.Path == meshPath+"/peer-policies":
			return http.StatusOK, []mesh.PeerPolicyView{{
				Peer:       mesh.Peer{ID: "abcdef1234567890", Name: "Lab"},
				Policy:     mesh.PeerPolicy{Caps: []string{"view"}, Devices: []string{"board"}},
				Restricted: true,
			}}
		case request.Method == http.MethodPut && request.URL.EscapedPath() == meshPath+"/peers/Lab/policy":
			if err := json.NewDecoder(request.Body).Decode(&lastBody); err != nil {
				t.Fatal(err)
			}
			return http.StatusOK, mesh.PeerPolicyView{
				Peer:       mesh.Peer{ID: "abcdef1234567890", Name: "Lab"},
				Policy:     mesh.PeerPolicy{Caps: lastBody.Caps, Devices: lastBody.Devices},
				Restricted: true,
			}
		case request.Method == http.MethodDelete && request.URL.EscapedPath() == meshPath+"/peers/Lab/policy":
			return http.StatusOK, map[string]any{}
		default:
			t.Fatalf("unexpected request %s %s", request.Method, request.URL.EscapedPath())
			return http.StatusNotFound, nil
		}
	})
	var output bytes.Buffer
	if err := peerPolicyCommand(t.Context(), client, nil, &output, false); err != nil {
		t.Fatal(err)
	}
	if text := output.String(); !strings.Contains(text, "abcdef123456") || !strings.Contains(text, "view") || !strings.Contains(text, "board") {
		t.Fatalf("policy table = %q", text)
	}
	output.Reset()
	if err := peerPolicyCommand(t.Context(), client, []string{"Lab", "--caps", "view, connect", "--devices", "board,probe"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if len(lastBody.Caps) != 2 || lastBody.Caps[1] != "connect" || len(lastBody.Devices) != 2 || lastBody.Devices[1] != "probe" {
		t.Fatalf("policy body = %+v", lastBody)
	}
	if !strings.Contains(output.String(), "caps=view,connect") {
		t.Fatalf("policy summary = %q", output.String())
	}
	output.Reset()
	if err := peerPolicyCommand(t.Context(), client, []string{"Lab", "--clear"}, &output, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "cleared") {
		t.Fatalf("clear output = %q", output.String())
	}
	for _, args := range [][]string{
		{"Lab"},
		{"Lab", "--clear", "--caps", "view"},
		{"Lab", "--caps"},
		{"Lab", "--unknown"},
	} {
		if err := peerPolicyCommand(t.Context(), client, args, &output, false); err == nil {
			t.Fatalf("arguments %v were accepted", args)
		}
	}
}
