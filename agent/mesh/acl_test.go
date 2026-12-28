package mesh

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"

	"github.com/anmh1205/anyusb/agent/platform"
	"github.com/coder/websocket"
)

type platformDevice = platform.Device

func jsonBody(t *testing.T, value any) *bytes.Reader {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(data)
}

func dialPeerEvents(ctx context.Context, client *http.Client, address string) (*websocket.Conn, *http.Response, error) {
	return websocket.Dial(ctx, peerURL(address, "/v1/events"), &websocket.DialOptions{HTTPClient: client})
}

// policyAdapter is a multi-device mock adapter for ACL and audit tests.
type policyAdapter struct {
	mu      sync.Mutex
	devices map[string]platform.Device
}

func (a *policyAdapter) ListLocalDevices(context.Context) ([]platform.Device, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := make([]platform.Device, 0, len(a.devices))
	for _, device := range a.devices {
		list = append(list, device)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, nil
}

func (a *policyAdapter) LocalSerialPorts(context.Context, string) ([]string, error) {
	return []string{"test-serial"}, nil
}

func (a *policyAdapter) Export(_ context.Context, id string) (platform.Device, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, device := range a.devices {
		if device.BusID == id || device.ID == id {
			device.Exported = true
			a.devices[key] = device
			return device, nil
		}
	}
	return platform.Device{}, platform.ErrNotFound
}

func (a *policyAdapter) Unexport(_ context.Context, id string) (platform.Device, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, device := range a.devices {
		if device.BusID == id || device.ID == id {
			device.Exported = false
			a.devices[key] = device
			return device, nil
		}
	}
	return platform.Device{}, platform.ErrNotFound
}

func (a *policyAdapter) ListRemote(context.Context, string) ([]platform.RemoteDevice, error) {
	return nil, nil
}
func (a *policyAdapter) ListImports(context.Context) ([]platform.Import, error) { return nil, nil }
func (a *policyAdapter) Attach(context.Context, string, string) (platform.Import, error) {
	return platform.Import{}, platform.ErrUnavailable
}
func (a *policyAdapter) Detach(context.Context, int) error { return nil }
func (a *policyAdapter) WatchHotplug(context.Context) (<-chan platform.HotplugEvent, error) {
	return nil, nil
}
func (a *policyAdapter) Doctor(context.Context) []platform.Check {
	return []platform.Check{{Name: "mock", OK: true, Detail: "policy test adapter"}}
}

func TestPeerPolicyEnforcesCapsAndDevices(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
		"board-b": {ID: "board-b", BusID: "2-9", VendorID: "303a", ProductID: "1001", Serial: "lab-b", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	for _, device := range []string{"board-a", "board-b"} {
		if err := host.setShared(ctx, device, true); err != nil {
			t.Fatal(err)
		}
	}
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	peer, err := client.pair(ctx, address, invite.Code)
	if err != nil {
		t.Fatal(err)
	}
	peerClient := client.peerClient(host.id)
	defer peerClient.CloseIdleConnections()

	shared, err := call[[]SharedDevice](ctx, peerClient, http.MethodGet, address, "/v1/shared", nil)
	if err != nil || len(shared) != 2 {
		t.Fatalf("unrestricted shared = %d, %v", len(shared), err)
	}

	// View-only policy: listing works, every other capability is denied.
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Caps: []string{CapView}}); err != nil {
		t.Fatal(err)
	}
	shared, err = call[[]SharedDevice](ctx, peerClient, http.MethodGet, address, "/v1/shared", nil)
	if err != nil || len(shared) != 2 {
		t.Fatalf("view-only shared = %d, %v", len(shared), err)
	}
	if _, err := call[Lease](ctx, peerClient, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"}); failureCode(err) != "acl_denied" {
		t.Fatalf("connect under view-only policy = %v", err)
	}
	if _, err := call[[]platform.Check](ctx, peerClient, http.MethodGet, address, "/v1/doctor", nil); failureCode(err) != "acl_denied" {
		t.Fatalf("doctor under view-only policy = %v", err)
	}
	if _, err := call[LogTail](ctx, peerClient, http.MethodGet, address, "/v1/log-tail", nil); failureCode(err) != "acl_denied" {
		t.Fatalf("log-tail under view-only policy = %v", err)
	}

	// Device-scoped policy: only board-b is visible and leaseable.
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Devices: []string{"board-b"}}); err != nil {
		t.Fatal(err)
	}
	shared, err = call[[]SharedDevice](ctx, peerClient, http.MethodGet, address, "/v1/shared", nil)
	if err != nil || len(shared) != 1 || shared[0].ID != "board-b" {
		t.Fatalf("device-scoped shared = %+v, %v", shared, err)
	}
	if _, err := call[Lease](ctx, peerClient, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"}); failureCode(err) != "acl_denied" {
		t.Fatalf("lease on disallowed device = %v", err)
	}
	lease, err := call[Lease](ctx, peerClient, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-b"})
	if err != nil || lease.Device != "board-b" {
		t.Fatalf("lease on allowed device = %+v, %v", lease, err)
	}
	if _, err := call[Lease](ctx, peerClient, http.MethodPut, address, "/v1/leases/"+lease.ID, nil); err != nil {
		t.Fatalf("renew on allowed device = %v", err)
	}
	if _, err := call[struct{}](ctx, peerClient, http.MethodDelete, address, "/v1/leases/"+lease.ID, nil); err != nil {
		t.Fatalf("release on allowed device = %v", err)
	}

	// Clearing the policy restores full access.
	if err := host.clearPeerPolicy(client.id); err != nil {
		t.Fatal(err)
	}
	shared, err = call[[]SharedDevice](ctx, peerClient, http.MethodGet, address, "/v1/shared", nil)
	if err != nil || len(shared) != 2 {
		t.Fatalf("cleared shared = %d, %v", len(shared), err)
	}
	lease, err = call[Lease](ctx, peerClient, http.MethodPost, address, "/v1/leases", map[string]string{"device": "board-a"})
	if err != nil {
		t.Fatalf("lease after clearing policy = %v", err)
	}
	if _, err := call[struct{}](ctx, peerClient, http.MethodDelete, address, "/v1/leases/"+lease.ID, nil); err != nil {
		t.Fatal(err)
	}

	// Unknown capabilities are rejected before anything is stored.
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Caps: []string{"root"}}); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("unknown capability error = %v", err)
	}
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Devices: []string{" "}}); !errors.Is(err, platform.ErrInvalid) {
		t.Fatalf("blank device error = %v", err)
	}

	// Denials and policy edits are in the durable audit log.
	denied, err := host.auditQuery(map[string][]string{"action": {"acl.denied"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(denied) != 4 {
		t.Fatalf("acl.denied records = %d, want 4: %+v", len(denied), denied)
	}
	for _, record := range denied {
		if record.Actor != client.id || record.Result != "denied" {
			t.Fatalf("unexpected denial record %+v", record)
		}
	}
	policies, err := host.auditQuery(map[string][]string{"action": {"peer.policy"}})
	if err != nil || len(policies) != 3 {
		t.Fatalf("peer.policy records = %d, %v", len(policies), err)
	}
	_ = peer
}

func TestPeerPolicyLocalAPIAndPersistence(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.pair(ctx, address, invite.Code); err != nil {
		t.Fatal(err)
	}
	peerID := client.id
	handler := host.LocalHandler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, "/v1/mesh/peers/"+peerID+"/policy",
		jsonBody(t, map[string]any{"caps": []string{"view", "connect"}, "devices": []string{"board-a"}})))
	if recorder.Code != http.StatusOK {
		t.Fatalf("set policy status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var view PeerPolicyView
	if err := json.Unmarshal(recorder.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.Restricted || len(view.Policy.Caps) != 2 || len(view.Policy.Devices) != 1 || view.Policy.Caps[0] != "connect" {
		t.Fatalf("policy view = %+v", view)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/mesh/peer-policies", nil))
	var views []PeerPolicyView
	if err := json.Unmarshal(recorder.Body.Bytes(), &views); err != nil || len(views) != 1 || !views[0].Restricted {
		t.Fatalf("policy list = %+v, %v", views, err)
	}
	// The policy survives a node restart (persisted in state.json).
	restarted, err := New(ctx, hostAdapter, host.dir, "AnyUSB test", "", "127.0.0.1:3240")
	if err != nil {
		t.Fatal(err)
	}
	if restarted.peerAllowed(peerID, CapConnect, "board-a") != true || restarted.peerAllowed(peerID, CapESP, "board-a") != false || restarted.peerAllowed(peerID, CapConnect, "board-b") != false {
		t.Fatalf("restarted policy not enforced: %+v", restarted.config.PeerPolicy)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/v1/mesh/peers/"+peerID+"/policy", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("clear policy status = %d: %s", recorder.Code, recorder.Body.String())
	}
	if !host.peerAllowed(peerID, CapESP, "board-b") {
		t.Fatal("cleared policy still restricts")
	}
	// Revoking the peer drops its policy too.
	if _, err := host.setPeerPolicy(peerID, PeerPolicy{Caps: []string{CapView}}); err != nil {
		t.Fatal(err)
	}
	if err := host.revoke(peerID); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	_, leftover := host.config.PeerPolicy[peerID]
	host.mu.Unlock()
	if leftover {
		t.Fatal("revoked peer kept its policy")
	}
}

func TestPeerPolicyFiltersEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platform.Device{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
		"board-b": {ID: "board-b", BusID: "2-9", VendorID: "303a", ProductID: "1001", Serial: "lab-b", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.pair(ctx, address, invite.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := host.setPeerPolicy(client.id, PeerPolicy{Devices: []string{"board-a"}}); err != nil {
		t.Fatal(err)
	}
	peerClient := client.peerClient(host.id)
	defer peerClient.CloseIdleConnections()
	ws, _, err := dialPeerEvents(ctx, peerClient, address)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	// Drain the snapshot marker, then publish one allowed and one blocked event.
	if _, _, err := ws.Read(ctx); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	host.publishLocked("arrived", "board-b")
	host.publishLocked("arrived", "board-a")
	host.mu.Unlock()
	_, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var event Event
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	if event.Device != "board-a" {
		t.Fatalf("event filter leaked device %q", event.Device)
	}
}
