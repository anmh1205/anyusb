package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/anmh1205/anyusb/agent/mesh"
)

const auditUsage = "usage: anyusb audit [--since DURATION|RFC3339] [--peer PEER] [--device DEVICE] [--action ACTION] [--limit N]"

// auditCommand reads the local agent's durable audit log.
func auditCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) error {
	query := url.Values{}
	for index := 0; index < len(args); index++ {
		option := args[index]
		switch option {
		case "--since", "--peer", "--device", "--action", "--limit":
			if index+1 >= len(args) {
				return fmt.Errorf("%s", auditUsage)
			}
			value := args[index+1]
			index++
			if option == "--limit" {
				if limit, err := strconv.Atoi(value); err != nil || limit < 1 {
					return fmt.Errorf("--limit must be a positive integer")
				}
			}
			query.Set(strings.TrimPrefix(option, "--"), value)
		default:
			return fmt.Errorf("%s", auditUsage)
		}
	}
	path := meshPath + "/audit"
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	records, err := call[[]mesh.AuditRecord](ctx, c, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if jsonOutput {
		return json.NewEncoder(out).Encode(records)
	}
	return printTable(out, []string{"TIME", "ACTOR", "ACTION", "DEVICE", "MODE", "RESULT", "DETAIL"}, records, func(record mesh.AuditRecord) []string {
		return []string{record.Time.Local().Format("2006-01-02 15:04:05"), shortActor(record.Actor), record.Action,
			record.Device, record.Mode, record.Result, record.Detail}
	})
}

const peerPolicyUsage = "usage: anyusb peer-policy | peer-policy PEER [--caps view,connect,...] [--devices DEVICE,...] | peer-policy PEER --clear"

// peerPolicyCommand lists or edits per-peer capability and device ACLs.
func peerPolicyCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) error {
	if len(args) == 0 {
		views, err := call[[]mesh.PeerPolicyView](ctx, c, http.MethodGet, meshPath+"/peer-policies", nil)
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(out).Encode(views)
		}
		return printTable(out, []string{"PEER", "NAME", "CAPS", "DEVICES"}, views, func(view mesh.PeerPolicyView) []string {
			return []string{shortActor(view.Peer.ID), view.Peer.Name, policyList(view.Policy.Caps), policyList(view.Policy.Devices)}
		})
	}
	peer := args[0]
	clear := false
	capsSet, devicesSet := false, false
	var caps, devices []string
	for index := 1; index < len(args); index++ {
		switch args[index] {
		case "--clear":
			clear = true
		case "--caps", "--devices":
			if index+1 >= len(args) {
				return fmt.Errorf("%s", peerPolicyUsage)
			}
			value := args[index+1]
			index++
			if args[index-1] == "--caps" {
				caps, capsSet = splitPolicyList(value), true
			} else {
				devices, devicesSet = splitPolicyList(value), true
			}
		default:
			return fmt.Errorf("%s", peerPolicyUsage)
		}
	}
	if clear {
		if capsSet || devicesSet {
			return fmt.Errorf("%s", peerPolicyUsage)
		}
		if _, err := call[struct{}](ctx, c, http.MethodDelete, peerPath(peer)+"/policy", nil); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Peer policy cleared for", peer)
		return err
	}
	if !capsSet && !devicesSet {
		return fmt.Errorf("%s", peerPolicyUsage)
	}
	view, err := call[mesh.PeerPolicyView](ctx, c, http.MethodPut, peerPath(peer)+"/policy", mesh.PeerPolicy{Caps: caps, Devices: devices})
	if err != nil {
		return err
	}
	if jsonOutput {
		return json.NewEncoder(out).Encode(view)
	}
	_, err = fmt.Fprintf(out, "Peer policy for %s (%s): caps=%s devices=%s\n", view.Peer.Name, view.Peer.ID, policyList(view.Policy.Caps), policyList(view.Policy.Devices))
	return err
}

func splitPolicyList(value string) []string {
	var list []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" && item != "all" {
			list = append(list, item)
		}
	}
	return list
}

func policyList(values []string) string {
	if len(values) == 0 {
		return "all"
	}
	return strings.Join(values, ",")
}

func shortActor(actor string) string {
	if actor != "local" && len(actor) > 12 {
		return actor[:12]
	}
	return actor
}
