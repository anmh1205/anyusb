package mesh

// Debug relay / service tunnel (B2 Phase 1): relay one allowlisted loopback
// TCP service on the host — pyOCD remote probe, OpenOCD/GDB RSP, J-Link
// Remote Server, RFC 2217 — to a paired peer over the existing mutual-TLS
// peer plane. The host keeps an explicit allowlist of loopback targets; a
// peer acquires a lease in mode "service" for a shared device (which
// withdraws any USB/IP export so the host-side tool can own the probe) and
// then opens GET /v1/service/{leaseID}. The client side opens a loopback
// listener and relays each local connection through that WebSocket.

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
	"github.com/coder/websocket"
)

const serviceProtocol = "anyusb-service-v1"

var serviceNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// ServicePreset is one known debug service with its default loopback port.
type ServicePreset struct {
	Name        string `json:"name"`
	DefaultPort int    `json:"default_port"`
	Description string `json:"description"`
}

var serviceCatalog = []ServicePreset{
	{Name: "pyocd", DefaultPort: 5555, Description: "pyOCD remote probe (line-delimited JSON)"},
	{Name: "openocd-gdb", DefaultPort: 3333, Description: "OpenOCD / GDB RSP server"},
	{Name: "jlink-remote", DefaultPort: 19020, Description: "SEGGER J-Link Remote Server"},
	{Name: "rfc2217", DefaultPort: 4000, Description: "RFC 2217 serial-over-TCP"},
}

// ServiceTarget is one allowlisted loopback service on the host.
type ServiceTarget struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Description string `json:"description,omitempty"`
}

// ServiceStatus is one allowlisted service plus its active service lease.
type ServiceStatus struct {
	ServiceTarget
	LeaseID string `json:"lease_id,omitempty"`
	Owner   string `json:"owner,omitempty"`
	Online  bool   `json:"online,omitempty"`
}

// ServiceCatalogView is the local API view of the allowlist and presets.
type ServiceCatalogView struct {
	Services []ServiceStatus `json:"services"`
	Catalog  []ServicePreset `json:"catalog"`
}

// Forward is one client-side service relay session.
type Forward struct {
	ID      string `json:"id"`
	Peer    string `json:"peer"`
	Device  string `json:"device"`
	Service string `json:"service"`
	Local   string `json:"local"`
	Hint    string `json:"hint,omitempty"`
	LeaseID string `json:"lease_id,omitempty"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

type forwardSession struct {
	Forward
	cancel   context.CancelFunc
	done     chan struct{}
	listener net.Listener
}

func servicePreset(name string) (ServicePreset, bool) {
	for _, preset := range serviceCatalog {
		if preset.Name == name {
			return preset, true
		}
	}
	return ServicePreset{}, false
}

func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "::1"
}

// allowService adds or updates one loopback service in the host allowlist.
func (n *Node) allowService(name, host string, port int) (ServiceStatus, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !serviceNamePattern.MatchString(name) {
		return ServiceStatus{}, fmt.Errorf("%w: service name must match %s", platform.ErrInvalid, serviceNamePattern.String())
	}
	host = strings.TrimSpace(host)
	if host == "" || strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	if !isLoopbackHost(host) {
		return ServiceStatus{}, fmt.Errorf("%w: service target must be a loopback address (127.0.0.1 or ::1)", platform.ErrInvalid)
	}
	preset, known := servicePreset(name)
	if port == 0 {
		if !known {
			return ServiceStatus{}, fmt.Errorf("%w: port is required for a service outside the built-in catalog", platform.ErrInvalid)
		}
		port = preset.DefaultPort
	}
	if port < 1 || port > 65535 {
		return ServiceStatus{}, fmt.Errorf("%w: port must be between 1 and 65535", platform.ErrInvalid)
	}
	target := ServiceTarget{Name: name, Host: host, Port: port}
	if known {
		target.Description = preset.Description
	}
	n.mu.Lock()
	if n.config.Services == nil {
		n.config.Services = make(map[string]ServiceTarget)
	}
	previous, existed := n.config.Services[name]
	n.config.Services[name] = target
	if err := n.saveLocked(); err != nil {
		if existed {
			n.config.Services[name] = previous
		} else {
			delete(n.config.Services, name)
		}
		n.mu.Unlock()
		return ServiceStatus{}, err
	}
	n.mu.Unlock()
	n.auditRecord(AuditRecord{Actor: "local", Action: "service.allow", Mode: "service", Result: "ok",
		Detail: name + " -> " + net.JoinHostPort(host, strconv.Itoa(port))})
	return ServiceStatus{ServiceTarget: target}, nil
}

// removeService drops one service from the host allowlist unless a service
// lease is using it.
func (n *Node) removeService(name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	n.mu.Lock()
	previous, existed := n.config.Services[name]
	if !existed {
		n.mu.Unlock()
		return fmt.Errorf("%w: service %q is not in the allowlist", platform.ErrNotFound, name)
	}
	for _, le := range n.leases {
		if le.Mode == "service" && le.Service == name && !le.Closing {
			n.mu.Unlock()
			return fmt.Errorf("%w: service %q has an active lease", platform.ErrConflict, name)
		}
	}
	delete(n.config.Services, name)
	if err := n.saveLocked(); err != nil {
		n.config.Services[name] = previous
		n.mu.Unlock()
		return err
	}
	n.mu.Unlock()
	n.auditRecord(AuditRecord{Actor: "local", Action: "service.remove", Mode: "service", Result: "ok", Detail: name})
	return nil
}

func (n *Node) serviceCatalogView() ServiceCatalogView {
	n.mu.Lock()
	defer n.mu.Unlock()
	view := ServiceCatalogView{Services: make([]ServiceStatus, 0, len(n.config.Services)), Catalog: append([]ServicePreset(nil), serviceCatalog...)}
	for _, target := range n.config.Services {
		status := ServiceStatus{ServiceTarget: target}
		for _, le := range n.leases {
			if le.Mode == "service" && le.Service == target.Name && !le.Closing {
				status.LeaseID, status.Owner, status.Online = le.ID, le.Owner, le.Online
				break
			}
		}
		view.Services = append(view.Services, status)
	}
	sort.Slice(view.Services, func(i, j int) bool { return view.Services[i].Name < view.Services[j].Name })
	return view
}

// acquireService grants a lease in mode "service" for one shared device and
// one allowlisted service. Any USB/IP export is withdrawn so the host-side
// tool (pyOCD server, OpenOCD, J-Link Remote Server) can own the probe.
func (n *Node) acquireService(ctx context.Context, owner, device, service string) (Lease, error) {
	n.hostMu.Lock()
	defer n.hostMu.Unlock()
	n.mu.Lock()
	if _, ok := n.config.Peers[owner]; !ok {
		n.mu.Unlock()
		return Lease{}, failure(http.StatusForbidden, "peer has been revoked")
	}
	target, allowed := n.config.Services[service]
	if !allowed {
		n.mu.Unlock()
		return Lease{}, withFailureCode("service_not_allowed", failure(http.StatusForbidden, "service "+service+" is not in the host allowlist"))
	}
	if !isLoopbackHost(target.Host) {
		n.mu.Unlock()
		return Lease{}, withFailureCode("service_not_allowed", failure(http.StatusForbidden, "service target is not loopback"))
	}
	if fence, blocked := n.config.Fences[leaseFenceKey(owner, device)]; blocked && time.Now().Before(fence.Until) {
		n.mu.Unlock()
		return Lease{}, withFailureCode("force_release_cooldown", fmt.Errorf("%w: lease was force-released; retry after %s", platform.ErrConflict, fence.Until.Format(time.RFC3339)))
	}
	if current := n.leases[device]; current != nil {
		if current.Owner == owner && current.Mode == "service" && current.Service == service && !current.Closing {
			current.Expires = time.Now().Add(leaseTTL)
			leaseCopy := current.Lease
			n.mu.Unlock()
			return leaseCopy, nil
		}
		peer := n.config.Peers[current.Owner]
		label := peer.Name
		if label == "" {
			label = current.Owner
		}
		modeLabel := current.Mode
		n.mu.Unlock()
		return Lease{}, fmt.Errorf("%w: leased to %s (%s)", platform.ErrConflict, label, modeLabel)
	}
	variants := slices.Clone(n.config.Shares[device])
	n.mu.Unlock()

	devices, err := snapshot(ctx, n.adapter)
	if err != nil {
		return Lease{}, err
	}
	d := devices[device]
	if d.ID == "" || !slices.Contains(variants, describe(d)) {
		return Lease{}, fmt.Errorf("%w: device is absent or its current USB identity was not shared", platform.ErrNotFound)
	}
	if d.SharePolicy == platform.ShareBlock {
		return Lease{}, withFailureCode("policy_blocked", fmt.Errorf("%w: this USB device is outside the whole-device share boundary", platform.ErrInvalid))
	}
	if d.Exported {
		d, err = n.adapter.Unexport(ctx, d.BusID)
		if err != nil {
			return Lease{}, err
		}
	}
	if d.ID != device || !slices.Contains(variants, describe(d)) {
		return Lease{}, fmt.Errorf("%w: device changed while preparing the lease", platform.ErrConflict)
	}

	n.mu.Lock()
	if _, ok := n.config.Peers[owner]; !ok {
		n.mu.Unlock()
		return Lease{}, failure(http.StatusForbidden, "peer has been revoked")
	}
	if fence, blocked := n.config.Fences[leaseFenceKey(owner, device)]; blocked && time.Now().Before(fence.Until) {
		n.mu.Unlock()
		return Lease{}, withFailureCode("force_release_cooldown", fmt.Errorf("%w: lease was force-released; retry after %s", platform.ErrConflict, fence.Until.Format(time.RFC3339)))
	}
	if n.leases[device] != nil || !slices.Contains(n.config.Shares[device], describe(d)) {
		n.mu.Unlock()
		return Lease{}, fmt.Errorf("%w: device state changed while preparing the lease", platform.ErrConflict)
	}
	if n.generations == nil {
		n.generations = make(map[string]uint64)
	}
	generation := n.generations[device] + 1
	n.generations[device] = generation
	le := &lease{Lease: Lease{ID: randomID(), Device: device, Owner: owner, Mode: "service", Service: service,
		BusID: d.BusID, DeviceInfo: &d, Online: true, Expires: time.Now().Add(leaseTTL)}, device: d}
	le.Generation = generation
	n.leases[device] = le
	n.publishLocked("leased", device)
	leaseCopy := le.Lease
	n.mu.Unlock()
	return leaseCopy, nil
}

// serveService relays one peer WebSocket to the allowlisted loopback target
// of a live service lease. One active tunnel per lease, like the USB/IP
// tunnel.
func (n *Node) serveService(w http.ResponseWriter, r *http.Request, owner, token string) {
	if device, mode, ok := n.leaseInfo(owner, token); ok {
		if err := n.requirePeerCap(owner, leaseCapability(mode), device); err != nil {
			problem(w, err)
			return
		}
	}
	n.mu.Lock()
	le := n.currentLeaseLocked(owner, token)
	if le == nil || le.Mode != "service" || le.Closing || !le.Online || time.Now().After(le.Expires) || le.stopTunnel != nil {
		n.mu.Unlock()
		problem(w, failure(http.StatusConflict, "service lease is unavailable"))
		return
	}
	target, allowed := n.config.Services[le.Service]
	if !allowed || !isLoopbackHost(target.Host) {
		n.mu.Unlock()
		problem(w, failure(http.StatusConflict, "service is no longer allowed"))
		return
	}
	device, service, leaseID := le.Device, le.Service, le.ID
	ctx, stop := context.WithCancel(r.Context())
	done := make(chan struct{})
	le.stopTunnel = stop
	le.tunnelDone = done
	n.mu.Unlock()
	defer func() {
		stop()
		n.mu.Lock()
		if le.tunnelDone == done {
			le.stopTunnel = nil
			le.tunnelDone = nil
		}
		n.mu.Unlock()
		close(done)
	}()
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{serviceProtocol}})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	if ws.Subprotocol() != serviceProtocol {
		return
	}
	address := net.JoinHostPort(target.Host, strconv.Itoa(target.Port))
	tcp, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		n.auditRecord(AuditRecord{Actor: owner, Action: "service.tunnel.open", Device: device, Mode: "service", Result: "error",
			Detail: service + ": " + err.Error(), RequestID: leaseID})
		_ = ws.Close(websocket.StatusInternalError, "service backend unavailable")
		return
	}
	defer tcp.Close()
	stopRead := context.AfterFunc(ctx, func() { _ = tcp.Close() })
	defer stopRead()
	n.auditRecord(AuditRecord{Actor: owner, Action: "service.tunnel.open", Device: device, Mode: "service", Result: "ok",
		Detail: service + " -> " + address, RequestID: leaseID})
	go keepaliveLoop(ctx, stop, ws)
	stream := websocket.NetConn(ctx, ws, websocket.MessageBinary)
	result := relayWithProgress(ctx, tcp, stream, nil, nil)
	n.auditRecord(AuditRecord{Actor: owner, Action: "service.tunnel.close", Device: device, Mode: "service", Result: "ok",
		Detail: service + " " + result.Reason, RequestID: leaseID})
}

// startForward opens a loopback listener on the client side, acquires a
// service lease from the paired peer and relays every local connection
// through the peer's /v1/service/{leaseID} WebSocket.
func (n *Node) startForward(ctx context.Context, peerQuery, device, service string, localPort int) (Forward, error) {
	service = strings.ToLower(strings.TrimSpace(service))
	if !serviceNamePattern.MatchString(service) {
		return Forward{}, fmt.Errorf("%w: service name must match %s", platform.ErrInvalid, serviceNamePattern.String())
	}
	if localPort < 0 || localPort > 65535 {
		return Forward{}, fmt.Errorf("%w: local port must be between 0 and 65535", platform.ErrInvalid)
	}
	peer, err := n.findPeer(peerQuery)
	if err != nil {
		return Forward{}, err
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)))
	if err != nil {
		return Forward{}, err
	}
	client := n.peerClient(peer.ID)
	attemptCtx, cancelAttempt := context.WithTimeout(ctx, 8*time.Second)
	le, err := call[Lease](attemptCtx, client, http.MethodPost, peer.Endpoint, "/v1/leases", struct {
		Device  string `json:"device"`
		Mode    string `json:"mode"`
		Service string `json:"service"`
	}{device, "service", service})
	cancelAttempt()
	if err != nil {
		listener.Close()
		client.CloseIdleConnections()
		return Forward{}, err
	}
	local := listener.Addr().String()
	forward := Forward{ID: randomID(), Peer: peer.ID, Device: device, Service: service, Local: local,
		Hint: serviceHint(service, local), LeaseID: le.ID, State: "active"}
	lifetime, cancel := context.WithCancel(n.ctx)
	session := &forwardSession{Forward: forward, cancel: cancel, done: make(chan struct{}), listener: listener}
	n.mu.Lock()
	if n.forwards == nil {
		n.forwards = make(map[string]*forwardSession)
	}
	n.forwards[session.ID] = session
	n.mu.Unlock()
	go n.maintainForward(lifetime, session, peer, client, le)
	n.auditRecord(AuditRecord{Actor: "local", Action: "service.forward.start", Device: device, Mode: "service", Result: "ok",
		Detail: peer.ID + " " + service + " " + local, RequestID: session.ID})
	return forward, nil
}

func (n *Node) maintainForward(ctx context.Context, session *forwardSession, peer Peer, client *http.Client, le Lease) {
	defer close(session.done)
	defer client.CloseIdleConnections()
	defer session.listener.Close()
	stopAccept := context.AfterFunc(ctx, func() { _ = session.listener.Close() })
	defer stopAccept()
	go func() {
		for {
			tcp, err := session.listener.Accept()
			if err != nil {
				return
			}
			go n.handleForwardConn(ctx, session, peer, client, tcp)
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	lastRenewed := time.Now()
	for {
		select {
		case <-ctx.Done():
			n.releasePeer(client, peer, le.ID)
			n.finishForward(session, "ended", "")
			return
		case <-ticker.C:
		}
		round, cancel := context.WithTimeout(ctx, 4*time.Second)
		current, err := call[Lease](round, client, http.MethodPut, peer.Endpoint, "/v1/leases/"+url.PathEscape(le.ID), nil)
		cancel()
		if err == nil {
			le = current
			lastRenewed = time.Now()
			continue
		}
		if time.Since(lastRenewed) >= leaseTTL || isHTTPStatus(err, http.StatusNotFound) ||
			isHTTPStatus(err, http.StatusForbidden) || isHTTPStatus(err, http.StatusUnauthorized) {
			_ = session.listener.Close()
			n.finishForward(session, "failed", err.Error())
			session.cancel()
			return
		}
	}
}

func (n *Node) finishForward(session *forwardSession, state, message string) {
	n.mu.Lock()
	session.State, session.Error = state, message
	n.mu.Unlock()
	result := "ok"
	if state == "failed" {
		result = "error"
	}
	n.auditRecord(AuditRecord{Actor: "local", Action: "service.forward.stop", Device: session.Device, Mode: "service", Result: result,
		Detail: state + " " + message, RequestID: session.ID})
}

func (n *Node) handleForwardConn(ctx context.Context, session *forwardSession, peer Peer, client *http.Client, tcp net.Conn) {
	defer tcp.Close()
	tunnelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	target := peerURL(peer.Endpoint, "/v1/service/"+url.PathEscape(session.LeaseID))
	ws, _, err := websocket.Dial(tunnelCtx, target, &websocket.DialOptions{HTTPClient: client, Subprotocols: []string{serviceProtocol}})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	if ws.Subprotocol() != serviceProtocol {
		return
	}
	go keepaliveLoop(tunnelCtx, cancel, ws)
	relayWithProgress(tunnelCtx, tcp, websocket.NetConn(tunnelCtx, ws, websocket.MessageBinary), nil, nil)
}

func (n *Node) stopForward(ctx context.Context, id string) error {
	n.mu.Lock()
	session := n.forwards[id]
	n.mu.Unlock()
	if session == nil {
		return nil
	}
	session.cancel()
	select {
	case <-session.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	n.mu.Lock()
	delete(n.forwards, id)
	n.mu.Unlock()
	return nil
}

func (n *Node) forwardViews() []Forward {
	n.mu.Lock()
	defer n.mu.Unlock()
	views := make([]Forward, 0, len(n.forwards))
	for _, session := range n.forwards {
		views = append(views, session.Forward)
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func serviceHint(service, local string) string {
	_, port, _ := net.SplitHostPort(local)
	switch service {
	case "pyocd":
		return "pyocd gdbserver -uremote:" + local
	case "openocd-gdb":
		return `gdb -ex "target remote ` + local + `"`
	case "jlink-remote":
		if port == "19020" {
			return "JLinkGDBServer -IP 127.0.0.1 (J-Link Commander: IP 127.0.0.1)"
		}
		return "J-Link Remote Server LAN expects port 19020; use --local-port 19020 (current " + local + ")"
	case "rfc2217":
		return "pyserial rfc2217://" + local
	default:
		return local
	}
}
