package mesh

// Per-peer capability and device ACL. A peer without a policy entry keeps
// the pre-ACL behavior: every capability on every shared device. Once an
// operator stores a policy for a peer, only the listed capabilities and
// devices are allowed; an empty list on one axis means "no restriction on
// that axis". Denials are recorded in the audit log.

import (
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/anmh1205/anyusb/agent/platform"
)

// Capability names accepted by the peer ACL.
const (
	CapView    = "view"    // list shared devices and events
	CapConnect = "connect" // USB/IP lease and tunnel
	CapESP     = "esp"     // ESP jobs and job logs
	CapMonitor = "monitor" // ESP serial monitor stream
	CapTap     = "tap"     // remote serial tap stream
	CapDoctor  = "doctor"  // peer doctor report
	CapLog     = "log"     // peer service log tail
	CapService = "service" // debug relay / service tunnel
)

var peerCapabilities = []string{CapView, CapConnect, CapESP, CapMonitor, CapTap, CapDoctor, CapLog, CapService}

// PeerPolicy restricts one paired peer. Empty Devices means every shared
// device; empty Caps means every capability.
type PeerPolicy struct {
	Devices []string `json:"devices,omitempty"`
	Caps    []string `json:"caps,omitempty"`
}

// PeerPolicyView pairs a peer with its stored policy for the local API.
type PeerPolicyView struct {
	Peer       Peer       `json:"peer"`
	Policy     PeerPolicy `json:"policy"`
	Restricted bool       `json:"restricted"`
}

func normalizePeerPolicy(input PeerPolicy) (PeerPolicy, error) {
	policy := PeerPolicy{}
	for _, capability := range input.Caps {
		capability = strings.ToLower(strings.TrimSpace(capability))
		if capability == "" {
			continue
		}
		if !slices.Contains(peerCapabilities, capability) {
			return PeerPolicy{}, fmt.Errorf("%w: unknown capability %q; allowed: %s", platform.ErrInvalid, capability, strings.Join(peerCapabilities, ", "))
		}
		if !slices.Contains(policy.Caps, capability) {
			policy.Caps = append(policy.Caps, capability)
		}
	}
	for _, device := range input.Devices {
		device = strings.TrimSpace(device)
		if device == "" {
			return PeerPolicy{}, fmt.Errorf("%w: device IDs in a peer policy must not be empty", platform.ErrInvalid)
		}
		if !slices.Contains(policy.Devices, device) {
			policy.Devices = append(policy.Devices, device)
		}
	}
	sort.Strings(policy.Caps)
	sort.Strings(policy.Devices)
	return policy, nil
}

// peerAllowed reports whether a paired peer may use one capability on one
// device (device may be empty for peer-wide capabilities).
func (n *Node) peerAllowed(peer, capability, device string) bool {
	n.mu.Lock()
	policy, restricted := n.config.PeerPolicy[peer]
	n.mu.Unlock()
	if !restricted {
		return true
	}
	if len(policy.Caps) > 0 && !slices.Contains(policy.Caps, capability) {
		return false
	}
	if device != "" && len(policy.Devices) > 0 && !slices.Contains(policy.Devices, device) {
		return false
	}
	return true
}

// requirePeerCap enforces the ACL for a peer request and records a denial in
// the audit log when the policy blocks it.
func (n *Node) requirePeerCap(peer, capability, device string) error {
	if n.peerAllowed(peer, capability, device) {
		return nil
	}
	n.auditRecord(AuditRecord{
		Actor: peer, Action: "acl.denied", Device: device, Mode: capability, Result: "denied",
		Detail: "peer policy does not allow " + capability,
	})
	return withFailureCode("acl_denied", failure(http.StatusForbidden, "peer policy does not allow "+capability+" on this device"))
}

// leaseCapability maps a lease mode to the capability that guards it.
func leaseCapability(mode string) string {
	if mode == "service" {
		return CapService
	}
	return CapConnect
}

// leaseInfo returns the device and mode of a live lease owned by a peer.
func (n *Node) leaseInfo(owner, token string) (device, mode string, ok bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	le := n.currentLeaseLocked(owner, token)
	if le == nil {
		return "", "", false
	}
	return le.Device, le.Mode, true
}

// sharedForPeer lists shared devices visible to one peer under its policy.
func (n *Node) sharedForPeer(peer string) ([]SharedDevice, error) {
	devices, err := n.shared(n.ctx)
	if err != nil {
		return nil, err
	}
	filtered := make([]SharedDevice, 0, len(devices))
	for _, device := range devices {
		if n.peerAllowed(peer, CapView, device.ID) {
			filtered = append(filtered, device)
		}
	}
	return filtered, nil
}

func (n *Node) peerPolicies() []PeerPolicyView {
	n.mu.Lock()
	defer n.mu.Unlock()
	views := make([]PeerPolicyView, 0, len(n.config.Peers))
	for id, peer := range n.config.Peers {
		policy, restricted := n.config.PeerPolicy[id]
		views = append(views, PeerPolicyView{Peer: peer, Policy: policy, Restricted: restricted})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Peer.ID < views[j].Peer.ID })
	return views
}

func (n *Node) setPeerPolicy(query string, input PeerPolicy) (PeerPolicyView, error) {
	policy, err := normalizePeerPolicy(input)
	if err != nil {
		return PeerPolicyView{}, err
	}
	n.mu.Lock()
	peer, err := n.resolvePeerLocked(query)
	if err != nil {
		n.mu.Unlock()
		return PeerPolicyView{}, err
	}
	if n.config.PeerPolicy == nil {
		n.config.PeerPolicy = make(map[string]PeerPolicy)
	}
	previous, existed := n.config.PeerPolicy[peer.ID]
	n.config.PeerPolicy[peer.ID] = policy
	if err := n.saveLocked(); err != nil {
		if existed {
			n.config.PeerPolicy[peer.ID] = previous
		} else {
			delete(n.config.PeerPolicy, peer.ID)
		}
		n.mu.Unlock()
		return PeerPolicyView{}, err
	}
	n.mu.Unlock()
	detail := "caps=" + policyList(policy.Caps) + " devices=" + policyList(policy.Devices)
	n.auditRecord(AuditRecord{Actor: "local", Action: "peer.policy.set", Result: "ok", Detail: detail, RequestID: peer.ID})
	return PeerPolicyView{Peer: peer, Policy: policy, Restricted: true}, nil
}

func (n *Node) clearPeerPolicy(query string) error {
	n.mu.Lock()
	peer, err := n.resolvePeerLocked(query)
	if err != nil {
		n.mu.Unlock()
		return err
	}
	previous, existed := n.config.PeerPolicy[peer.ID]
	if existed {
		delete(n.config.PeerPolicy, peer.ID)
		if err := n.saveLocked(); err != nil {
			n.config.PeerPolicy[peer.ID] = previous
			n.mu.Unlock()
			return err
		}
	}
	n.mu.Unlock()
	n.auditRecord(AuditRecord{Actor: "local", Action: "peer.policy.clear", Result: "ok", RequestID: peer.ID})
	return nil
}

func policyList(values []string) string {
	if len(values) == 0 {
		return "all"
	}
	return strings.Join(values, ",")
}
