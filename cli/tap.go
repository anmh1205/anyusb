package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/anmh1205/anyusb/agent/mesh"
)

// tapCommand streams the serial tap of one managed device:
//
//	anyusb tap <PEER> <DEVICE>      # a device attached from that peer
//	anyusb tap --device <DEVICE>    # a device attached on this machine
//
// The device owner must have enabled the tap ("Cho phép giám sát COM"),
// which is off by default; the stream lives only while the tunnel does.
func tapCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) (bool, error) {
	var path string
	switch {
	case len(args) == 2 && args[0] == "--device":
		path = meshPath + "/tap/" + url.PathEscape(args[1]) + "/stream"
	case len(args) == 2:
		path = peerPath(args[0]) + "/tap/" + url.PathEscape(args[1])
	default:
		return true, fmt.Errorf("usage: anyusb tap PEER DEVICE | anyusb tap --device DEVICE")
	}
	_, err := fmt.Fprintln(out, "# giám sát COM: mỗi dòng là một khung dữ liệu qua tunnel (Ctrl+C để dừng)")
	if err != nil {
		return true, err
	}
	return true, readStream(ctx, c, path, func(bytes []byte) (bool, error) {
		var frame mesh.TapFrame
		if json.Unmarshal(bytes, &frame) != nil {
			return false, nil
		}
		if jsonOutput {
			return false, json.NewEncoder(out).Encode(frame)
		}
		direction := strings.ToUpper(frame.Direction)
		label := frame.Note
		if label == "" {
			label = "tap"
		}
		if len(frame.Bytes) == 0 {
			_, err := fmt.Fprintf(out, "%s %s %s 0 B\n", frame.At.Format("15:04:05"), direction, label)
			return false, err
		}
		_, err := fmt.Fprintf(out, "%s %s %s %d B %s\n",
			frame.At.Format("15:04:05"), direction, label, len(frame.Bytes), printablePreview(frame.Bytes, 64))
		return false, err
	})
}

// printablePreview renders bytes for the tap console: visible ASCII stays
// as-is, everything else becomes \xNN so binary URB payloads stay legible.
func printablePreview(bytes []byte, limit int) string {
	if len(bytes) > limit {
		bytes = bytes[:limit]
	}
	var builder strings.Builder
	for _, b := range bytes {
		if b >= 0x20 && b < 0x7f {
			builder.WriteByte(b)
			continue
		}
		fmt.Fprintf(&builder, "\\x%02x", b)
	}
	return builder.String()
}
