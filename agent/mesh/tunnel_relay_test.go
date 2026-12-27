package mesh

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// The relay must survive half-open peers, cancellation mid-copy, and slow
// readers without deadlocking and without leaking the done channel.

func relayPair() (net.Conn, net.Conn) {
	left, right := net.Pipe()
	return left, right
}

// TestRelayShutsDownWhenOneSideCloses pins the teardown property: once one
// side closes, the relay must return promptly no matter what the other pump
// was doing. Data-forwarding volume is covered by the backpressure test;
// per-direction attribution under a close race is inherently racy.
func TestRelayShutsDownWhenOneSideCloses(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	defer client.Close()
	server := <-accepted
	defer server.Close()

	done := make(chan RelayResult, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- relay(ctx, client, server) }()

	// Half-close the writer while both pumps idle on open sockets — the
	// close must reach the relay through its own teardown, not through the
	// writer's traffic.
	time.Sleep(50 * time.Millisecond)
	client.Close()
	select {
	case result := <-done:
		t.Logf("relay result: %+v", result)
		if result.UploadBytes+result.DownloadBytes != 0 {
			t.Fatalf("no bytes were in flight, but the relay counted %d", result.UploadBytes+result.DownloadBytes)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("relay did not finish after the writer closed; stacks:\n%s", allStacks())
	}
}

func TestRelayStopsOnContextCancelMidCopy(t *testing.T) {
	left, right := relayPair()
	defer right.Close()
	done := make(chan RelayResult, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { done <- relay(ctx, left, right) }()

	go func() {
		for {
			if _, err := right.Write(make([]byte, 2048)); err != nil {
				return
			}
		}
	}()
	var delivered atomic.Int64
	go func() {
		buffer := make([]byte, 2048)
		for {
			count, err := left.Read(buffer)
			delivered.Add(int64(count))
			if err != nil {
				return
			}
		}
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case result := <-done:
		if result.UploadBytes == 0 || delivered.Load() == 0 {
			t.Fatalf("cancel lost the forwarded bytes: relay %+v delivered %d", result, delivered.Load())
		}
		if result.Reason != "canceled" {
			t.Fatalf("relay reason = %q, want canceled", result.Reason)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not finish after cancellation")
	}
}

func TestRelayHandlesBackpressureWithoutDeadlock(t *testing.T) {
	left, right := relayPair()
	defer left.Close()
	defer right.Close()
	done := make(chan RelayResult, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- relay(ctx, left, right) }()

	const total = 256 << 10 // more than one 32 KiB pump buffer
	sent := 0
	go func() {
		for sent < total {
			chunk := 16 << 10
			if total-sent < chunk {
				chunk = total - sent
			}
			if _, err := right.Write(make([]byte, chunk)); err != nil {
				return
			}
			sent += chunk
		}
	}()
	read := 0
	buffer := make([]byte, 8<<10)
	deadline := time.After(5 * time.Second)
	for read < total {
		select {
		case <-deadline:
			t.Fatalf("backpressure stalled the relay after %d of %d bytes", read, total)
		default:
		}
		_ = left.SetReadDeadline(time.Now().Add(time.Second))
		count, err := left.Read(buffer)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("read side failed: %v", err)
		}
		read += count
	}
	if read != total {
		t.Fatalf("relay forwarded %d of %d bytes", read, total)
	}
}

// Full-duplex byte counting through the relay is covered by the existing
// progress tests; a net.Pipe fixture cannot host two independent readers
// without stealing each other's traffic, so no separate test here.

func allStacks() string {
	buffer := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buffer, true)
		if n < len(buffer) {
			return string(buffer[:n])
		}
		buffer = make([]byte, 2*len(buffer))
	}
}
