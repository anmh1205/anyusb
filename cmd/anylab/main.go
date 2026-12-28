// The `anylab` companion command for AnyUSB: the opt-in platform adapter.
//
// The adapter is inert by construction — typing nothing means no network
// call, no credential store access and no behavior change in the free USB
// sharing path (contract 08-adapters.md). Everything below happens only when
// the user explicitly runs one of these commands.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anmh1205/anyusb/internal/anylab"
)

// productionKeys carries the AnyLab signing public keys compiled into the
// binary (contract section 03: clients trust their embedded keyring; public
// keys only, private keys live on the server). No production key exists yet —
// the platform has not published one — so the list is empty until rotation
// infrastructure announces one.
var productionKeys = []anylab.PublicKeyEntry{}

const defaultEndpoint = "http://127.0.0.1:8080"

// clientID is the public client registered in the platform's clients table.
// The server's default seed registers anylab-cli (kind cli); a deployment
// that registers a product-specific client can seed it via ANYLAB_CLIENTS
// and change this constant to match.
const clientID = "anylab-cli"

func main() {
	endpoint := flag.String("endpoint", defaultEndpoint, "AnyLab platform API base URL")
	keyringPath := flag.String("dev-keyring", "", "load a public-key file into the keyring (development)")
	allowTestKey := flag.Bool("allow-test-key", false, "allow the reserved anylab-test-1 key; test vectors only")
	channel := flag.String("channel", "nightly", "release channel for update checks")
	usage := func() {
		fmt.Fprintln(os.Stderr, "anylab login | activate --key AL-… | activate --request-file OUT --key AL-… | activate --grant-file PATH | devices --license lic_… | deactivate --activation act_… | heartbeat | license | update --check")
	}
	flag.CommandLine.Usage = usage
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}

	keyring, err := buildKeyring(*keyringPath, *allowTestKey)
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	client := &http.Client{Timeout: 30 * time.Second}

	switch args[0] {
	case "login":
		runLogin(ctx, client, *endpoint)
	case "activate":
		runActivate(ctx, client, *endpoint, keyring, args[1:])
	case "devices":
		runDevices(ctx, client, *endpoint, args[1:])
	case "deactivate":
		runDeactivate(ctx, client, *endpoint, args[1:])
	case "heartbeat":
		runHeartbeat(ctx, client, *endpoint)
	case "license":
		runLicense(keyring, time.Now())
	case "update":
		runUpdate(ctx, client, *endpoint, keyring, *channel)
	default:
		usage()
		os.Exit(2)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "anylab:", err)
	os.Exit(1)
}

// buildKeyring compiles the production keyring and optionally loads one
// development key file. The reserved anylab-test-1 key is refused unless the
// operator asks for it explicitly (contract 07: test keys never enter
// production verification paths).
func buildKeyring(path string, allowTestKey bool) (*anylab.Keyring, error) {
	entries := append([]anylab.PublicKeyEntry{}, productionKeys...)
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		entries, err = appendKeyFile(entries, raw)
		if err != nil {
			return nil, err
		}
	}
	filtered := entries[:0]
	for _, entry := range entries {
		if entry.KeyID == "anylab-test-1" && !allowTestKey {
			return nil, fmt.Errorf("the reserved anylab-test-1 key cannot verify production documents; pass --allow-test-key only for local vector testing")
		}
		filtered = append(filtered, entry)
	}
	return anylab.NewKeyring(filtered)
}

func appendKeyFile(entries []anylab.PublicKeyEntry, raw []byte) ([]anylab.PublicKeyEntry, error) {
	var single anylab.PublicKeyEntry
	if err := json.Unmarshal(raw, &single); err == nil && single.KeyID != "" {
		return append(entries, single), nil
	}
	var list []anylab.PublicKeyEntry
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return append(entries, list...), nil
	}
	return nil, fmt.Errorf("keyring file is neither one public key nor a list of them")
}

func runLogin(ctx context.Context, client *http.Client, endpoint string) {
	adapter := &anylab.DeviceAuthClient{HTTP: client, BaseURL: endpoint, ClientID: clientID}
	start, err := adapter.Start(ctx)
	if err != nil {
		fail(err)
	}
	fmt.Println("Mở địa chỉ này trong trình duyệt rồi nhập mã:")
	fmt.Println("  Địa chỉ:  " + start.VerificationURI)
	fmt.Println("  Mã:       " + formatUserCode(start.UserCode))
	if start.VerificationURIComplete != "" {
		fmt.Println("  Trực tiếp: " + start.VerificationURIComplete)
	}
	tokens, err := adapter.AwaitApproval(ctx, start)
	if err != nil {
		fail(err)
	}
	if err := anylab.SaveLogin(tokens); err != nil {
		fail(err)
	}
	fmt.Println("Đã đăng nhập; token nằm trong Credential Manager của Windows.")
}

func formatUserCode(code string) string {
	if len(code) == 8 && !strings.Contains(code, "-") {
		return code[:4] + "-" + code[4:]
	}
	return code
}

func runActivate(ctx context.Context, client *http.Client, endpoint string, keyring *anylab.Keyring, args []string) {
	identity, err := anylab.Identity()
	if err != nil {
		fail(err)
	}
	if flagSet("--request-file") {
		requestPath := flagValue("--request-file")
		key := flagValue("--key")
		if key == "" {
			fail(errors.New("--key is required for a request file"))
		}
		if err := anylab.RequestOfflineActivation(key, identity, requestPath, time.Now()); err != nil {
			fail(err)
		}
		fmt.Println("Đã ghi yêu cầu kích hoạt:", requestPath, "— gửi file này lên AnyLab để nhận grant, rồi chạy: anylab activate --grant-file <file>")
		return
	}
	if grantPath := flagValue("--grant-file"); grantPath != "" {
		verdict, err := anylab.ImportOfflineGrant(grantPath, keyring, identity, time.Now())
		if err != nil {
			fail(err)
		}
		if verdict.Status != anylab.StatusValid {
			fail(fmt.Errorf("grant did not import (status %s: %s)", verdict.Status, verdict.Reason))
		}
		fmt.Println("Đã kích hoạt offline cho license", verdict.License.ID)
		return
	}
	key := flagValue("--key")
	if key == "" {
		fail(errors.New("--key AL-… is required (or --request-file / --grant-file for the offline path)"))
	}
	verdict, err := anylab.ActivateByKey(ctx, client, endpoint, key, identity, keyring, time.Now())
	if err != nil {
		fail(err)
	}
	license, _ := anylab.LicenseOf(verdict)
	fmt.Println("Kích hoạt thành công:", license.ID, "plan", license.Plan)
}

func runDevices(ctx context.Context, client *http.Client, endpoint string, args []string) {
	licenseID := flagValue("--license")
	if licenseID == "" {
		fail(errors.New("--license lic_… is required"))
	}
	bearer, err := anylab.LoadAccessToken()
	if err != nil {
		fail(err)
	}
	raw, err := anylab.ListDevices(ctx, client, endpoint, licenseID, bearer)
	if err != nil {
		fail(err)
	}
	fmt.Println(string(raw))
}

func runDeactivate(ctx context.Context, client *http.Client, endpoint string, args []string) {
	activationID := flagValue("--activation")
	if activationID == "" {
		fail(errors.New("--activation act_… is required"))
	}
	token := flagValue("--token")
	if token == "" {
		record, err := anylab.LoadStoredActivation()
		if err != nil {
			fail(err)
		}
		token = record.Token
	}
	if token == "" {
		fail(errors.New("no activation token is stored for this activation; pass --token or re-activate"))
	}
	if err := anylab.Deactivate(ctx, client, endpoint, activationID, token); err != nil {
		fail(err)
	}
	fmt.Println("Đã giải phóng chỗ của", activationID)
}

func runHeartbeat(ctx context.Context, client *http.Client, endpoint string) {
	record, err := anylab.LoadStoredActivation()
	if err != nil {
		fail(err)
	}
	if record.Token == "" {
		fail(errors.New("no activation token is stored for this activation; re-activate to obtain one"))
	}
	raw, err := anylab.Heartbeat(ctx, client, endpoint, record.ID, record.Token)
	if err != nil {
		fail(err)
	}
	fmt.Println(string(raw))
}

func runLicense(keyring *anylab.Keyring, now time.Time) {
	document, err := anylab.LoadStoredLicense()
	if err != nil {
		fail(err)
	}
	verdict := anylab.VerifyLicense([]byte(document), keyring, now)
	fmt.Printf("status=%s reason=%s\n", verdict.Status, verdict.Reason)
	if license, ok := anylab.LicenseOf(verdict); ok {
		fmt.Printf("id=%s product=%s plan=%s expires_at=%v grace_days=%d\n",
			license.ID, license.Product, license.Plan, license.ExpiresAt, license.GraceDays)
	}
}

func runUpdate(ctx context.Context, client *http.Client, endpoint string, keyring *anylab.Keyring, channel string) {
	check, err := anylab.CheckUpdate(ctx, client, endpoint, keyring, "anyusb", channel, version)
	if err != nil {
		fail(err)
	}
	if check.Manifest == nil {
		fmt.Println("Không có thay đổi (HTTP 304).")
		return
	}
	artifactNote := "không có artifact cho nền tảng này trong release"
	if check.Artifact != nil {
		artifactNote = "artifact: " + check.Artifact.URL
	}
	fmt.Printf("Kênh %s: hiện tại %s, mới nhất %s, có bản mới=%v (%s)\n",
		channel, check.CurrentVer, check.LatestVer, check.Available, artifactNote)
}

func flagSet(name string) bool {
	for _, arg := range os.Args[1:] {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}

func flagValue(name string) string {
	for index, arg := range os.Args {
		if arg == name && index+1 < len(os.Args) {
			return os.Args[index+1]
		}
		if strings.HasPrefix(arg, name+"=") {
			return strings.TrimPrefix(arg, name+"=")
		}
	}
	return ""
}
