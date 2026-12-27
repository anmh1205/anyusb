package mesh

// Usage metrics for the local dashboard, accumulated from the same events
// the event store already publishes: device attach counts per day, how long
// each device stayed attached, and per-peer lease seconds. Counters live in
// memory, are persisted to metrics.json in the state dir (throttled), and
// are loaded again on start so the dashboard survives restarts.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// metricsDay holds one local day's counters.
type metricsDay struct {
	Attach     int                       `json:"attach"`
	Reattach   int                       `json:"reattach"`
	Disconnect int                       `json:"disconnect"`
	Devices    map[string]*metricsDevice `json:"devices"`
}

// metricsDevice counts one device's activity within a day.
type metricsDevice struct {
	Attach   int     `json:"attach"`
	Reattach int     `json:"reattach"`
	Seconds  float64 `json:"attached_seconds"`
}

// metricsPeer counts one peer's lease usage across days.
type metricsPeer struct {
	Leases       int     `json:"leases"`
	LeaseSeconds float64 `json:"lease_seconds"`
	LastLeaseAt  string  `json:"last_lease_at,omitempty"`
}

type metrics struct {
	mu        sync.Mutex `json:"-"`
	days      map[string]*metricsDay
	peers     map[string]*metricsPeer
	dirty     bool
	attached  map[string]time.Time // device -> attached since
	leasedAt  map[string]time.Time // device -> lease held since
	lastFlush time.Time
}

// metricsRecorder is the Node's collector; nil until the first event.
func (n *Node) initMetrics() {
	n.metricsMu.Lock()
	defer n.metricsMu.Unlock()
	if n.metricsData != nil {
		return
	}
	n.metricsData = &metrics{
		days:     map[string]*metricsDay{},
		peers:    map[string]*metricsPeer{},
		attached: map[string]time.Time{},
		leasedAt: map[string]time.Time{},
	}
	n.metricsData.load(filepath.Join(n.dir, "metrics.json"))
}

func (m *metrics) load(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var stored struct {
		Days  map[string]*metricsDay  `json:"days"`
		Peers map[string]*metricsPeer `json:"peers"`
	}
	if json.Unmarshal(data, &stored) != nil {
		return
	}
	m.days, m.peers = stored.Days, stored.Peers
	for key, day := range m.days {
		if day == nil || day.Devices == nil {
			delete(m.days, key)
		}
	}
}

func (m *metrics) flush(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.dirty {
		return
	}
	stored := struct {
		Days  map[string]*metricsDay  `json:"days"`
		Peers map[string]*metricsPeer `json:"peers"`
	}{m.days, m.peers}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return
	}
	m.dirty = false
	m.lastFlush = time.Now()
}

// record applies one published event. Called with n.mu held by
// publishEventLocked, so it must not take n.mu.
func (n *Node) recordEventMetrics(kind, device string, at time.Time) {
	n.initMetrics()
	m := n.metricsData
	m.mu.Lock()
	defer m.mu.Unlock()
	day := m.dayFor(at)
	switch kind {
	case "attached":
		day.Attach++
		entry := m.deviceEntry(day, device)
		entry.Attach++
		if _, running := m.attached[device]; !running {
			m.attached[device] = at
		}
	case "reattached":
		day.Reattach++
		m.deviceEntry(day, device).Reattach++
		if _, running := m.attached[device]; !running {
			m.attached[device] = at
		}
	case "leased":
		peer := n.leaseOwnerLocked(device)
		if peer == "" {
			return
		}
		peerEntry := m.peerEntry(peer)
		peerEntry.Leases++
		peerEntry.LastLeaseAt = at.UTC().Format(time.RFC3339)
		if _, held := m.leasedAt[device]; !held {
			m.leasedAt[device] = at
		}
	case "disconnected", "lost", "released", "force_released":
		day.Disconnect++
		if started, running := m.attached[device]; running {
			delete(m.attached, device)
			m.deviceEntry(day, device).Seconds += at.Sub(started).Seconds()
		}
		if started, held := m.leasedAt[device]; held {
			delete(m.leasedAt, device)
			// Every ending path (release, TTL expiry, force-release) publishes
			// after the lease is marked Closing, which hides the owner from
			// leaseOwnerLocked; read the owner directly so these seconds are
			// not lost.
			if le := n.leases[device]; le != nil && le.Owner != "" {
				m.peerEntry(le.Owner).LeaseSeconds += at.Sub(started).Seconds()
			}
		}
	}
	m.dirty = true
}

// leaseOwnerLocked reads the current lease holder; caller holds n.mu.
func (n *Node) leaseOwnerLocked(device string) string {
	if le := n.leases[device]; le != nil && !le.Closing {
		return le.Owner
	}
	return ""
}

func (m *metrics) dayFor(at time.Time) *metricsDay {
	key := at.Local().Format("2006-01-02")
	day := m.days[key]
	if day == nil {
		day = &metricsDay{Devices: map[string]*metricsDevice{}}
		m.days[key] = day
	}
	if day.Devices == nil {
		day.Devices = map[string]*metricsDevice{}
	}
	return day
}

func (m *metrics) deviceEntry(day *metricsDay, device string) *metricsDevice {
	entry := day.Devices[device]
	if entry == nil {
		entry = &metricsDevice{}
		day.Devices[device] = entry
	}
	return entry
}

func (m *metrics) peerEntry(peer string) *metricsPeer {
	entry := m.peers[peer]
	if entry == nil {
		entry = &metricsPeer{}
		m.peers[peer] = entry
	}
	return entry
}

// flushMetrics persists the counters when they changed; the reconcile loop
// calls it once a tick so a crash loses at most one minute of counters.
func (n *Node) flushMetrics() {
	n.metricsMu.Lock()
	defer n.metricsMu.Unlock()
	if n.metricsData == nil {
		return
	}
	n.metricsData.flush(filepath.Join(n.dir, "metrics.json"))
}

// MetricsSummary is what the dashboard renders: the last `days` local days
// plus the hot-device and peer-usage leaderboards.
type MetricsSummary struct {
	Days    []metricsDayTotal    `json:"days"`
	Devices []metricsDeviceTotal `json:"hot_devices"`
	Peers   []metricsPeerTotal   `json:"peers"`
}

type metricsDayTotal struct {
	Date       string `json:"date"`
	Attach     int    `json:"attach"`
	Reattach   int    `json:"reattach"`
	Disconnect int    `json:"disconnect"`
}

type metricsDeviceTotal struct {
	Device   string  `json:"device"`
	Attach   int     `json:"attach"`
	Reattach int     `json:"reattach"`
	Seconds  float64 `json:"attached_seconds"`
}

type metricsPeerTotal struct {
	Peer         string  `json:"peer"`
	Leases       int     `json:"leases"`
	LeaseSeconds float64 `json:"lease_seconds"`
	LastLeaseAt  string  `json:"last_lease_at,omitempty"`
}

// metricsSummary folds the stored counters into the dashboard shape.
func (n *Node) metricsSummary(days int) MetricsSummary {
	n.initMetrics()
	m := n.metricsData
	m.mu.Lock()
	defer m.mu.Unlock()
	summary := MetricsSummary{Days: []metricsDayTotal{}, Devices: []metricsDeviceTotal{}, Peers: []metricsPeerTotal{}}
	dateKeys := make([]string, 0, len(m.days))
	for key := range m.days {
		dateKeys = append(dateKeys, key)
	}
	sort.Strings(dateKeys)
	if len(dateKeys) > days {
		dateKeys = dateKeys[len(dateKeys)-days:]
	}
	deviceTotals := map[string]*metricsDeviceTotal{}
	for _, key := range dateKeys {
		day := m.days[key]
		summary.Days = append(summary.Days, metricsDayTotal{Date: key, Attach: day.Attach, Reattach: day.Reattach, Disconnect: day.Disconnect})
		for device, entry := range day.Devices {
			total := deviceTotals[device]
			if total == nil {
				total = &metricsDeviceTotal{Device: device}
				deviceTotals[device] = total
			}
			total.Attach += entry.Attach
			total.Reattach += entry.Reattach
			total.Seconds += entry.Seconds
		}
	}
	for _, total := range deviceTotals {
		summary.Devices = append(summary.Devices, *total)
	}
	sort.Slice(summary.Devices, func(i, j int) bool {
		return summary.Devices[i].Attach+summary.Devices[i].Reattach > summary.Devices[j].Attach+summary.Devices[j].Reattach
	})
	if len(summary.Devices) > 5 {
		summary.Devices = summary.Devices[:5]
	}
	for peer, entry := range m.peers {
		summary.Peers = append(summary.Peers, metricsPeerTotal{Peer: peer, Leases: entry.Leases, LeaseSeconds: entry.LeaseSeconds, LastLeaseAt: entry.LastLeaseAt})
	}
	sort.Slice(summary.Peers, func(i, j int) bool { return summary.Peers[i].LeaseSeconds > summary.Peers[j].LeaseSeconds })
	return summary
}
