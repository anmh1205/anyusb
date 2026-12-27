package mesh

import (
	"encoding/binary"
	"testing"
	"time"
)

// The tap decoder must parse USB/IP URB headers into endpoint payload frames
// and fall back to raw mode for anything else (the mock backends speak raw
// bytes). Layout note: these test vectors follow the usbip header layout the
// decoder implements; silicon verification is M2 work.

func submitHeader(seqnum, endpoint uint32, direction int, payload uint32) []byte {
	header := make([]byte, usbipSubmitHeader)
	binary.BigEndian.PutUint32(header[0:4], usbipCmdSubmit)
	binary.BigEndian.PutUint32(header[4:8], seqnum)
	binary.BigEndian.PutUint32(header[8:12], 0) // devid
	binary.BigEndian.PutUint32(header[12:16], uint32(direction))
	binary.BigEndian.PutUint32(header[16:20], endpoint)
	binary.BigEndian.PutUint32(header[24:28], payload)
	return header
}

func returnHeader(seqnum, endpoint uint32, direction int, payload uint32) []byte {
	header := make([]byte, usbipReturnHeader)
	binary.BigEndian.PutUint32(header[0:4], usbipCmdReturn)
	binary.BigEndian.PutUint32(header[4:8], seqnum)
	binary.BigEndian.PutUint32(header[8:12], 0)
	binary.BigEndian.PutUint32(header[12:16], uint32(direction))
	binary.BigEndian.PutUint32(header[16:20], endpoint)
	binary.BigEndian.PutUint32(header[36:40], payload)
	return header
}

func TestTapDecoderParsesURBSubmitAndReturn(t *testing.T) {
	decoder := &tapDecoder{}
	at := time.Unix(0, 0)
	stream := append(submitHeader(1, 2, 1, 5), []byte("hello")...)
	stream = append(stream, append(returnHeader(1, 2, 0, 5), []byte("world")...)...)
	frames := decoder.feed(tapDirectionOut, stream[:30], at)
	frames = append(frames, decoder.feed(tapDirectionOut, stream[30:], at)...)
	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2: %+v", len(frames), frames)
	}
	if frames[0].Note != tapNoteURBSubmit || frames[0].Endpoint != 2 || string(frames[0].Bytes) != "hello" {
		t.Fatalf("submit frame wrong: %+v", frames[0])
	}
	if frames[1].Note != tapNoteURBReturn || string(frames[1].Bytes) != "world" {
		t.Fatalf("return frame wrong: %+v", frames[1])
	}
}

func TestTapDecoderFallsBackToRaw(t *testing.T) {
	decoder := &tapDecoder{}
	at := time.Unix(0, 0)
	frames := decoder.feed(tapDirectionOut, []byte("plain serial bytes"), at)
	if len(frames) != 1 || frames[0].Note != tapNoteRaw || string(frames[0].Bytes) != "plain serial bytes" {
		t.Fatalf("raw fallback wrong: %+v", frames)
	}
	// Raw mode is sticky: later chunks stay raw even if they look like headers.
	more := decoder.feed(tapDirectionOut, submitHeader(2, 2, 1, 4), at)
	if len(more) != 1 || more[0].Note != tapNoteRaw {
		t.Fatalf("raw mode did not stick: %+v", more)
	}
}

func TestTapDecoderRejectsAbsurdPayloadLength(t *testing.T) {
	decoder := &tapDecoder{}
	stream := submitHeader(1, 2, 1, 1<<30)
	frames := decoder.feed(tapDirectionOut, stream, time.Unix(0, 0))
	if len(frames) != 1 || frames[0].Note != tapNoteRaw {
		t.Fatalf("absurd payload length must fall back to raw: %+v", frames)
	}
}

func TestTapWatchedGatesDecoding(t *testing.T) {
	node := &Node{}
	if node.tapWatched("device") {
		t.Fatal("no hub must report unwatched")
	}
	hub := node.tapHubFor("device")
	if node.tapWatched("device") {
		t.Fatal("a hub with no watcher must report unwatched")
	}
	watcher := hub.add()
	if !node.tapWatched("device") {
		t.Fatal("an attached watcher must report watched")
	}
	hub.remove(watcher)
	if node.tapWatched("device") {
		t.Fatal("a removed watcher must report unwatched")
	}
}

func TestTapHubDropsSlowWatcher(t *testing.T) {
	hub := &tapHub{watchers: make(map[chan TapFrame]struct{})}
	slow := hub.add()
	// Fill the buffer; the next send must detach the slow watcher instead of
	// blocking the relay.
	for i := 0; i < tapWatcherBuffer; i++ {
		hub.send(TapFrame{At: time.Unix(0, 0), Direction: tapDirectionOut, Bytes: []byte{byte(i)}})
	}
	hub.send(TapFrame{At: time.Unix(0, 0), Direction: tapDirectionOut, Bytes: []byte{0}})
	select {
	case <-slow:
	default:
		t.Fatal("slow watcher was not detached")
	}
}

func TestTapHubRemoveAll(t *testing.T) {
	hub := &tapHub{watchers: make(map[chan TapFrame]struct{})}
	first := hub.add()
	second := hub.add()
	hub.removeAll()
	_, firstOpen := <-first
	_, secondOpen := <-second
	if firstOpen || secondOpen {
		t.Fatal("removeAll left watchers open")
	}
}
