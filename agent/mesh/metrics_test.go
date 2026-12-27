package mesh

import (
	"testing"
	"time"
)

// The dashboard counters must survive a restart: record events through the
// same publish path the node uses, flush, reload from disk, and compare.
func TestMetricsRecordsFlushAndReloads(t *testing.T) {
	dir := t.TempDir()
	node := &Node{dir: dir}
	base := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	node.recordEventMetrics("attached", "dev-a", base)
	node.recordEventMetrics("reattached", "dev-a", base.Add(time.Minute))
	node.recordEventMetrics("disconnected", "dev-a", base.Add(10*time.Minute))
	node.recordEventMetrics("attached", "dev-b", base.Add(11*time.Minute))
	node.metricsData.flush(dir + "/metrics.json")

	reloaded := &Node{dir: dir}
	summary := reloaded.metricsSummary(14)
	if len(summary.Days) != 1 {
		t.Fatalf("days = %d, want 1", len(summary.Days))
	}
	day := summary.Days[0]
	if day.Date != base.Local().Format("2006-01-02") || day.Attach != 2 || day.Reattach != 1 || day.Disconnect != 1 {
		t.Fatalf("day totals wrong: %+v", day)
	}
	if len(summary.Devices) != 2 {
		t.Fatalf("devices = %d, want 2", len(summary.Devices))
	}
	if summary.Devices[0].Device != "dev-a" || summary.Devices[0].Attach != 1 || summary.Devices[0].Reattach != 1 {
		t.Fatalf("hot device wrong: %+v", summary.Devices[0])
	}
	if summary.Devices[0].Seconds < 590 || summary.Devices[0].Seconds > 610 {
		t.Fatalf("attached seconds = %.0f, want ~600", summary.Devices[0].Seconds)
	}

	// Peer lease accounting: a lease holder earns lease seconds.
	node.leases = map[string]*lease{"dev-b": {Lease: Lease{Owner: "peer-x"}}}
	node.recordEventMetrics("leased", "dev-b", base.Add(12*time.Minute))
	node.recordEventMetrics("released", "dev-b", base.Add(22*time.Minute))
	node.metricsData.flush(dir + "/metrics.json")
	// A node that already loaded once does not re-read the file, so verify
	// the second flush through a fresh node.
	afterPeer := (&Node{dir: dir}).metricsSummary(14)
	if len(afterPeer.Peers) != 1 || afterPeer.Peers[0].Peer != "peer-x" || afterPeer.Peers[0].Leases != 1 {
		t.Fatalf("peer metrics wrong: %+v", summary.Peers)
	}
	if afterPeer.Peers[0].LeaseSeconds < 590 {
		t.Fatalf("lease seconds = %.0f, want ~600", afterPeer.Peers[0].LeaseSeconds)
	}
}
