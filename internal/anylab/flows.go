package anylab

// Adapter flows that sit on top of the contract SDK: device login storage,
// key activation, offline grant import, device listing and the platform
// update check. Every flow is inert until the user runs an `anylab` command —
// the adapter makes no network call and touches no credential on its own.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"
)

// Credential names the adapter uses in the operating system store.
const (
	storeAccessToken = "AnyLab anyusb access"
	storeDeviceToken = "AnyLab anyusb device token"
	storeNonce       = "AnyLab anyusb offline nonce"
	storeLicenseDoc  = "AnyLab anyusb license document"
	storeActivation  = "AnyLab anyusb activation"
)

// StoredActivation is the activation record the adapter keeps locally.
type StoredActivation struct {
	ID      string `json:"id"`
	License string `json:"license_id"`
	Token   string `json:"token"`
	Offline bool   `json:"offline,omitempty"`
}

// DeviceToken returns the device's opaque fingerprint (contract section 04,
// recipe 1): a random UUID generated once and stored with the session
// tokens. Nothing machine-derived ever leaves the device.
func DeviceToken() (string, error) {
	if existing, err := LoadToken(storeDeviceToken); err == nil && existing != "" {
		return existing, nil
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	// RFC 4122 v4 layout.
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	hex := fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
	if err := SaveToken(storeDeviceToken, hex); err != nil {
		return "", err
	}
	return hex, nil
}

// SaveLogin keeps the device-flow token pair in the credential store.
func SaveLogin(tokens *TokenResponse) error {
	if err := SaveToken(storeAccessToken, tokens.AccessToken); err != nil {
		return err
	}
	return SaveToken(storeAccessToken+"-refresh", tokens.RefreshToken)
}

// LoadAccessToken reads the access token stored by the device login.
func LoadAccessToken() (string, error) {
	return LoadToken(storeAccessToken)
}

// SaveNonce keeps the offline-activation request nonce so a later grant
// import can bind to it.
func SaveNonce(nonce string) error {
	return SaveToken(storeNonce, nonce)
}

func loadNonce() (string, error) {
	value, err := LoadToken(storeNonce)
	if err != nil {
		return "", err
	}
	if value == "" {
		return "", ErrNotFound
	}
	return value, nil
}

// Identity builds the device identity from the stored token and hostname.
func Identity() (DeviceIdentity, error) {
	fingerprint, err := DeviceToken()
	if err != nil {
		return DeviceIdentity{}, err
	}
	host, _ := os.Hostname()
	return DeviceIdentity{Fingerprint: fingerprint, Name: host, OS: runtime.GOOS}, nil
}

// RequestOfflineActivation writes the request file for an offline activation
// and remembers its nonce.
func RequestOfflineActivation(key string, identity DeviceIdentity, path string, now time.Time) error {
	request, err := NewActivationRequest(key, identity, now)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return SaveNonce(request.Nonce)
}

// ImportOfflineGrant verifies and imports an offline grant file.
func ImportOfflineGrant(path string, keyring *Keyring, identity DeviceIdentity, now time.Time) (GrantVerdict, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return GrantVerdict{}, err
	}
	nonce, err := loadNonce()
	if err != nil {
		return GrantVerdict{}, fmt.Errorf("no pending offline activation request: %w", err)
	}
	verdict := VerifyActivationGrant(data, keyring, GrantOptions{
		Now:                 now,
		ExpectedNonce:       nonce,
		ExpectedFingerprint: identity.Fingerprint,
	})
	if verdict.Status != StatusValid {
		return verdict, nil
	}
	if err := SaveToken(storeLicenseDoc, string(verdict.Grant.License)); err != nil {
		return verdict, err
	}
	record, err := json.Marshal(StoredActivation{ID: verdict.Grant.ActivationID, License: verdict.License.ID, Token: verdict.Grant.ActivationToken, Offline: true})
	if err != nil {
		return verdict, err
	}
	if err := SaveToken(storeActivation, string(record)); err != nil {
		return verdict, err
	}
	if err := DeleteToken(storeNonce); err != nil {
		return verdict, err
	}
	return verdict, nil
}

// ActivateByKey performs an online activation by activation key and verifies
// the license document the server returns before anything is stored.
func ActivateByKey(ctx context.Context, client *http.Client, endpoint, key string, identity DeviceIdentity, keyring *Keyring, now time.Time) (Verdict, error) {
	payload := struct {
		Key    string         `json:"key"`
		Device DeviceIdentity `json:"device"`
	}{Key: key, Device: identity}
	body, err := json.Marshal(payload)
	if err != nil {
		return Verdict{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1/activations", bytes.NewReader(body))
	if err != nil {
		return Verdict{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return Verdict{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return Verdict{}, err
	}
	if response.StatusCode != http.StatusCreated {
		return Verdict{}, fmt.Errorf("activation returned HTTP %d: %s", response.StatusCode, bytes.TrimSpace(raw))
	}
	var envelope struct {
		Activation struct {
			ID              string `json:"id"`
			LicenseID       string `json:"license_id"`
			ActivationToken string `json:"activation_token"`
		} `json:"activation"`
		License json.RawMessage `json:"license"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Verdict{}, err
	}
	verdict := VerifyLicense(envelope.License, keyring, now)
	if verdict.Status != StatusValid {
		return verdict, fmt.Errorf("the server returned a license that did not verify (status %s)", verdict.Status)
	}
	license, ok := LicenseOf(verdict)
	if !ok {
		return verdict, fmt.Errorf("license payload did not decode (status %s)", verdict.Status)
	}
	if err := SaveToken(storeLicenseDoc, string(envelope.License)); err != nil {
		return verdict, err
	}
	record, err := json.Marshal(StoredActivation{ID: envelope.Activation.ID, License: license.ID, Token: envelope.Activation.ActivationToken})
	if err != nil {
		return verdict, err
	}
	if err := SaveToken(storeActivation, string(record)); err != nil {
		return verdict, err
	}
	return verdict, nil
}

// ListDevices lists the activations of one license (My AnyLab → Devices).
func ListDevices(ctx context.Context, client *http.Client, endpoint, licenseID, bearer string) ([]byte, error) {
	return authedGet(ctx, client, endpoint+"/v1/licenses/"+url.PathEscape(licenseID)+"/activations", bearer)
}

// Deactivate frees one seat with the activation token.
func Deactivate(ctx context.Context, client *http.Client, endpoint, activationID, activationToken string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint+"/v1/activations/"+url.PathEscape(activationID), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+activationToken)
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode > 299 {
		raw, _ := io.ReadAll(response.Body)
		return fmt.Errorf("deactivate returned HTTP %d: %s", response.StatusCode, bytes.TrimSpace(raw))
	}
	return nil
}

// Heartbeat refreshes one activation's last-seen stamp (optional by design).
func Heartbeat(ctx context.Context, client *http.Client, endpoint, activationID, activationToken string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1/activations/"+url.PathEscape(activationID)+"/heartbeat", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+activationToken)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode > 299 {
		return raw, fmt.Errorf("heartbeat returned HTTP %d: %s", response.StatusCode, bytes.TrimSpace(raw))
	}
	return raw, nil
}

// UpdateCheck is the client-side verdict of the platform update check.
type UpdateCheck struct {
	Manifest   *ReleasePayload
	Artifact   *ReleaseArtifact
	Available  bool
	CurrentVer string
	LatestVer  string
	Reason     string
}

// CheckUpdate fetches the platform's latest published release for the
// product, verifies the manifest signature, and decides the upgrade by
// comparing versions itself (the server's flag is advisory only).
func CheckUpdate(ctx context.Context, client *http.Client, endpoint string, keyring *Keyring, product, channel, current string) (UpdateCheck, error) {
	query := url.Values{"channel": {channel}, "os": {runtime.GOOS}, "arch": {runtime.GOARCH}, "current": {current}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/v1/products/"+url.PathEscape(product)+"/releases/latest?"+query.Encode(), nil)
	if err != nil {
		return UpdateCheck{}, err
	}
	response, err := client.Do(request)
	if err != nil {
		return UpdateCheck{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return UpdateCheck{}, err
	}
	if response.StatusCode == http.StatusNotModified {
		return UpdateCheck{CurrentVer: current, Reason: "not modified"}, nil
	}
	if response.StatusCode > 299 {
		return UpdateCheck{}, fmt.Errorf("update check returned HTTP %d: %s", response.StatusCode, bytes.TrimSpace(raw))
	}
	verdict := VerifyReleaseManifest(raw, keyring)
	if verdict.Status != StatusValid {
		return UpdateCheck{}, fmt.Errorf("release manifest did not verify (status %s)", verdict.Status)
	}
	check := UpdateCheck{Manifest: verdict.Release, CurrentVer: current, LatestVer: verdict.Release.Version}
	check.Artifact = pickArtifact(verdict.Release, runtime.GOOS, runtime.GOARCH)
	check.Available = check.Artifact != nil && compareVersions(verdict.Release.Version, current) > 0
	return check, nil
}

// pickArtifact finds the artifact matching this platform, if any.
func pickArtifact(release *ReleasePayload, osName, arch string) *ReleaseArtifact {
	for index := range release.Artifacts {
		artifact := &release.Artifacts[index]
		if artifact.OS == osName && artifact.Arch == arch {
			return artifact
		}
	}
	return nil
}

func authedGet(ctx context.Context, client *http.Client, endpoint, bearer string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode > 299 {
		return raw, fmt.Errorf("request returned HTTP %d: %s", response.StatusCode, bytes.TrimSpace(raw))
	}
	return raw, nil
}

// LoadStoredLicense returns the locally stored license document, if any.
func LoadStoredLicense() (string, error) {
	return LoadToken(storeLicenseDoc)
}

// LoadStoredActivation returns the locally stored activation record, if any.
func LoadStoredActivation() (StoredActivation, error) {
	value, err := LoadToken(storeActivation)
	if err != nil {
		return StoredActivation{}, err
	}
	var record StoredActivation
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return StoredActivation{}, err
	}
	return record, nil
}
