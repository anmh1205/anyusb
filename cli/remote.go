package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/anmh1205/anyusb/agent/mesh"
	"github.com/anmh1205/anyusb/agent/platform"
)

// remoteCommand implements the `remote` group: look through a paired peer's
// agent from this machine — its shared devices, its doctor verdict, and its
// service log tail. The local agent forwards each call over the paired TLS
// channel; the peer answers only for machines it has paired with.
func remoteCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) (bool, error) {
	if len(args) == 0 {
		return true, fmt.Errorf("usage: anyusb remote list PEER | remote health PEER | remote log PEER [--lines N]")
	}
	subcommand, args := args[0], args[1:]
	if subcommand != "log" && len(args) != 1 {
		return true, fmt.Errorf("usage: anyusb remote %s PEER", subcommand)
	}
	peer := args[0]
	path := peerPath(peer)
	switch subcommand {
	case "list":
		devices, err := call[[]mesh.SharedDevice](ctx, c, http.MethodGet, path+"/devices", nil)
		return true, showShared(out, devices, jsonOutput, err)
	case "health":
		checks, err := call[[]platform.Check](ctx, c, http.MethodGet, path+"/doctor", nil)
		if err != nil {
			return true, err
		}
		if jsonOutput {
			return true, json.NewEncoder(out).Encode(checks)
		}
		return true, printTable(out, []string{"CHECK", "STATUS", "DETAIL"}, checks, func(check platform.Check) []string {
			status := "CHECK"
			switch {
			case check.OK:
				status = "OK"
			case check.Optional:
				status = "OPTIONAL"
			}
			return []string{check.Name, status, check.Detail}
		})
	case "log":
		lines := 0
		var positional []string
		for index := 0; index < len(args); index++ {
			switch {
			case args[index] == "--lines" && index+1 < len(args):
				value, err := strconv.Atoi(args[index+1])
				if err != nil || value < 0 {
					return true, fmt.Errorf("--lines must be a nonnegative integer")
				}
				lines = value
				index++
			case strings.HasPrefix(args[index], "-"):
				return true, fmt.Errorf("usage: anyusb remote log PEER [--lines N]")
			default:
				positional = append(positional, args[index])
			}
		}
		if len(positional) != 1 {
			return true, fmt.Errorf("usage: anyusb remote log PEER [--lines N]")
		}
		tail, err := call[mesh.LogTail](ctx, c, http.MethodGet, peerPath(positional[0])+"/log-tail", nil)
		if err != nil {
			return true, err
		}
		text := tail.Text
		if lines > 0 {
			text = lastLines(text, lines)
		}
		if jsonOutput {
			return true, json.NewEncoder(out).Encode(tail)
		}
		if tail.Source != "" {
			fmt.Fprintln(out, "# source: "+tail.Source)
		}
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		_, werr := io.WriteString(out, text)
		return true, werr
	}
	return true, fmt.Errorf("usage: anyusb remote list PEER | remote health PEER | remote log PEER [--lines N]")
}

func lastLines(text string, count int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}
