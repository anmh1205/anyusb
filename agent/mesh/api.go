package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anmh1205/anyusb/agent/esp"
	"github.com/anmh1205/anyusb/agent/platform"
	"github.com/coder/websocket"
)

type pairRequest struct{ Endpoint, Code string }

var requestIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{12,80}$`)

func (n *Node) ConfigureESP() {
	n.esp = esp.New(n.ctx, n.dir, n.BeginESP)
	n.esp.SetFinishHook(func(owner string, state esp.JobState) {
		result, detail := "ok", state.Operation+" "+state.Status
		if state.Status != "succeeded" {
			result = "error"
			if state.Error != "" {
				detail += ": " + state.Error
			}
		}
		n.auditRecord(AuditRecord{Actor: owner, Action: "esp.job.finish", Device: state.Device, Mode: "esp", Result: result, Detail: detail, RequestID: state.ID})
	})
}

func (n *Node) ESPCheck() platform.Check {
	if n.esp == nil {
		return platform.Check{Name: "esp", Detail: "ESP operations disabled"}
	}
	return n.esp.Doctor()
}

type localMeshInfo struct {
	Peer
	Addresses []string `json:"addresses,omitempty"`
	Tailscale string   `json:"tailscale,omitempty"`
}

func (n *Node) LocalHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/mesh/info", output(func(r *http.Request) (localMeshInfo, error) {
		addresses, tailscale := n.LocalNetworkInfo(r.Context())
		return localMeshInfo{Peer: Peer{ID: n.id, Name: n.name, Endpoint: n.address}, Addresses: addresses, Tailscale: tailscale}, nil
	}))
	mux.HandleFunc("POST /v1/mesh/invite", output(func(*http.Request) (invite, error) {
		invitation, err := n.newInvite()
		n.auditRecord(AuditRecord{Actor: "local", Action: "pair.invite", Result: auditResult(err), Detail: auditDetail(err)})
		return invitation, err
	}))
	mux.HandleFunc("POST /v1/mesh/pair", output(func(r *http.Request) (Peer, error) {
		var input pairRequest
		if err := inputJSON(r, &input); err != nil {
			return Peer{}, err
		}
		peer, err := n.pair(r.Context(), input.Endpoint, input.Code)
		n.auditRecord(AuditRecord{Actor: "local", Action: "pair.complete", Result: auditResult(err), Detail: auditDetail(err), RequestID: peer.ID})
		return peer, err
	}))
	mux.HandleFunc("GET /v1/mesh/discovery", output(func(r *http.Request) ([]Discovered, error) { return n.discover(r.Context()), nil }))
	mux.HandleFunc("GET /v1/mesh/pair-requests", output(func(r *http.Request) ([]approval, error) { return n.approvalsForUI(r.Context()), nil }))
	mux.HandleFunc("POST /v1/mesh/pair-requests", output(func(r *http.Request) (approval, error) {
		var input struct{ Endpoint, ID string }
		if err := inputJSON(r, &input); err != nil {
			return approval{}, err
		}
		return n.requestApproval(r.Context(), input.Endpoint, input.ID)
	}))
	mux.HandleFunc("POST /v1/mesh/pair-requests/{id}", empty(func(r *http.Request) error {
		var input struct{ Approve bool }
		if err := inputJSON(r, &input); err != nil {
			return err
		}
		err := n.decideApproval(r.PathValue("id"), input.Approve)
		decision := "declined"
		if input.Approve {
			decision = "approved"
		}
		n.auditRecord(AuditRecord{Actor: "local", Action: "pair.approval", Result: auditResult(err), Detail: decision + " " + auditDetail(err), RequestID: r.PathValue("id")})
		return err
	}))
	mux.HandleFunc("GET /v1/mesh/peers", output(func(*http.Request) ([]Peer, error) { return n.peers(), nil }))
	mux.HandleFunc("PUT /v1/mesh/peers/{peer}", output(func(r *http.Request) (Peer, error) {
		var input struct{ Endpoint string }
		if err := inputJSON(r, &input); err != nil {
			return Peer{}, err
		}
		endpoint, err := PeerEndpoint(input.Endpoint)
		if err != nil {
			return Peer{}, err
		}
		n.mu.Lock()
		peer, err := n.resolvePeerLocked(r.PathValue("peer"))
		if err != nil {
			n.mu.Unlock()
			return Peer{}, err
		}
		peer.Endpoint = endpoint
		err = n.addPeerLocked(peer)
		n.mu.Unlock()
		n.auditRecord(AuditRecord{Actor: "local", Action: "peer.address", Result: auditResult(err), Detail: endpoint + " " + auditDetail(err), RequestID: peer.ID})
		return peer, err
	}))
	mux.HandleFunc("DELETE /v1/mesh/peers/{peer}", empty(func(r *http.Request) error {
		err := n.revoke(r.PathValue("peer"))
		n.auditRecord(AuditRecord{Actor: "local", Action: "peer.revoke", Result: auditResult(err), Detail: r.PathValue("peer") + " " + auditDetail(err)})
		return err
	}))
	mux.HandleFunc("GET /v1/mesh/peer-policies", output(func(*http.Request) ([]PeerPolicyView, error) { return n.peerPolicies(), nil }))
	mux.HandleFunc("PUT /v1/mesh/peers/{peer}/policy", output(func(r *http.Request) (PeerPolicyView, error) {
		var input PeerPolicy
		if err := inputJSON(r, &input); err != nil {
			return PeerPolicyView{}, err
		}
		return n.setPeerPolicy(r.PathValue("peer"), input)
	}))
	mux.HandleFunc("DELETE /v1/mesh/peers/{peer}/policy", empty(func(r *http.Request) error { return n.clearPeerPolicy(r.PathValue("peer")) }))
	mux.HandleFunc("GET /v1/mesh/audit", output(func(r *http.Request) ([]AuditRecord, error) { return n.auditQuery(r.URL.Query()) }))
	mux.HandleFunc("GET /v1/mesh/services", output(func(*http.Request) (ServiceCatalogView, error) { return n.serviceCatalogView(), nil }))
	mux.HandleFunc("PUT /v1/mesh/services/{name}", output(func(r *http.Request) (ServiceStatus, error) {
		var input struct {
			Host string `json:"host"`
			Port int    `json:"port"`
		}
		if err := inputJSON(r, &input); err != nil {
			return ServiceStatus{}, err
		}
		return n.allowService(r.PathValue("name"), input.Host, input.Port)
	}))
	mux.HandleFunc("DELETE /v1/mesh/services/{name}", empty(func(r *http.Request) error { return n.removeService(r.PathValue("name")) }))
	mux.HandleFunc("GET /v1/mesh/forwards", output(func(*http.Request) ([]Forward, error) { return n.forwardViews(), nil }))
	mux.HandleFunc("POST /v1/mesh/forwards", output(func(r *http.Request) (Forward, error) {
		var input struct {
			Peer      string `json:"peer"`
			Device    string `json:"device"`
			Service   string `json:"service"`
			LocalPort int    `json:"local_port"`
		}
		if err := inputJSON(r, &input); err != nil {
			return Forward{}, err
		}
		return n.startForward(r.Context(), input.Peer, input.Device, input.Service, input.LocalPort)
	}))
	mux.HandleFunc("DELETE /v1/mesh/forwards/{id}", empty(func(r *http.Request) error { return n.stopForward(r.Context(), r.PathValue("id")) }))
	mux.HandleFunc("GET /v1/mesh/shares", output(func(r *http.Request) ([]SharedDevice, error) { return n.shared(r.Context()) }))
	mux.HandleFunc("PUT /v1/mesh/shares/{device}", empty(func(r *http.Request) error {
		err := n.setShared(r.Context(), r.PathValue("device"), true)
		n.auditRecord(AuditRecord{Actor: "local", Action: "share.enable", Device: r.PathValue("device"), Result: auditResult(err), Detail: auditDetail(err)})
		return err
	}))
	mux.HandleFunc("DELETE /v1/mesh/shares/{device}", empty(func(r *http.Request) error {
		err := n.setShared(r.Context(), r.PathValue("device"), false)
		n.auditRecord(AuditRecord{Actor: "local", Action: "share.disable", Device: r.PathValue("device"), Result: auditResult(err), Detail: auditDetail(err)})
		return err
	}))
	mux.HandleFunc("POST /v1/mesh/shares/{device}/force-release", output(func(r *http.Request) (LeaseFence, error) {
		device := r.PathValue("device")
		fence, err := n.forceRelease(device)
		detail := auditDetail(err)
		if err == nil {
			detail = "previous owner " + fence.Peer
		}
		n.auditRecord(AuditRecord{Actor: "local", Action: "lease.force_release", Device: device, Result: auditResult(err), Detail: detail, RequestID: fence.Peer})
		return fence, err
	}))
	mux.HandleFunc("GET /v1/mesh/connections", output(func(*http.Request) ([]Connection, error) { return n.connectionViews(), nil }))
	mux.HandleFunc("POST /v1/mesh/connections", output(func(r *http.Request) (Connection, error) {
		var input struct {
			Peer, Device string
			ConfirmRisk  bool `json:"confirm_risk"`
		}
		if err := inputJSON(r, &input); err != nil {
			return Connection{}, err
		}
		peer, err := n.findPeer(input.Peer)
		if err != nil {
			return Connection{}, err
		}
		connection, err := n.connectWithPolicy(r.Context(), peer, input.Device, input.ConfirmRisk)
		n.auditRecord(AuditRecord{Actor: "local", Action: "connection.connect", Device: input.Device, Mode: "usbip", Result: auditResult(err), Detail: "peer " + peer.ID + " " + auditDetail(err), RequestID: connection.ID})
		return connection, err
	}))
	mux.HandleFunc("DELETE /v1/mesh/connections/{id}", empty(func(r *http.Request) error {
		err := n.disconnect(r.Context(), r.PathValue("id"))
		n.auditRecord(AuditRecord{Actor: "local", Action: "connection.disconnect", Result: auditResult(err), Detail: auditDetail(err), RequestID: r.PathValue("id")})
		return err
	}))
	mux.HandleFunc("POST /v1/mesh/connections/{id}/probe", output(func(r *http.Request) (platform.ProbeResult, error) {
		var input struct{ Profile string }
		if err := inputJSON(r, &input); err != nil {
			return platform.ProbeResult{}, err
		}
		result, err := n.probeConnection(r.Context(), r.PathValue("id"), input.Profile)
		detail := input.Profile + " " + auditDetail(err)
		if err == nil {
			detail = fmt.Sprintf("%s ok=%t matched=%t %s", result.Profile, result.OK, result.Matched, result.Error)
		}
		n.auditRecord(AuditRecord{Actor: "local", Action: "probe.run", Result: auditResult(err), Detail: detail, RequestID: r.PathValue("id")})
		return result, err
	}))
	mux.HandleFunc("GET /v1/mesh/tap", output(func(*http.Request) (map[string]bool, error) { return n.tapStatus(), nil }))
	mux.HandleFunc("GET /v1/mesh/metrics", output(func(*http.Request) (MetricsSummary, error) { return n.metricsSummary(14), nil }))
	mux.HandleFunc("PUT /v1/mesh/tap/{device}", empty(func(r *http.Request) error {
		var input struct {
			Enabled bool `json:"enabled"`
		}
		if err := inputJSON(r, &input); err != nil {
			return err
		}
		err := n.setTapEnabled(r.Context(), r.PathValue("device"), input.Enabled)
		n.auditRecord(AuditRecord{Actor: "local", Action: "tap.toggle", Device: r.PathValue("device"), Result: auditResult(err), Detail: fmt.Sprintf("enabled=%t %s", input.Enabled, auditDetail(err))})
		return err
	}))
	mux.HandleFunc("GET /v1/mesh/tap/{device}/stream", func(w http.ResponseWriter, r *http.Request) {
		n.serveTap(w, r, r.PathValue("device"), "local")
	})
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/devices", n.forward(false, func(*http.Request) string { return "/v1/shared" }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/doctor", n.forward(false, func(*http.Request) string { return "/v1/doctor" }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/log-tail", n.forward(false, func(*http.Request) string { return "/v1/log-tail" }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/tap/{device}", n.forward(true, func(r *http.Request) string { return "/v1/tap/" + url.PathEscape(r.PathValue("device")) }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/events", n.forward(true, func(*http.Request) string { return "/v1/events" }))
	mux.HandleFunc("POST /v1/mesh/peers/{peer}/esp/{device}/jobs", n.forward(false, func(r *http.Request) string { return "/v1/esp/" + url.PathEscape(r.PathValue("device")) + "/jobs" }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/esp/{device}/monitor", n.forward(true, func(r *http.Request) string { return "/v1/esp/" + url.PathEscape(r.PathValue("device")) + "/monitor" }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/jobs/{id}", n.forward(false, func(r *http.Request) string { return "/v1/jobs/" + url.PathEscape(r.PathValue("id")) }))
	mux.HandleFunc("GET /v1/mesh/peers/{peer}/jobs/{id}/logs", n.forward(true, func(r *http.Request) string { return "/v1/jobs/" + url.PathEscape(r.PathValue("id")) + "/logs" }))
	return mux
}

func (n *Node) probeConnection(ctx context.Context, id, profile string) (platform.ProbeResult, error) {
	profile = strings.ToLower(strings.TrimSpace(profile))
	n.mu.Lock()
	connection := n.connections[id]
	if connection == nil || connection.State != "attached" || connection.Import == nil || connection.DeviceInfo == nil {
		n.mu.Unlock()
		return platform.ProbeResult{}, fmt.Errorf("%w: connection is not attached with device identity", platform.ErrConflict)
	}
	serial := connection.DeviceInfo.Serial
	profiles := slices.Clone(connection.DeviceInfo.Profiles)
	n.mu.Unlock()
	if !slices.Contains(profiles, profile) {
		return platform.ProbeResult{}, fmt.Errorf("%w: profile %q does not match the imported device", platform.ErrInvalid, profile)
	}
	return platform.RunProfileProbe(ctx, profile, serial)
}

func (n *Node) PeerHandler() http.Handler {
	pair := http.NewServeMux()
	pair.HandleFunc("GET /v1/pair/info", empty(func(*http.Request) error { return nil }))
	pair.HandleFunc("GET /v1/pair/identity", output(func(*http.Request) (Peer, error) {
		return Peer{ID: n.id, Name: n.name}, nil
	}))
	pair.HandleFunc("POST /v1/pair/approvals", output(func(r *http.Request) (approvalReply, error) {
		var input approvalStart
		if err := inputJSON(r, &input); err != nil {
			return approvalReply{}, err
		}
		return n.beginApproval(peerID(r), r.RemoteAddr, input)
	}))
	pair.HandleFunc("POST /v1/pair/approvals/{id}", empty(func(r *http.Request) error {
		var input struct{ Nonce []byte }
		if err := inputJSON(r, &input); err != nil {
			return err
		}
		return n.revealApproval(peerID(r), r.PathValue("id"), input.Nonce)
	}))
	pair.HandleFunc("GET /v1/pair/approvals/{id}", output(func(r *http.Request) (string, error) {
		return n.remoteApproval(peerID(r), r.PathValue("id"))
	}))
	pair.HandleFunc("POST /v1/pair/start", output(func(r *http.Request) (pairReply, error) {
		var input pairStart
		if err := inputJSON(r, &input); err != nil {
			return pairReply{}, err
		}
		if input.Endpoint == "" {
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				input.Endpoint = net.JoinHostPort(host, DefaultPeerPort)
			}
		}
		return n.beginPair(peerID(r), input)
	}))
	pair.HandleFunc("POST /v1/pair/finish", empty(func(r *http.Request) error {
		var input pairFinish
		if err := inputJSON(r, &input); err != nil {
			return err
		}
		err := n.finishPair(peerID(r), input)
		n.auditRecord(AuditRecord{Actor: peerID(r), Action: "pair.complete", Result: auditResult(err), Detail: auditDetail(err)})
		return err
	}))
	peer := http.NewServeMux()
	peer.HandleFunc("GET /v1/shared", output(func(r *http.Request) ([]SharedDevice, error) {
		if err := n.requirePeerCap(peerID(r), CapView, ""); err != nil {
			return nil, err
		}
		return n.sharedForPeer(peerID(r))
	}))
	peer.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) {
		if err := n.requirePeerCap(peerID(r), CapView, ""); err != nil {
			problem(w, err)
			return
		}
		n.serveEvents(w, r, peerID(r))
	})
	peer.HandleFunc("GET /v1/doctor", output(func(r *http.Request) ([]platform.Check, error) {
		if err := n.requirePeerCap(peerID(r), CapDoctor, ""); err != nil {
			return nil, err
		}
		return n.doctorForPeer(r.Context())
	}))
	peer.HandleFunc("GET /v1/tap/{device}", func(w http.ResponseWriter, r *http.Request) {
		device := r.PathValue("device")
		if err := n.requirePeerCap(peerID(r), CapTap, device); err != nil {
			problem(w, err)
			return
		}
		n.serveTap(w, r, device, peerID(r))
	})
	peer.HandleFunc("GET /v1/log-tail", output(func(r *http.Request) (LogTail, error) {
		if err := n.requirePeerCap(peerID(r), CapLog, ""); err != nil {
			return LogTail{}, err
		}
		return n.logTailForPeer(r.Context())
	}))
	peer.HandleFunc("POST /v1/leases", output(func(r *http.Request) (Lease, error) {
		var input struct {
			Device      string
			Mode        string
			Service     string
			ConfirmRisk bool `json:"confirm_risk"`
		}
		if err := inputJSON(r, &input); err != nil {
			return Lease{}, err
		}
		mode := input.Mode
		if mode == "" {
			mode = "usbip"
		}
		if mode != "usbip" && mode != "service" {
			return Lease{}, fmt.Errorf("%w: unsupported lease mode %q", platform.ErrInvalid, mode)
		}
		owner := peerID(r)
		if err := n.requirePeerCap(owner, leaseCapability(mode), input.Device); err != nil {
			return Lease{}, err
		}
		var lease Lease
		var err error
		detail := ""
		if mode == "service" {
			service := strings.ToLower(strings.TrimSpace(input.Service))
			if !serviceNamePattern.MatchString(service) {
				return Lease{}, fmt.Errorf("%w: service name is required for a service lease", platform.ErrInvalid)
			}
			lease, err = n.acquireService(r.Context(), owner, input.Device, service)
			detail = service + " " + auditDetail(err)
		} else {
			lease, err = n.acquireWithPolicy(r.Context(), owner, input.Device, mode, input.ConfirmRisk)
			detail = auditDetail(err)
		}
		n.auditRecord(AuditRecord{Actor: owner, Action: "lease.acquire", Device: input.Device, Mode: mode, Result: auditResult(err), Detail: detail, RequestID: lease.ID})
		return lease, err
	}))
	peer.HandleFunc("PUT /v1/leases/{id}", output(func(r *http.Request) (Lease, error) {
		owner := peerID(r)
		if device, mode, ok := n.leaseInfo(owner, r.PathValue("id")); ok {
			if err := n.requirePeerCap(owner, leaseCapability(mode), device); err != nil {
				return Lease{}, err
			}
		}
		return n.renew(owner, r.PathValue("id"))
	}))
	peer.HandleFunc("DELETE /v1/leases/{id}", empty(func(r *http.Request) error {
		owner := peerID(r)
		device, mode, ok := n.leaseInfo(owner, r.PathValue("id"))
		if ok {
			if err := n.requirePeerCap(owner, leaseCapability(mode), device); err != nil {
				return err
			}
		}
		err := n.release(owner, r.PathValue("id"))
		n.auditRecord(AuditRecord{Actor: owner, Action: "lease.release", Device: device, Mode: mode, Result: auditResult(err), Detail: auditDetail(err), RequestID: r.PathValue("id")})
		return err
	}))
	peer.HandleFunc("GET /v1/tunnel/{id}", func(w http.ResponseWriter, r *http.Request) { n.serveTunnel(w, r, peerID(r), r.PathValue("id")) })
	peer.HandleFunc("GET /v1/service/{id}", func(w http.ResponseWriter, r *http.Request) { n.serveService(w, r, peerID(r), r.PathValue("id")) })
	peer.HandleFunc("POST /v1/esp/{device}/jobs", func(w http.ResponseWriter, r *http.Request) {
		if n.esp == nil {
			problem(w, platform.ErrUnavailable)
			return
		}
		owner, device := peerID(r), r.PathValue("device")
		if err := n.requirePeerCap(owner, CapESP, device); err != nil {
			problem(w, err)
			return
		}
		id := r.Header.Get("Idempotency-Key")
		if id == "" {
			id = randomID()
		}
		if !requestIDPattern.MatchString(id) {
			problem(w, fmt.Errorf("%w: invalid Idempotency-Key", platform.ErrInvalid))
			return
		}
		job, err := n.esp.Start(w, r, owner, device, id)
		detail := r.URL.Query().Get("op") + " " + auditDetail(err)
		if err == nil {
			detail = job.Operation + " " + job.Status
		}
		n.auditRecord(AuditRecord{Actor: owner, Action: "esp.job.start", Device: device, Mode: "esp", Result: auditResult(err), Detail: detail, RequestID: id})
		if err != nil {
			problem(w, err)
			return
		}
		jsonResponse(w, http.StatusAccepted, job)
	})
	peer.HandleFunc("GET /v1/jobs/{id}", output(func(r *http.Request) (esp.Frame, error) {
		if n.esp == nil {
			return esp.Frame{}, platform.ErrUnavailable
		}
		job, err := n.esp.Job(peerID(r), r.PathValue("id"))
		if err != nil {
			return esp.Frame{}, err
		}
		frame, _ := job.Snapshot(0)
		if err := n.requirePeerCap(peerID(r), CapESP, frame.Job.Device); err != nil {
			return esp.Frame{}, err
		}
		return frame, nil
	}))
	peer.HandleFunc("GET /v1/jobs/{id}/logs", n.serveLogs)
	peer.HandleFunc("GET /v1/esp/{device}/monitor", func(w http.ResponseWriter, r *http.Request) {
		if n.esp == nil {
			problem(w, platform.ErrUnavailable)
			return
		}
		owner, device := peerID(r), r.PathValue("device")
		if err := n.requirePeerCap(owner, CapMonitor, device); err != nil {
			problem(w, err)
			return
		}
		n.auditRecord(AuditRecord{Actor: owner, Action: "esp.monitor", Device: device, Mode: "esp", Result: "ok", Detail: "session opened"})
		if err := n.esp.Monitor(w, r, owner, device); err != nil {
			problem(w, err)
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Header.Get("Origin") != "" {
			problem(w, failure(http.StatusForbidden, "peer endpoint requires an agent TLS connection"))
			return
		}
		if _, pattern := pair.Handler(r); pattern != "" {
			pair.ServeHTTP(w, r)
		} else {
			id := peerID(r)
			if !n.trusted(id) {
				problem(w, failure(http.StatusUnauthorized, "unpaired peer"))
				return
			}
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			go n.watchTrust(ctx, cancel, id)
			peer.ServeHTTP(w, r.WithContext(ctx))
		}
	})
}

func (n *Node) trusted(id string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, ok := n.config.Peers[id]
	return ok
}

func (n *Node) watchTrust(ctx context.Context, cancel context.CancelFunc, id string) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if !n.trusted(id) {
				cancel()
				return
			}
		}
	}
}

func (n *Node) revoke(query string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	resolved, err := n.resolvePeerLocked(query)
	if err != nil {
		if errors.Is(err, platform.ErrNotFound) {
			return nil
		}
		return err
	}
	id := resolved.ID
	peer, ok := n.config.Peers[id]
	if !ok {
		return nil
	}
	delete(n.config.Peers, id)
	policy, hadPolicy := n.config.PeerPolicy[id]
	delete(n.config.PeerPolicy, id)
	removedConnections := make(map[string]connectionIntent)
	for key, intent := range n.config.Connections {
		if intent.Peer == id {
			removedConnections[key] = intent
			delete(n.config.Connections, key)
		}
	}
	if err := n.saveLocked(); err != nil {
		n.config.Peers[id] = peer
		if hadPolicy {
			n.config.PeerPolicy[id] = policy
		}
		for key, intent := range removedConnections {
			n.config.Connections[key] = intent
		}
		return err
	}
	for key, req := range n.approvals {
		if req.Peer.ID == id {
			delete(n.approvals, key)
		}
	}
	for _, le := range n.leases {
		if le.Owner == id && !le.busy {
			n.closeLeaseLocked(le)
		}
	}
	for _, conn := range n.connections {
		if conn.Peer == id {
			conn.cancel()
		}
	}
	return nil
}

func (n *Node) peers() []Peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	peers := make([]Peer, 0, len(n.config.Peers))
	for _, peer := range n.config.Peers {
		peers = append(peers, peer)
	}
	sort.Slice(peers, func(i, j int) bool { return peers[i].ID < peers[j].ID })
	return peers
}

func (n *Node) resolvePeerLocked(query string) (Peer, error) {
	if peer, ok := n.config.Peers[query]; ok {
		return peer, nil
	}
	var matches []Peer
	lower := strings.ToLower(strings.TrimSpace(query))
	for _, peer := range n.config.Peers {
		if lower != "" && (strings.EqualFold(peer.Name, query) || (len(lower) >= 6 && strings.HasPrefix(strings.ToLower(peer.ID), lower))) {
			matches = append(matches, peer)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return Peer{}, fmt.Errorf("%w: peer %q", platform.ErrNotFound, query)
	default:
		return Peer{}, fmt.Errorf("%w: multiple peers match %q; use full peer ID", platform.ErrConflict, query)
	}
}

func (n *Node) findPeer(id string) (Peer, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	peer, err := n.resolvePeerLocked(id)
	if err != nil {
		return Peer{}, err
	}
	if peer.Endpoint == "" {
		return Peer{}, fmt.Errorf("%w: set the peer address first", platform.ErrInvalid)
	}
	return peer, nil
}

func (n *Node) connectionViews() []Connection {
	n.mu.Lock()
	defer n.mu.Unlock()
	views := make([]Connection, 0, len(n.connections))
	for _, conn := range n.connections {
		view := conn.Connection
		view.Stats = conn.statsSnapshot()
		views = append(views, view)
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func (n *Node) forward(upgrade bool, path func(*http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		peer, err := n.findPeer(r.PathValue("peer"))
		if err != nil {
			problem(w, err)
			return
		}
		query := r.URL.Query()
		query.Del("token")
		target := peerURL(peer.Endpoint, path(r)+"?"+query.Encode())
		client := n.peerClient(peer.ID)
		defer client.CloseIdleConnections()
		if upgrade {
			proxySocket(w, r, client, target)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		body := http.MaxBytesReader(w, r.Body, esp.MaxUpload)
		out, err := http.NewRequestWithContext(ctx, r.Method, target, body)
		if err != nil {
			problem(w, err)
			return
		}
		out.ContentLength = r.ContentLength
		out.Header.Set("Content-Type", r.Header.Get("Content-Type"))
		out.Header.Set("Idempotency-Key", r.Header.Get("Idempotency-Key"))
		res, err := client.Do(out)
		if err != nil {
			problem(w, failure(http.StatusBadGateway, err.Error()))
			return
		}
		defer res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized {
			problem(w, httpFailure{Status: http.StatusBadGateway, Code: "peer_revoked",
				Message: "Máy từ xa đã hủy ghép cặp hoặc chưa tin cậy máy này. Hãy ghép cặp lại."})
			return
		}
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, res.Body)
	}
}

func proxySocket(w http.ResponseWriter, r *http.Request, client *http.Client, target string) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	upstream, res, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		if res != nil {
			problem(w, failure(res.StatusCode, err.Error()))
		} else {
			problem(w, failure(http.StatusBadGateway, err.Error()))
		}
		return
	}
	defer upstream.CloseNow()
	downstream, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer downstream.CloseNow()
	upstream.SetReadLimit(2 << 20)
	downstream.SetReadLimit(32 << 10)
	done := make(chan struct{})
	go func() { defer close(done); defer cancel(); copyMessages(ctx, upstream, downstream) }()
	copyMessages(ctx, downstream, upstream)
	cancel()
	<-done
}

func copyMessages(ctx context.Context, dst, src *websocket.Conn) {
	for {
		kind, bytes, err := src.Read(ctx)
		if err != nil {
			return
		}
		if dst.Write(ctx, kind, bytes) != nil {
			return
		}
	}
}

func (n *Node) serveEvents(w http.ResponseWriter, r *http.Request, peer string) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())
	events, unsubscribe := n.subscribe()
	defer unsubscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			if peer != "" && event.Device != "" && !n.peerAllowed(peer, CapView, event.Device) {
				continue
			}
			if writeSocket(ctx, ws, event) != nil {
				return
			}
		}
	}
}

func (n *Node) serveLogs(w http.ResponseWriter, r *http.Request) {
	if n.esp == nil {
		problem(w, platform.ErrUnavailable)
		return
	}
	job, err := n.esp.Job(peerID(r), r.PathValue("id"))
	if err != nil {
		problem(w, err)
		return
	}
	frame, _ := job.Snapshot(0)
	if err := n.requirePeerCap(peerID(r), CapESP, frame.Job.Device); err != nil {
		problem(w, err)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())
	after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	for {
		frame, update := job.Snapshot(after)
		if writeSocket(ctx, ws, frame) != nil {
			return
		}
		if len(frame.Logs) > 0 {
			after = frame.Logs[len(frame.Logs)-1].Number
		}
		if frame.Job.Status != "running" {
			_ = ws.Close(websocket.StatusNormalClosure, "job completed")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-update:
		}
	}
}

// serveTap streams one device's tunnel tap frames as a websocket. The
// device owner must have enabled the tap for this device; a watcher that
// falls behind is dropped rather than slowing the relay.
func (n *Node) serveTap(w http.ResponseWriter, r *http.Request, device, actor string) {
	if !n.tapEnabled(device) {
		problem(w, failure(http.StatusForbidden,
			"Chưa bật giám sát dữ liệu COM cho thiết bị này trên máy có cắm thiết bị."))
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())
	frames, cancel := n.tapSubscribe(device)
	defer cancel()
	n.auditRecord(AuditRecord{Actor: actor, Action: "tap.watch", Device: device, Result: "ok", Detail: "stream opened"})
	for {
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-frames:
			if !ok || writeSocket(ctx, ws, frame) != nil {
				return
			}
		}
	}
}

// tapStatus reports which shared devices currently allow the tap.
func (n *Node) tapStatus() map[string]bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	status := make(map[string]bool, len(n.config.Taps))
	for device, enabled := range n.config.Taps {
		if enabled {
			status[device] = true
		}
	}
	return status
}

func writeSocket(ctx context.Context, ws *websocket.Conn, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return ws.Write(ctx, websocket.MessageText, payload)
}

func inputJSON(r *http.Request, target any) error {
	data, err := io.ReadAll(io.LimitReader(r.Body, 8193))
	if err != nil || len(data) > 8192 {
		return fmt.Errorf("%w: JSON body exceeds 8192 bytes", platform.ErrInvalid)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("%w: %v", platform.ErrInvalid, err)
	}
	return nil
}

func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var response httpFailure
	switch {
	case errors.As(err, &response):
		status = response.Status
	case errors.Is(err, platform.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, platform.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, platform.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, platform.ErrUnavailable):
		status = http.StatusServiceUnavailable
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		status = http.StatusGatewayTimeout
	}
	jsonResponse(w, status, map[string]string{"code": failureCode(err), "message": err.Error()})
}

func output[T any](operation func(*http.Request) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := operation(r)
		if err != nil {
			problem(w, err)
			return
		}
		jsonResponse(w, http.StatusOK, value)
	}
}

func empty(operation func(*http.Request) error) http.HandlerFunc {
	return output(func(r *http.Request) (struct{}, error) { return struct{}{}, operation(r) })
}
