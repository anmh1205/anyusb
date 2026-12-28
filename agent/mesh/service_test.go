package mesh

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
)

func startEchoServer(t *testing.T) (int, func()) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	_, rawPort, _ := net.SplitHostPort(listener.Addr().String())
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	return port, func() { listener.Close() }
}

func auditHas(node *Node, action string, match func(AuditRecord) bool) bool {
	records, err := node.auditQuery(url.Values{"action": {action}, "limit": {"1000"}})
	if err != nil {
		return false
	}
	for _, record := range records {
		if match == nil || match(record) {
			return true
		}
	}
	return false
}

func TestServiceAllowlistValidation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	for _, bad := range []struct {
		name, host string
		port       int
	}{
		{"Bad Name", "", 0},
		{"UPPER", "", 0},
		{"", "", 0},
		{"pyocd", "10.0.0.5", 5555},
		{"pyocd", "example.com", 5555},
		{"pyocd", "", 70000},
		{"pyocd", "", -1},
		{"custom-gdb", "", 0},
	} {
		if _, err := host.allowService(bad.name, bad.host, bad.port); !errors.Is(err, platform.ErrInvalid) {
			t.Fatalf("allowService(%q, %q, %d) = %v, want invalid", bad.name, bad.host, bad.port, err)
		}
	}
	status, err := host.allowService("pyocd", "", 0)
	if err != nil || status.Host != "127.0.0.1" || status.Port != 5555 || status.Description == "" {
		t.Fatalf("pyocd allowlist = %+v, %v", status, err)
	}
	status, err = host.allowService("custom-gdb", "localhost", 3334)
	if err != nil || status.Host != "127.0.0.1" || status.Port != 3334 {
		t.Fatalf("custom allowlist = %+v, %v", status, err)
	}
	view := host.serviceCatalogView()
	if len(view.Services) != 2 || len(view.Catalog) != 4 {
		t.Fatalf("catalog view = %+v", view)
	}
	if view.Services[0].Name != "custom-gdb" || view.Services[1].Name != "pyocd" {
		t.Fatalf("services not sorted: %+v", view.Services)
	}
	if err := host.removeService("custom-gdb"); err != nil {
		t.Fatal(err)
	}
	if err := host.removeService("custom-gdb"); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("removing an unknown service = %v", err)
	}
	if !auditHas(host, "service.allow", func(r AuditRecord) bool { return strings.Contains(r.Detail, "pyocd -> 127.0.0.1:5555") }) {
		t.Fatal("service.allow was not audited")
	}
	if !auditHas(host, "service.remove", func(r AuditRecord) bool { return r.Detail == "custom-gdb" }) {
		t.Fatal("service.remove was not audited")
	}
}

func TestServiceLeaseAndTunnelRelay(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	port, stopEcho := startEchoServer(t)
	defer stopEcho()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	if err := host.setShared(ctx, "board-a", true); err != nil {
		t.Fatal(err)
	}
	// A device exported for USB/IP must be withdrawn so the host-side tool can own it.
	if _, err := hostAdapter.Export(ctx, "1-4"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.allowService("pyocd", "", port); err != nil {
		t.Fatal(err)
	}
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.pair(ctx, address, invite.Code); err != nil {
		t.Fatal(err)
	}
	forward, err := client.startForward(ctx, host.id, "board-a", "pyocd", 0)
	if err != nil {
		t.Fatal(err)
	}
	if forward.State != "active" || forward.LeaseID == "" || !strings.HasPrefix(forward.Local, "127.0.0.1:") {
		t.Fatalf("forward = %+v", forward)
	}
	if !strings.Contains(forward.Hint, "pyocd gdbserver -uremote:"+forward.Local) {
		t.Fatalf("hint = %q", forward.Hint)
	}
	host.mu.Lock()
	le := host.leases["board-a"]
	host.mu.Unlock()
	if le == nil || le.Mode != "service" || le.Service != "pyocd" || le.Owner != client.id || !le.Online {
		t.Fatalf("host lease = %+v", le)
	}
	hostAdapter.mu.Lock()
	exported := hostAdapter.devices["board-a"].Exported
	hostAdapter.mu.Unlock()
	if exported {
		t.Fatal("service lease did not withdraw the USB/IP export")
	}

	conn, err := net.DialTimeout("tcp4", forward.Local, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("{\"probe\":\"pyocd-remote\"}\n")
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reply, payload) {
		t.Fatalf("relay reply = %q, want %q", reply, payload)
	}
	conn.Close()

	requireEventually(t, "service tunnel open and close audited", func() bool {
		return auditHas(host, "service.tunnel.open", func(r AuditRecord) bool {
			return r.Actor == client.id && r.Device == "board-a" && r.Mode == "service" && r.Result == "ok" && strings.Contains(r.Detail, "pyocd -> 127.0.0.1:"+strconv.Itoa(port))
		}) && auditHas(host, "service.tunnel.close", func(r AuditRecord) bool {
			return r.Actor == client.id && r.Device == "board-a" && r.Mode == "service"
		})
	})
	if !auditHas(host, "lease.acquire", func(r AuditRecord) bool {
		return r.Actor == client.id && r.Mode == "service" && r.Device == "board-a" && strings.Contains(r.Detail, "pyocd")
	}) {
		t.Fatal("service lease acquire was not audited")
	}
	if !auditHas(client, "service.forward.start", func(r AuditRecord) bool {
		return r.Device == "board-a" && r.Mode == "service" && strings.Contains(r.Detail, "pyocd")
	}) {
		t.Fatal("forward start was not audited on the client")
	}

	if err := client.stopForward(ctx, forward.ID); err != nil {
		t.Fatal(err)
	}
	requireEventually(t, "host released the service lease", func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return host.leases["board-a"] == nil
	})
	if len(client.forwardViews()) != 0 {
		t.Fatalf("forward still listed after stop: %+v", client.forwardViews())
	}
	if err := host.removeService("pyocd"); err != nil {
		t.Fatal(err)
	}
}

func TestServiceLeaseConflictsAndACL(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	second, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	if err := host.setShared(ctx, "board-a", true); err != nil {
		t.Fatal(err)
	}
	if _, err := host.allowService("pyocd", "", 5555); err != nil {
		t.Fatal(err)
	}
	for _, node := range []*Node{client, second} {
		invite, err := host.newInvite()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := node.pair(ctx, address, invite.Code); err != nil {
			t.Fatal(err)
		}
	}
	clientHTTP := client.peerClient(host.id)
	defer clientHTTP.CloseIdleConnections()
	secondHTTP := second.peerClient(host.id)
	defer secondHTTP.CloseIdleConnections()

	// Unknown service, missing service name and non-service modes are rejected.
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "nope"}); failureCode(err) != "service_not_allowed" {
		t.Fatalf("unknown service lease = %v", err)
	}
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service"}); !isHTTPStatus(err, http.StatusBadRequest) {
		t.Fatalf("missing service name = %v", err)
	}
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "esp"}); !isHTTPStatus(err, http.StatusBadRequest) {
		t.Fatalf("unsupported mode = %v", err)
	}

	serviceLease, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "pyocd"})
	if err != nil || serviceLease.Mode != "service" || serviceLease.Service != "pyocd" {
		t.Fatalf("service lease = %+v, %v", serviceLease, err)
	}
	// While the service lease owns the device, USB/IP and second service leases conflict.
	if _, err := call[Lease](ctx, secondHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"}); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("USB/IP lease during service lease = %v", err)
	}
	if _, err := call[Lease](ctx, secondHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "pyocd"}); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("second service lease = %v", err)
	}
	// Removing an allowlisted service with an active lease conflicts.
	if err := host.removeService("pyocd"); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("removeService during lease = %v", err)
	}
	// The service tunnel endpoint refuses a USB/IP lease id and unknown ids.
	if _, err := call[struct{}](ctx, clientHTTP, http.MethodGet, address, "/v1/service/"+serviceLease.ID, nil); err == nil {
		t.Fatal("plain GET to the service tunnel unexpectedly succeeded")
	}
	if _, err := call[struct{}](ctx, clientHTTP, http.MethodDelete, address, "/v1/leases/"+serviceLease.ID, nil); err != nil {
		t.Fatal(err)
	}
	requireEventually(t, "service lease released", func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return host.leases["board-a"] == nil
	})
	usbipLease, err := call[Lease](ctx, secondHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"})
	if err != nil || usbipLease.Mode != "usbip" {
		t.Fatalf("USB/IP lease after release = %+v, %v", usbipLease, err)
	}
	if _, err := call[struct{}](ctx, secondHTTP, http.MethodGet, address, "/v1/service/"+usbipLease.ID, nil); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("service tunnel with a USB/IP lease id = %v", err)
	}
	if _, err := call[struct{}](ctx, secondHTTP, http.MethodGet, address, "/v1/service/unknown-lease", nil); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("service tunnel with an unknown lease id = %v", err)
	}
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "pyocd"}); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("service lease during USB/IP lease = %v", err)
	}
	if _, err := call[struct{}](ctx, secondHTTP, http.MethodDelete, address, "/v1/leases/"+usbipLease.ID, nil); err != nil {
		t.Fatal(err)
	}
	requireEventually(t, "USB/IP lease released", func() bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		return host.leases["board-a"] == nil
	})

	// ACL: view-only denies the service lease; service-only allows it and denies USB/IP.
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Caps: []string{CapView}}); err != nil {
		t.Fatal(err)
	}
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "pyocd"}); failureCode(err) != "acl_denied" {
		t.Fatalf("service lease under view-only policy = %v", err)
	}
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Caps: []string{CapService}, Devices: []string{"board-a"}}); err != nil {
		t.Fatal(err)
	}
	allowed, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a", "mode": "service", "service": "pyocd"})
	if err != nil || allowed.Mode != "service" {
		t.Fatalf("service lease under service policy = %+v, %v", allowed, err)
	}
	if _, err := call[Lease](ctx, clientHTTP, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"}); failureCode(err) != "acl_denied" {
		t.Fatalf("USB/IP lease under service-only policy = %v", err)
	}
	if _, err := call[struct{}](ctx, clientHTTP, http.MethodDelete, address, "/v1/leases/"+allowed.ID, nil); err != nil {
		t.Fatal(err)
	}
}

func TestServiceForwardFailsWhenLeaseLost(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	if err := host.setShared(ctx, "board-a", true); err != nil {
		t.Fatal(err)
	}
	if _, err := host.allowService("openocd-gdb", "", 3333); err != nil {
		t.Fatal(err)
	}
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.pair(ctx, address, invite.Code); err != nil {
		t.Fatal(err)
	}
	forward, err := client.startForward(ctx, host.id, "board-a", "openocd-gdb", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(forward.Hint, `target remote `+forward.Local) {
		t.Fatalf("openocd hint = %q", forward.Hint)
	}
	if _, err := host.forceRelease("board-a"); err != nil {
		t.Fatalf("forceRelease on a service lease = %v", err)
	}
	requireEventually(t, "forward reports the lost lease", func() bool {
		views := client.forwardViews()
		return len(views) == 1 && views[0].State == "failed" && views[0].Error != ""
	})
	if conn, err := net.DialTimeout("tcp4", forward.Local, 500*time.Millisecond); err == nil {
		conn.Close()
		t.Fatal("local listener still accepts after the lease was lost")
	}
	if err := client.stopForward(ctx, forward.ID); err != nil {
		t.Fatal(err)
	}
	if len(client.forwardViews()) != 0 {
		t.Fatalf("failed forward still listed: %+v", client.forwardViews())
	}
	if !auditHas(client, "service.forward.stop", func(r AuditRecord) bool { return r.Result == "error" }) {
		t.Fatal("failed forward stop was not audited as an error")
	}
}

func TestServiceForwardRejectsBadArguments(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host, address := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.pair(ctx, address, invite.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := client.startForward(ctx, host.id, "board-a", "Bad Name", 0); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("bad service name = %v", err)
	}
	if _, err := client.startForward(ctx, host.id, "board-a", "pyocd", 70000); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("bad local port = %v", err)
	}
	if _, err := client.startForward(ctx, "no-such-peer", "board-a", "pyocd", 0); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("unknown peer = %v", err)
	}
	if _, err := client.startForward(ctx, host.id, "board-a", "pyocd", 0); failureCode(err) != "service_not_allowed" {
		t.Fatalf("service not allowlisted = %v", err)
	}
	if len(client.forwardViews()) != 0 {
		t.Fatalf("failed forwards leaked into the view: %+v", client.forwardViews())
	}
}
