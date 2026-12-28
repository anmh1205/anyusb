// Command anyusb operates the local USB/IP agent.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"unicode"

	"github.com/anmh1205/anyusb/agent/core"
	"github.com/anmh1205/anyusb/agent/platform"
)

const usage = `Usage: anyusb [-socket PATH] [-json] COMMAND

  list [--remote HOST | --imports | --peer PEER | --connections | --shared]
  share [--managed] DEVICE_ID_OR_BUSID
  unshare [--managed] DEVICE_ID_OR_BUSID
  force-release --device DEVICE
  connect HOST BUSID | connect --peer PEER DEVICE [--confirm-risk] [--wait DURATION] [--wait-for ready|attached]
  disconnect VHCI_PORT | disconnect --connection ID
  wait --connection ID [--for ready|attached] [--timeout DURATION]
  watch [--peer PEER]
  discover | peers | pair invite | pair HOST CODE
  revoke PEER | peer-address PEER HOST
  probe --connection ID stlink|jlink|cmsis-dap
  chip-id|reset|erase PEER DEVICE [--port PORT] [--baud BAUD]
  flash|verify PEER DEVICE [--port PORT] [--baud BAUD] (--idf FILE | OFFSET=FILE...)
  monitor PEER DEVICE [--port PORT] [--baud BAUD] [--dtr] [--rts]
  ui
  doctor
  diagnostics
  audit [--since DURATION|RFC3339] [--peer PEER] [--device DEVICE] [--action ACTION] [--limit N]
  peer-policy | peer-policy PEER [--caps view,connect,...] [--devices DEVICE,...] | peer-policy PEER --clear
  service list | service allow NAME [--port N] [--host H] | service remove NAME
  forward --peer PEER --device DEVICE --service NAME [--local-port N]
  version
  update [--check] [--yes]
  remote list PEER | remote health PEER | remote log PEER [--lines N]`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runCLI(ctx, os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, flag.ErrHelp) || ctx.Err() != nil {
			return
		}
		var exit *cliExit
		if errors.As(err, &exit) {
			fmt.Fprintln(os.Stderr, "anyusb:", exit.vi)
			fmt.Fprintln(os.Stderr, "  chi tiết:", exit.err.Error())
			os.Exit(exit.code)
		}
		fmt.Fprintln(os.Stderr, "anyusb:", err)
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, args []string, output io.Writer) error {
	socketDefault := os.Getenv("ANYUSB_SOCKET")
	if socketDefault == "" {
		socketDefault = defaultSocket
	}
	flags := flag.NewFlagSet("anyusb", flag.ContinueOnError)
	flags.SetOutput(output)
	socket := flags.String("socket", socketDefault, "path to the local Unix socket")
	jsonOutput := flags.Bool("json", false, "write JSON output")
	flags.Usage = func() { fmt.Fprintln(output, usage) }
	if err := flags.Parse(args); err != nil {
		return err
	}
	args = flags.Args()
	if len(args) == 0 || args[0] == "help" {
		fmt.Fprintln(output, usage)
		return nil
	}
	command, args := args[0], args[1:]
	c := newClient(*socket)
	if handled, err := managedCLI(ctx, c, command, args, output, *jsonOutput); handled {
		return err
	}
	result := func(data any, message string, err error) error {
		if err != nil {
			return err
		}
		if *jsonOutput {
			return json.NewEncoder(output).Encode(data)
		}
		_, err = fmt.Fprintln(output, message)
		return err
	}
	switch command {
	case "list":
		return list(ctx, c, args, output, *jsonOutput)
	case "share", "unshare":
		if len(args) != 1 {
			return fmt.Errorf("usage: anyusb %s DEVICE_ID_OR_BUSID", command)
		}
		method, verb := http.MethodPut, "Shared"
		if command == "unshare" {
			method, verb = http.MethodDelete, "Unshared"
		}
		dev, err := call[platform.Device](ctx, c, method, "/v1/devices/"+url.PathEscape(args[0])+"/export", nil)
		return result(dev, fmt.Sprintf("%s %s (%s)", verb, dev.BusID, dev.ID), err)
	case "connect":
		if len(args) != 2 {
			return fmt.Errorf("usage: anyusb connect HOST BUSID")
		}
		request := core.ConnectRequest{Host: args[0], BusID: args[1]}
		imported, err := call[platform.Import](ctx, c, http.MethodPost, "/v1/imports", request)
		label := fmt.Sprintf("Connected %s/%s on virtual port %d", imported.RemoteHost, imported.RemoteBusID, imported.Port)
		if len(imported.SerialPorts) > 0 {
			label += " (" + strings.Join(imported.SerialPorts, ", ") + ")"
		}
		return result(imported, label, err)
	case "disconnect":
		if len(args) != 1 {
			return fmt.Errorf("usage: anyusb disconnect VHCI_PORT")
		}
		port, err := strconv.Atoi(args[0])
		if err != nil || port < 0 {
			return fmt.Errorf("VHCI_PORT must be a nonnegative integer")
		}
		removed, err := call[struct{}](ctx, c, http.MethodDelete, "/v1/imports/"+strconv.Itoa(port), nil)
		return result(removed, fmt.Sprintf("Disconnected virtual port %d", port), err)
	case "doctor":
		if len(args) != 0 {
			return fmt.Errorf("usage: anyusb doctor")
		}
		checks, err := call[[]platform.Check](ctx, c, http.MethodGet, "/v1/doctor", nil)
		if err != nil || *jsonOutput {
			return result(checks, "", err)
		}
		return printTable(output, []string{"CHECK", "STATUS", "DETAIL"}, checks, func(check platform.Check) []string {
			return []string{check.Name, doctorStatus(check), check.Detail}
		})
	case "diagnostics":
		if len(args) != 0 {
			return fmt.Errorf("usage: anyusb diagnostics")
		}
		bundle, err := call[core.DiagnosticBundle](ctx, c, http.MethodGet, "/v1/diagnostics", nil)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(output)
		if !*jsonOutput {
			encoder.SetIndent("", "  ")
		}
		return encoder.Encode(bundle)
	case "version":
		if len(args) != 0 {
			return fmt.Errorf("usage: anyusb version")
		}
		return result(map[string]string{"version": version}, "anyusb "+version, nil)
	case "update":
		flags := flag.NewFlagSet("update", flag.ContinueOnError)
		flags.SetOutput(output)
		checkOnly := flags.Bool("check", false, "only compare against the latest GitHub release")
		confirm := flags.Bool("yes", false, "restart the local service to apply the update")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if len(flags.Args()) != 0 {
			return fmt.Errorf("usage: anyusb update [--check] [--yes]")
		}
		report, err := checkUpdate(ctx)
		if err != nil {
			return err
		}
		if *checkOnly || !report.Update {
			if *jsonOutput {
				return json.NewEncoder(output).Encode(report)
			}
			message := "anyusb " + report.Current
			if report.Latest != "" {
				message += " · latest release " + report.Latest
				if report.Update {
					message += " — update available: " + report.HTMLURL
				}
			}
			if report.Note != "" {
				message += " (" + report.Note + ")"
			}
			return result(report, message, nil)
		}
		if !*confirm {
			return fmt.Errorf("update to %s requires a service restart; run anyusb update --yes from an elevated terminal", report.Latest)
		}
		report, err = applyLatestRelease(ctx, report)
		if err != nil {
			return err
		}
		if *jsonOutput {
			return json.NewEncoder(output).Encode(report)
		}
		return result(report, "updated to "+report.Latest+" and the service restarted", nil)
	case "watch":
		if len(args) != 0 {
			return fmt.Errorf("usage: anyusb watch")
		}
		res, err := c.request(ctx, http.MethodGet, "/v1/events", nil)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, err = io.Copy(output, res.Body)
		return err
	default:
		return fmt.Errorf("unknown command %q; run anyusb help", command)
	}
}

func list(ctx context.Context, c client, args []string, output io.Writer, jsonOutput bool) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(output)
	remote := flags.String("remote", "", "list exports at this hostname or IP")
	imports := flags.Bool("imports", false, "list local USB/IP imports")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*remote != "" && *imports) {
		return fmt.Errorf("usage: anyusb list [--remote HOST | --imports]")
	}
	switch {
	case *remote != "":
		return listRows(ctx, c, "/v1/remote-devices?host="+url.QueryEscape(*remote), output, jsonOutput,
			[]string{"BUSID", "VID:PID", "DEVICE"}, func(d platform.RemoteDevice) []string {
				return []string{d.BusID, usbID(d.VendorID, d.ProductID), d.Name}
			})
	case *imports:
		return listRows(ctx, c, "/v1/imports", output, jsonOutput,
			[]string{"PORT", "HOST", "REMOTE BUSID", "READINESS", "LOCAL BINDINGS", "DEVICE"}, func(i platform.Import) []string {
				return []string{strconv.Itoa(i.Port), i.RemoteHost, i.RemoteBusID, i.Readiness, bindingList(i.Bindings), i.Name}
			})
	default:
		return listRows(ctx, c, "/v1/devices", output, jsonOutput,
			[]string{"BUSID", "ID", "VID:PID", "PROFILE", "POLICY", "STATE", "DEVICE"}, func(d platform.Device) []string {
				state := "Local"
				if d.Exported {
					state = "Shared"
				}
				return []string{d.BusID, d.ID, usbID(d.VendorID, d.ProductID), strings.Join(d.Profiles, ","), d.SharePolicy,
					state, strings.TrimSpace(d.Manufacturer + " " + d.Product)}
			})
	}
}

func bindingList(bindings []platform.LocalBinding) string {
	values := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		value := binding.Kind + ":" + binding.ID
		if binding.Status != "" && binding.Status != "ready" {
			value += "[" + binding.Status + "]"
		}
		values = append(values, value)
	}
	return strings.Join(values, ", ")
}

func usbID(vendor, product string) string {
	if vendor == "" || product == "" {
		return ""
	}
	return vendor + ":" + product
}

func listRows[T any](ctx context.Context, c client, path string, output io.Writer, jsonOutput bool, columns []string, fields func(T) []string) error {
	records, err := call[[]T](ctx, c, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if jsonOutput {
		return json.NewEncoder(output).Encode(records)
	}
	return printTable(output, columns, records, fields)
}

func printTable[T any](output io.Writer, columns []string, records []T, fields func(T) []string) error {
	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, strings.Join(columns, "\t"))
	for _, record := range records {
		row := fields(record)
		for i, field := range row {
			row[i] = strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, field)
		}
		fmt.Fprintln(table, strings.Join(row, "\t"))
	}
	return table.Flush()
}
