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
	"time"

	"github.com/anmh1205/anyusb/agent/mesh"
)

const serviceUsage = "usage: anyusb service list | service allow NAME [--port N] [--host H] | service remove NAME"

const forwardUsage = "usage: anyusb forward --peer PEER --device DEVICE --service NAME [--local-port N]"

// serviceCommand manages the host-side allowlist of loopback services the
// debug relay may front (pyOCD remote probe, OpenOCD/GDB RSP, J-Link Remote
// Server, RFC 2217).
func serviceCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", serviceUsage)
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("%s", serviceUsage)
		}
		view, err := call[mesh.ServiceCatalogView](ctx, c, http.MethodGet, meshPath+"/services", nil)
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(out).Encode(view)
		}
		if len(view.Services) == 0 {
			names := make([]string, 0, len(view.Catalog))
			for _, preset := range view.Catalog {
				names = append(names, fmt.Sprintf("%s (%d)", preset.Name, preset.DefaultPort))
			}
			_, err := fmt.Fprintf(out, "No service is allowlisted on this host. Built-in presets: %s\nAllow one with: anyusb service allow <name>\n", strings.Join(names, ", "))
			return err
		}
		return printTable(out, []string{"SERVICE", "TARGET", "LEASE", "OWNER", "DESCRIPTION"}, view.Services, func(status mesh.ServiceStatus) []string {
			return []string{status.Name, fmt.Sprintf("%s:%d", status.Host, status.Port), status.LeaseID, shortActor(status.Owner), status.Description}
		})
	case "allow":
		if len(args) < 2 {
			return fmt.Errorf("%s", serviceUsage)
		}
		name := args[1]
		host := ""
		port := 0
		for index := 2; index < len(args); index++ {
			switch args[index] {
			case "--port":
				if index+1 >= len(args) {
					return fmt.Errorf("%s", serviceUsage)
				}
				value, err := strconv.Atoi(args[index+1])
				if err != nil || value < 1 || value > 65535 {
					return fmt.Errorf("--port must be between 1 and 65535")
				}
				port = value
				index++
			case "--host":
				if index+1 >= len(args) {
					return fmt.Errorf("%s", serviceUsage)
				}
				host = args[index+1]
				index++
			default:
				return fmt.Errorf("%s", serviceUsage)
			}
		}
		status, err := call[mesh.ServiceStatus](ctx, c, http.MethodPut, meshPath+"/services/"+url.PathEscape(name), map[string]any{"host": host, "port": port})
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(out).Encode(status)
		}
		_, err = fmt.Fprintf(out, "Allowed service %s -> %s:%d\n", status.Name, status.Host, status.Port)
		return err
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("%s", serviceUsage)
		}
		if _, err := call[struct{}](ctx, c, http.MethodDelete, meshPath+"/services/"+url.PathEscape(args[1]), nil); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Removed service", args[1])
		return err
	default:
		return fmt.Errorf("%s", serviceUsage)
	}
}

// forwardCommand opens a loopback listener on this machine that relays one
// allowlisted service of a paired peer through the paired TLS channel, and
// keeps it running until interrupted or until the lease ends.
func forwardCommand(ctx context.Context, c client, args []string, out io.Writer, jsonOutput bool) error {
	var peer, device, service string
	localPort := 0
	for index := 0; index < len(args); index++ {
		option := args[index]
		switch option {
		case "--peer", "--device", "--service", "--local-port":
			if index+1 >= len(args) {
				return fmt.Errorf("%s", forwardUsage)
			}
			value := args[index+1]
			index++
			switch option {
			case "--peer":
				if peer != "" {
					return fmt.Errorf("%s", forwardUsage)
				}
				peer = value
			case "--device":
				if device != "" {
					return fmt.Errorf("%s", forwardUsage)
				}
				device = value
			case "--service":
				if service != "" {
					return fmt.Errorf("%s", forwardUsage)
				}
				service = value
			case "--local-port":
				port, err := strconv.Atoi(value)
				if err != nil || port < 0 || port > 65535 {
					return fmt.Errorf("--local-port must be between 0 and 65535")
				}
				localPort = port
			}
		default:
			return fmt.Errorf("%s", forwardUsage)
		}
	}
	if peer == "" || device == "" || service == "" {
		return fmt.Errorf("%s", forwardUsage)
	}
	forward, err := call[mesh.Forward](ctx, c, http.MethodPost, meshPath+"/forwards", map[string]any{
		"peer": peer, "device": device, "service": service, "local_port": localPort,
	})
	if err != nil {
		return err
	}
	if jsonOutput {
		if err := json.NewEncoder(out).Encode(forward); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "Forwarding %s on %s (%s) at %s\n", forward.Service, shortActor(forward.Peer), forward.Device, forward.Local)
		if forward.Hint != "" {
			fmt.Fprintln(out, "Hint:", forward.Hint)
		}
		fmt.Fprintln(out, "Press Ctrl+C to stop the forward.")
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = call[struct{}](stopCtx, c, http.MethodDelete, meshPath+"/forwards/"+url.PathEscape(forward.ID), nil)
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		forwards, err := call[[]mesh.Forward](ctx, c, http.MethodGet, meshPath+"/forwards", nil)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		found := false
		for _, current := range forwards {
			if current.ID != forward.ID {
				continue
			}
			found = true
			if current.State != "active" {
				return fmt.Errorf("forward %s %s: %s", forward.ID, current.State, current.Error)
			}
		}
		if !found {
			return fmt.Errorf("forward %s is no longer active", forward.ID)
		}
	}
}
