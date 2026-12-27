package mesh

import (
	"encoding/binary"
	"testing"
	"time"
)

// The tap decoder must parse USB/IP URB headers into endpoint payload frames
// and fall back to raw mode for anything else (the mock backends speak raw
// bytes). Layout note: these vectors follow the wire layout in
// drivers/usb/usbip/usbip_common.h — the submit block has
// transfer_buffer_length at 24 and the ret_submit block has actual_length at
// 24; payload bytes follow an OUT submit or an IN return only.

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
	binary.BigEndian.PutUint32(header[24:28], payload)
	return header
}

func TestTapDecoderParsesURBSubmitAndReturn(t *testing.T) {
	decoder := &tapDecoder{}
	at := time.Unix(0, 0)
	// An OUT submit carries its payload on the wire; an IN return carries the
	// device's reply. An IN submit and an OUT return carry no payload bytes —
	// their length fields describe the transfer, not the wire.
	stream := append(submitHeader(1, 2, 0, 5), []byte("hello")...)
	stream = append(stream, submitHeader(2, 2, 1, 64)...)
	stream = append(stream, append(returnHeader(2, 2, 1, 5), []byte("world")...)...)
	stream = append(stream, returnHeader(3, 2, 0, 0)...)
	frames := decoder.feed(tapDirectionOut, stream, at)
	if len(frames) != 4 {
		t.Fatalf("got %d frames, want 4: %+v", len(frames), frames)
	}
	if frames[0].Note != tapNoteURBSubmit || frames[0].Endpoint != 2 || string(frames[0].Bytes) != "hello" {
		t.Fatalf("submit frame wrong: %+v", frames[0])
	}
	if frames[1].Note != tapNoteURBSubmit || len(frames[1].Bytes) != 0 {
		t.Fatalf("IN submit must carry no payload: %+v", frames[1])
	}
	if frames[2].Note != tapNoteURBReturn || frames[2].Endpoint != 2 || string(frames[2].Bytes) != "world" {
		t.Fatalf("return frame wrong: %+v", frames[2])
	}
	if frames[3].Note != tapNoteURBReturn || len(frames[3].Bytes) != 0 {
		t.Fatalf("OUT return must carry no payload: %+v", frames[3])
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
	// An OUT submit is the only header whose wire payload follows directly,
	// so only it can carry an absurd length into the framing check.
	stream := submitHeader(1, 2, 0, 1<<30)
	frames := decoder.feed(tapDirectionOut, stream, time.Unix(0, 0))
	if len(frames) != 1 || frames[0].Note != tapNoteRaw {
		t.Fatalf("absurd payload length must fall back to raw: %+v", frames)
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
