//go:build soak

package mesh

// Long-run tunnel soak (the "cài app là dùng được" discipline: measure the
// layer that does not need hardware). Run with:
//
//	go test -tags soak -run TestSoakTunnel -timeout 3h ./agent/mesh/
//
// Environment: SOAK_DURATION (Go duration, default 2h), SOAK_OUT (report
// path, default soak-report.json), SOAK_BURST (bytes, default 65536).
//
// Scenario: the host runs the echo-storm mock — it echoes every byte back
// and closes the connection every 20–90 s; the client runs the basic mock.
// The nodes pair in-process over the production TLS pair channel. After
// every drop the driver re-issues client.connect (the acquire path
// supersedes the zombie tunnel, as in production reconnects) and resumes
// bursts through the same path a real import uses: client import conn →
// local proxy → websocket tunnel → host relay → echo backend.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"testing"
	"time"

	platformmock "github.com/anmh1205/anyusb/agent/platform/mock"
)

type soakReport struct {
	DurationSeconds   float64            `json:"duration_seconds"`
	BurstBytes        int                `json:"burst_bytes"`
	Bursts            int                `json:"bursts"`
	FailedBursts      int                `json:"failed_bursts"`
	Reconnects        int                `json:"reattach_count"`
	UptimePercent     float64            `json:"uptime_percent"`
	LatencyMS         map[string]float64 `json:"latency_ms_percentiles"`
	MaxLatencyMS      float64            `json:"max_latency_ms"`
	AvgThroughputMBps float64            `json:"avg_throughput_mbps"`
	Note              string             `json:"note"`
}

func TestSoakTunnel(t *testing.T) {
	duration := 2 * time.Hour
	if raw := os.Getenv("SOAK_DURATION"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			t.Fatalf("SOAK_DURATION %q is not a positive duration", raw)
		}
		duration = parsed
	}
	burstSize := 64 << 10
	if raw := os.Getenv("SOAK_BURST"); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &burstSize); err != nil || burstSize <= 0 || burstSize > 8<<20 {
			t.Fatalf("SOAK_BURST %q is not a byte count in range", raw)
		}
	}
	out := os.Getenv("SOAK_OUT")
	if out == "" {
		out = "soak-report.json"
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hostAdapter, err := platformmock.New(ctx, "echo-storm")
	if err != nil {
		t.Fatalf("echo-storm mock: %v", err)
	}
	clientAdapter, err := platformmock.New(ctx, "basic")
	if err != nil {
		t.Fatalf("basic mock: %v", err)
	}
	clientAdapter.EnableSoakDriver()
	host, endpoint := nodeForTest(t, ctx, hostAdapter, hostAdapter.BackendAddress())
	client, _ := nodeForTest(t, ctx, clientAdapter, clientAdapter.BackendAddress())

	const device = "mock-port-1"
	const busID = "1-1"
	if err := host.setShared(ctx, device, true); err != nil {
		t.Fatalf("share mock device: %v", err)
	}
	invite, err := host.newInvite()
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	peer, err := client.pair(ctx, endpoint, invite.Code)
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	if _, err := client.connect(ctx, peer, device); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Logf("soak started: %s, burst %d B, storm drops every 20–90 s", duration, burstSize)

	report := runSoak(ctx, t, client, clientAdapter, peer, device, busID, burstSize, duration)
	report.Note = "two local mock instances paired in-process over the production pair TLS; " +
		"echo-storm backend closes the connection every 20–90 s; the driver re-connects through " +
		"the same acquire path production reconnects use; mock scenarios, not hardware evidence"
	if file, err := os.Create(out); err != nil {
		t.Logf("could not write %s: %v; printing instead", out, err)
		_ = json.NewEncoder(os.Stdout).Encode(report)
	} else {
		_ = json.NewEncoder(file).Encode(report)
		file.Close()
	}
	t.Logf("SOAK RESULT: uptime %.1f%% · bursts %d (failed %d) · reattaches %d · p50 %.2f ms · p95 %.2f ms · p99 %.2f ms · max %.2f ms · avg %.2f MB/s",
		report.UptimePercent, report.Bursts, report.FailedBursts, report.Reconnects,
		report.LatencyMS["p50"], report.LatencyMS["p95"], report.LatencyMS["p99"],
		report.MaxLatencyMS, report.AvgThroughputMBps)
}

func runSoak(ctx context.Context, t *testing.T, client *Node, clientAdapter *platformmock.Adapter, peer Peer, device, busID string, burstSize int, duration time.Duration) soakReport {
	report := soakReport{BurstBytes: burstSize, LatencyMS: map[string]float64{}}
	start := time.Now()
	deadline := start.Add(duration)
	payload := make([]byte, burstSize)
	for index := range payload {
		payload[index] = byte(index)
	}
	echo := make([]byte, burstSize)
	var latencies []float64
	var busyNanos int64
	backoff := time.Second

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return finishReport(report, start, latencies, busyNanos)
		default:
		}
		conn, err := soakImportConn(ctx, t, client, clientAdapter, peer, device, busID, deadline)
		if err != nil {
			return finishReport(report, start, latencies, busyNanos)
		}
		backoff = time.Second
		// Burst until the storm drops the connection.
		for time.Now().Before(deadline) {
			started := time.Now()
			_ = conn.SetDeadline(started.Add(10 * time.Second))
			if _, err := conn.Write(payload); err != nil {
				t.Logf("SOAKDROP write: %v", err)
				break
			}
			if _, err := ioReadFull(conn, echo); err != nil {
				t.Logf("SOAKDROP read: %v", err)
				break
			}
			latency := time.Since(started).Seconds() * 1000
			busyNanos += int64(time.Since(started))
			if echo[0] == payload[0] && echo[len(echo)-1] == payload[len(payload)-1] {
				latencies = append(latencies, latency)
				report.Bursts++
				report.MaxLatencyMS = maxFloat(report.MaxLatencyMS, latency)
			} else {
				report.FailedBursts++
			}
			select {
			case <-ctx.Done():
				return finishReport(report, start, latencies, busyNanos)
			case <-time.After(150 * time.Millisecond):
			}
		}
		report.Reconnects++
		report.FailedBursts++
		for _, view := range client.connectionViews() {
			t.Logf("SOAKVIEW state=%s phase=%s err=%q lastFailure=%+v stats=%+v", view.State, view.Phase, view.Error, view.LastFailure, view.Stats)
		}
		_ = conn.Close()
		if !sleepCtx(ctx, backoff) {
			return finishReport(report, start, latencies, busyNanos)
		}
	}
	return finishReport(report, start, latencies, busyNanos)
}

// soakImportConn waits until the connection view is attached again, then
// returns the client mock's live import connection (the client side of the
// production tunnel path).
func soakImportConn(ctx context.Context, t *testing.T, client *Node, clientAdapter *platformmock.Adapter, peer Peer, device, busID string, deadline time.Time) (net.Conn, error) {
	for {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("soak window closed while waiting for attach")
		}
		for _, view := range client.connectionViews() {
			if view.Device == device && view.State == "attached" && view.Import != nil {
				if conn := clientAdapter.ConnForSoak(busID); conn != nil {
					return conn, nil
				}
			}
		}
		if _, err := client.connect(ctx, peer, device); err != nil && ctx.Err() == nil {
			t.Logf("soak re-connect pending: %v", err)
		}
		if !sleepCtx(ctx, 2*time.Second) {
			return nil, ctx.Err()
		}
	}
}

func finishReport(report soakReport, start time.Time, latencies []float64, busyNanos int64) soakReport {
	report.DurationSeconds = time.Since(start).Seconds()
	if busyNanos > 0 {
		moved := float64(report.Bursts) * float64(report.BurstBytes) * 2
		report.AvgThroughputMBps = moved / (float64(busyNanos) / 1e9) / (1 << 20)
	}
	if total := report.Bursts + report.FailedBursts; total > 0 {
		report.UptimePercent = 100 * float64(report.Bursts) / float64(total)
	}
	report.LatencyMS = percentileMS(latencies)
	return report
}

func percentileMS(latencies []float64) map[string]float64 {
	result := map[string]float64{}
	if len(latencies) == 0 {
		return result
	}
	sorted := append([]float64(nil), latencies...)
	sort.Float64s(sorted)
	pick := func(percentile float64) float64 {
		index := int(percentile * float64(len(sorted)-1))
		return sorted[index]
	}
	result["p50"] = pick(0.50)
	result["p95"] = pick(0.95)
	result["p99"] = pick(0.99)
	result["mean"] = mean(latencies)
	return result
}

func ioReadFull(conn net.Conn, buffer []byte) (int, error) {
	total := 0
	for total < len(buffer) {
		read, err := conn.Read(buffer[total:])
		total += read
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func mean(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func maxFloat(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

func sleepCtx(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
