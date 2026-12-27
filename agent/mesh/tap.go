package mesh

// The remote serial tap: the device-owning machine can opt in to letting a
// paired machine watch the byte stream flowing through a managed USB/IP
// tunnel — the traffic the attached client's serial port carries. Opt-in is
// per device, off by default, persisted in the node config, and the stream
// only exists while someone watches; nothing is captured when nobody
// watches and no frames are kept after the watcher goes away.
//
// The decoder recognizes the USB/IP URB submit/return headers on the tunnel
// (production vhci traffic) and extracts the endpoint payloads; anything
// that does not parse as USB/IP (the mock backends speak raw bytes) streams
// as raw direction-tagged chunks. The URB layout follows the usbip protocol
// headers; it is verified against the mock plumbing here and stays pending
// hardware verification until M2 — mock evidence, not hardware evidence.

import (
	"context"
	"encoding/binary"
	"fmt"
	"sync"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
)

// TapFrame is one observed chunk of the tunnel stream. Direction "out" is
// bytes written toward the device (what the attached machine sends), "in"
// is bytes coming from the device. Note says how the chunk was decoded:
// "urb-submit"/"urb-return" for parsed USB/IP traffic, "raw" otherwise.
type TapFrame struct {
	At        time.Time `json:"at"`
	Direction string    `json:"direction"`
	Endpoint  int       `json:"endpoint,omitempty"`
	Note      string    `json:"note,omitempty"`
	Bytes     []byte    `json:"bytes"`
}

const (
	tapNoteURBSubmit = "urb-submit"
	tapNoteURBReturn = "urb-return"
	tapNoteRaw       = "raw"

	tapDirectionOut = "out"
	tapDirectionIn  = "in"

	// usbip header commands (BigEndian u32 at offset 0).
	usbipCmdSubmit = 0x00000001
	usbipCmdReturn = 0x00000003

	// usbip wire layout (drivers/usb/usbip/usbip_common.h): the basic block
	// is 5 u32 (command@0, seqnum@4, devid@8, direction@12, ep@16); the
	// submit block is 5 u32 + setup (48 bytes total) and the ret_submit
	// block is status@20, actual_length@24, start_frame@28,
	// number_of_packets@32, error_count@36 (40 bytes total). Payload bytes
	// follow a submit header only for OUT transfers and a return header
	// only for IN transfers.
	usbipSubmitHeader = 48
	usbipReturnHeader = 40

	usbipDirOut = 0
	usbipDirIn  = 1

	usbipMaxPayload = 16 << 20

	tapWatcherBuffer = 128
	tapCarryLimit    = 1 << 20
)

// tapDecoder reassembles one direction of the tunnel stream into frames. It
// stays in raw mode until it sees a plausible USB/IP header, then tracks
// header/payload boundaries; any inconsistency falls back to raw mode for
// that direction permanently.
type tapDecoder struct {
	raw   bool
	carry []byte
}

func (d *tapDecoder) feed(direction string, chunk []byte, at time.Time) []TapFrame {
	if len(chunk) == 0 {
		return nil
	}
	if d.raw {
		return []TapFrame{{At: at, Direction: direction, Note: tapNoteRaw, Bytes: append([]byte(nil), chunk...)}}
	}
	d.carry = append(d.carry, chunk...)
	fallback := func() []TapFrame {
		d.raw = true
		bytes := d.carry
		d.carry = nil
		// The carry already includes this chunk; emit everything seen so far
		// in this direction as one raw frame so no byte is lost.
		return []TapFrame{{At: at, Direction: direction, Note: tapNoteRaw, Bytes: bytes}}
	}
	var frames []TapFrame
	for {
		if len(d.carry) < 4 {
			break
		}
		// `break` inside a switch arm would only leave the switch and keep
		// this loop spinning with a zero-length header, so the short-carry
		// waits use explicit loop breaks below.
		command := binary.BigEndian.Uint32(d.carry)
		if command != usbipCmdSubmit && command != usbipCmdReturn {
			return fallback()
		}
		// The wire carries no payload for an IN submit or an OUT return;
		// reading the length field blindly would misframe the stream.
		wireDirection := binary.BigEndian.Uint32(d.carry[12:16])
		var header, payload int
		var note string
		if command == usbipCmdSubmit {
			if len(d.carry) < usbipSubmitHeader {
				break
			}
			header, note = usbipSubmitHeader, tapNoteURBSubmit
			payload = 0
			if wireDirection == usbipDirOut {
				payload = int(binary.BigEndian.Uint32(d.carry[24:28]))
			}
		} else {
			if len(d.carry) < usbipReturnHeader {
				break
			}
			header, note = usbipReturnHeader, tapNoteURBReturn
			payload = 0
			if wireDirection == usbipDirIn {
				payload = int(binary.BigEndian.Uint32(d.carry[24:28]))
			}
		}
		endpoint := int(binary.BigEndian.Uint32(d.carry[16:20]))
		if payload < 0 || payload > usbipMaxPayload {
			return fallback()
		}
		if len(d.carry) < header+payload {
			break
		}
		frames = append(frames, TapFrame{At: at, Direction: direction, Endpoint: endpoint, Note: note,
			Bytes: append([]byte(nil), d.carry[header:header+payload]...)})
		d.carry = append(d.carry[:0], d.carry[header+payload:]...)
	}
	if len(d.carry) > tapCarryLimit {
		// A stream that never forms a header is not USB/IP; stop buffering.
		return fallback()
	}
	return frames
}

// tapHub fans decoded frames out to every watcher of one device. A watcher
// that cannot keep up (buffer full) is dropped, never blocking the relay.
type tapHub struct {
	mu       sync.Mutex
	watchers map[chan TapFrame]struct{}
}

func (h *tapHub) add() chan TapFrame {
	ch := make(chan TapFrame, tapWatcherBuffer)
	h.mu.Lock()
	h.watchers[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *tapHub) remove(ch chan TapFrame) {
	h.mu.Lock()
	if _, ok := h.watchers[ch]; ok {
		delete(h.watchers, ch)
		close(ch)
	}
	h.mu.Unlock()
}

// removeAll detaches every watcher; used when the opt-in is turned off.
func (h *tapHub) removeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.watchers {
		delete(h.watchers, ch)
		close(ch)
	}
}

func (h *tapHub) send(frame TapFrame) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.watchers {
		select {
		case ch <- frame:
		default:
			// The watcher fell behind; detach it without blocking the relay.
			delete(h.watchers, ch)
			close(ch)
		}
	}
}

// setTapEnabled flips the opt-in for one shared device and persists it;
// both transitions publish an event so the UI can label monitored devices.
func (n *Node) setTapEnabled(_ context.Context, device string, enabled bool) error {
	n.hostMu.Lock()
	defer n.hostMu.Unlock()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.config.Shares[device] == nil {
		return fmt.Errorf("%w: device is not shared on this machine", platform.ErrNotFound)
	}
	if n.config.Taps == nil {
		n.config.Taps = make(map[string]bool)
	}
	if enabled {
		n.config.Taps[device] = true
	} else {
		delete(n.config.Taps, device)
		if hub := n.tapHubs[device]; hub != nil {
			hub.removeAll()
		}
	}
	if err := n.saveLocked(); err != nil {
		return err
	}
	state := "tap_disabled"
	if enabled {
		state = "tap_enabled"
	}
	n.publishLocked(state, device)
	return nil
}

func (n *Node) tapEnabled(device string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.config.Taps[device]
}

// tapHubFor returns the live hub for a device, creating it on demand.
func (n *Node) tapHubFor(device string) *tapHub {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.tapHubs == nil {
		n.tapHubs = make(map[string]*tapHub)
	}
	hub := n.tapHubs[device]
	if hub == nil {
		hub = &tapHub{watchers: make(map[chan TapFrame]struct{})}
		n.tapHubs[device] = hub
	}
	return hub
}

// tapSubscribe attaches a watcher; the returned cancel removes it.
func (n *Node) tapSubscribe(device string) (chan TapFrame, func()) {
	hub := n.tapHubFor(device)
	ch := hub.add()
	return ch, func() { hub.remove(ch) }
}

// tapEmit publishes decoded frames of one tunnel to the device's hub.
// Called from the relay on the host side; a no-op unless someone watches.
func (n *Node) tapEmit(device string, frames []TapFrame) {
	if len(frames) == 0 {
		return
	}
	n.mu.Lock()
	hub := n.tapHubs[device]
	n.mu.Unlock()
	if hub == nil {
		return
	}
	for _, frame := range frames {
		hub.send(frame)
	}
}
