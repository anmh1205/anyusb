package anylab

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"time"
)

const (
	// GrantSchema is the v1 activation grant schema tag.
	GrantSchema = "anylab.activation-grant/v1"
	// RequestSchema is the v1 activation request schema tag.
	RequestSchema = "anylab.activation-request/v1"
	// DeactivationRequestSchema is the v1 offline deactivation request tag.
	DeactivationRequestSchema = "anylab.deactivation-request/v1"
)

// DeviceIdentity describes one device for activation records.
type DeviceIdentity struct {
	Fingerprint string `json:"fingerprint"`
	Name        string `json:"name"`
	OS          string `json:"os"`
	OSVersion   string `json:"os_version"`
}

// ActivationRequestFile is the file a client generates for offline activation.
type ActivationRequestFile struct {
	Schema    string         `json:"schema"`
	Key       string         `json:"key"`
	Device    DeviceIdentity `json:"device"`
	Nonce     string         `json:"nonce"`
	CreatedAt string         `json:"created_at"`
}

// ActivationGrantPayload is the signed grant value a server returns for an
// offline activation request (contract 04).
type ActivationGrantPayload struct {
	ActivationID string          `json:"activation_id"`
	Nonce        string          `json:"nonce"`
	ExpiresAt    string          `json:"expires_at"`
	Device       DeviceIdentity  `json:"device"`
	License      json.RawMessage `json:"license"` // complete signed license envelope
	Signing      SigningBlock    `json:"signing"`
	// ActivationToken is the scoped act_… token for this activation so the
	// device can heartbeat (and deactivate) once it comes online (contract
	// 04, v1.0.4). Older grants may not carry it.
	ActivationToken string `json:"activation_token,omitempty"`
}

// GrantVerdict reports the outcome of importing an offline grant.
type GrantVerdict struct {
	Status  string
	Grant   *ActivationGrantPayload
	License *LicensePayload
	Reason  string
}

// GrantOptions carries the caller's expectations.
type GrantOptions struct {
	Now                 time.Time
	ExpectedNonce       string
	ExpectedFingerprint string
}

// VerifyActivationGrant imports an offline activation grant fully offline:
// envelope signature, embedded license signature, nonce and fingerprint
// binding, import window and the license's offline_activation option.
func VerifyActivationGrant(document []byte, keyring *Keyring, options GrantOptions) GrantVerdict {
	now := options.Now
	if now.IsZero() {
		now = time.Now()
	}
	payload, _, _, step := openEnvelope(document, GrantSchema, "grant", keyring)
	switch step {
	case stepMalformed:
		return GrantVerdict{Status: StatusMalformed, Reason: "grant envelope is malformed"}
	case stepUnknownKey:
		return GrantVerdict{Status: StatusUnknownKey}
	case stepBadSignature:
		return GrantVerdict{Status: StatusBadSignature}
	}

	var grant ActivationGrantPayload
	if err := json.Unmarshal(payloadBytes(payload), &grant); err != nil {
		return GrantVerdict{Status: StatusMalformed, Reason: "grant payload does not decode: " + err.Error()}
	}

	if options.ExpectedNonce != "" && grant.Nonce != options.ExpectedNonce {
		return GrantVerdict{Status: StatusNonceMismatch}
	}
	if options.ExpectedFingerprint != "" && grant.Device.Fingerprint != options.ExpectedFingerprint {
		return GrantVerdict{Status: "fingerprint_mismatch"}
	}
	expires, err := parseTime(grant.ExpiresAt)
	if err != nil {
		return GrantVerdict{Status: StatusMalformed, Reason: "grant expires_at is not RFC 3339"}
	}
	if now.After(expires) {
		return GrantVerdict{Status: "grant_expired"}
	}

	licenseVerdict := VerifyLicense(grant.License, keyring, now)
	if licenseVerdict.Status != StatusValid {
		return GrantVerdict{Status: StatusMalformed, Reason: "embedded license is " + licenseVerdict.Status}
	}
	license, _ := LicenseOf(licenseVerdict)
	if license == nil || !license.Options.OfflineActivation {
		return GrantVerdict{Status: "offline_activation_not_allowed"}
	}
	return GrantVerdict{Status: StatusValid, Grant: &grant, License: license}
}

// NewActivationRequest builds a request file with a fresh 16-byte nonce.
func NewActivationRequest(key string, device DeviceIdentity, now time.Time) (*ActivationRequestFile, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return &ActivationRequestFile{
		Schema:    RequestSchema,
		Key:       key,
		Device:    device,
		Nonce:     base64.RawURLEncoding.EncodeToString(nonce),
		CreatedAt: now.UTC().Format(time.RFC3339),
	}, nil
}
