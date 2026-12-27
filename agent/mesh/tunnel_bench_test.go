package mesh

// Throughput benches for the layer that does not need hardware. The KPI this
// answers: the USB-serial bridge tops out near 400 KB/s on real silicon, so
// the tunnel must be comfortably wider than that. Both benches move bytes
// through an echo round trip and count both directions (write + echo), the
// same accounting the soak report uses.
//
//	go test -bench Benchmark -benchtime 2s ./agent/mesh/
//
// Mock adapters only: this is machinery evidence, not hardware evidence.

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	platformmock "github.com/anmh1205/anyusb/agent/platform/mock"
)

const benchRoundTripBytes = 16 << 20 // bytes per iteration, both directions counted

// BenchmarkTunnelThroughput drives the production path end to end: client
// import conn → local proxy → websocket tunnel (TLS) → host relay → echo
// backend and back. Chunk size is the caller's write granularity.
func BenchmarkTunnelThroughput(b *testing.B) {
	for _, chunk := range []int{4 << 10, 16 << 10, 64 << 10} {
		b.Run(fmt.Sprintf("chunk-%d", chunk), func(b *testing.B) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			clientConn, cleanup := benchTunnelConn(b, ctx)
			defer cleanup()
			runEchoBench(b, clientConn, chunk)
		})
	}
}

// BenchmarkRelayThroughput isolates the relay pump machinery (TCP loopback,
// no TLS, no websocket) to attribute tunnel overhead.
func BenchmarkRelayThroughput(b *testing.B) {
	for _, chunk := range []int{4 << 10, 16 << 10, 64 << 10} {
		b.Run(fmt.Sprintf("chunk-%d", chunk), func(b *testing.B) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				b.Fatal(err)
			}
			defer listener.Close()
			accepted := make(chan net.Conn, 1)
			go func() {
				server, err := listener.Accept()
				if err != nil {
					return
				}
				accepted <- server
			}()
			client, err := net.Dial("tcp4", listener.Addr().String())
			if err != nil {
				b.Fatal(err)
			}
			defer client.Close()
			server := <-accepted
			defer server.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan RelayResult, 1)
			go func() { done <- relay(ctx, client, server) }()
			runBenchOneWay(b, client, server, chunk)
			cancel()
			<-done
		})
	}
}

// runBenchOneWay moves bytes through one relay direction: writes chunk-sized
// payloads to writer and reads them from reader until the iteration budget is
// spent. One direction only — a bare relay has no echo peer.
func runBenchOneWay(b *testing.B, writer, reader net.Conn, chunk int) {
	payload := make([]byte, chunk)
	for index := range payload {
		payload[index] = byte(index)
	}
	b.SetBytes(benchRoundTripBytes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		moved := 0
		for moved < benchRoundTripBytes {
			write := len(payload)
			if benchRoundTripBytes-moved < write {
				write = benchRoundTripBytes - moved
			}
			_ = writer.SetDeadline(time.Now().Add(30 * time.Second))
			if _, err := writer.Write(payload[:write]); err != nil {
				b.Fatalf("write at %d: %v", moved, err)
			}
			read := 0
			buffer := make([]byte, 32<<10)
			for read < write {
				_ = reader.SetDeadline(time.Now().Add(30 * time.Second))
				count, err := reader.Read(buffer)
				if err != nil {
					b.Fatalf("read at %d/%d: %v", moved, benchRoundTripBytes, err)
				}
				read += count
			}
			moved += write
		}
	}
	b.StopTimer()
}

// benchTunnelConn pairs two mock nodes over the production TLS pair, shares
// the echo device, connects, and returns the client-side import connection
// once the connection view is attached.
// benchClientNode is set by benchTunnelConn so runEchoBench can dump
// diagnostics on failure; benchmarks run sequentially so a package-level
// handle is safe here.
var benchClientNode *Node

func benchTunnelConn(b testing.TB, ctx context.Context) (net.Conn, func()) {
	hostAdapter, err := platformmock.New(ctx, "echo")
	if err != nil {
		b.Fatal(err)
	}
	clientAdapter, err := platformmock.New(ctx, "basic")
	if err != nil {
		b.Fatal(err)
	}
	clientAdapter.EnableSoakDriver()
	host, endpoint := nodeForTest(b, ctx, hostAdapter, hostAdapter.BackendAddress())
	client, _ := nodeForTest(b, ctx, clientAdapter, clientAdapter.BackendAddress())
	const device = "mock-port-1"
	const busID = "1-1"
	if err := host.setShared(ctx, device, true); err != nil {
		b.Fatal(err)
	}
	invite, err := host.newInvite()
	if err != nil {
		b.Fatal(err)
	}
	peer, err := client.pair(ctx, endpoint, invite.Code)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := client.connect(ctx, peer, device); err != nil {
		b.Fatal(err)
	}
	benchClientNode = client
	deadline := time.Now().Add(30 * time.Second)
	for {
		for _, view := range client.connectionViews() {
			if view.Device == device && view.State == "attached" && view.Import != nil {
				if conn := clientAdapter.ConnForSoak(busID); conn != nil {
					return conn, func() {
						_ = conn.Close()
					}
				}
			}
		}
		if time.Now().After(deadline) {
			b.Fatal("tunnel never reached attached state for the bench")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// dumpViews renders the client node's connection views for bench diagnostics.
func dumpViews() string {
	views := benchClientNode.connectionViews()
	return fmt.Sprintf("%+v", views)
}

// runEchoBench writes chunk-sized payloads and reads the echo until the
// iteration's byte budget is spent, for b.N iterations.
func runEchoBench(b *testing.B, conn net.Conn, chunk int) {
	payload := make([]byte, chunk)
	for index := range payload {
		payload[index] = byte(index)
	}
	echo := make([]byte, chunk)
	b.SetBytes(2 * benchRoundTripBytes)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		moved := 0
		for moved < benchRoundTripBytes {
			write := len(payload)
			if benchRoundTripBytes-moved < write {
				write = benchRoundTripBytes - moved
			}
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			if _, err := conn.Write(payload[:write]); err != nil {
				b.Fatalf("write at %d: %v (views %s)", moved, err, dumpViews())
			}
			if _, err := io.ReadFull(conn, echo[:write]); err != nil {
				b.Fatalf("read at %d: %v (views %s)", moved, err, dumpViews())
			}
			moved += write
		}
	}
	b.StopTimer()
}
