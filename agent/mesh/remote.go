package mesh

import (
	"context"
	"net/http"

	"github.com/anmh1205/anyusb/agent/platform"
)

// LogTail is one snapshot of the peer agent's service log for the remote
// monitor; Source names the file when the agent keeps one.
type LogTail struct {
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
}

// LogTailProvider reads the local agent's own service log; the anyusbd
// process wires one in at startup. A nil provider means the agent does not
// keep a file log (console-only development or interactive runs).
type LogTailProvider func(context.Context) (LogTail, error)

// SetLogTail wires the log-tail provider exposed to paired peers under
// GET /v1/log-tail.
func (n *Node) SetLogTail(provider LogTailProvider) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.logTailProvider = provider
}

func (n *Node) doctorForPeer(ctx context.Context) ([]platform.Check, error) {
	return n.adapter.Doctor(ctx), nil
}

func (n *Node) logTailForPeer(ctx context.Context) (LogTail, error) {
	n.mu.Lock()
	provider := n.logTailProvider
	n.mu.Unlock()
	if provider == nil {
		return LogTail{}, failure(http.StatusNotImplemented,
			"this agent does not expose a service log over the peer channel (no file log enabled)")
	}
	return provider(ctx)
}
