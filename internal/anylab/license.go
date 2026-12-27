package anylab

import (
	"encoding/json"
	"time"
)

// LicenseSchema is the v1 license document schema tag.
const LicenseSchema = "anylab.license/v1"

// LicenseSubject names the holder of a license.
type LicenseSubject struct {
	Type string `json:"type"` // "account" | "organization"
	ID   string `json:"id"`
}

// Entitlement is one feature right with an optional limit (null = unlimited).
type Entitlement struct {
	Code  string `json:"code"`
	Limit *int64 `json:"limit"`
}

// LicensePayload is the typed view of the signed license value. Unknown
// fields are preserved by the canonical verification path and must never
// cause a rejection (additive evolution).
type LicensePayload struct {
	ID           string         `json:"id"`
	Product      string         `json:"product"`
	Plan         string         `json:"plan"`
	Subject      LicenseSubject `json:"subject"`
	IssuedAt     string         `json:"issued_at"`
	NotBefore    *string        `json:"not_before"`
	ExpiresAt    *string        `json:"expires_at"`
	GraceDays    int64          `json:"grace_days"`
	SeatLimit    *int64         `json:"seat_limit"`
	Entitlements []Entitlement  `json:"entitlements"`
	Options      LicenseOptions `json:"options"`
	Signing      SigningBlock   `json:"signing"`
	Extra        map[string]any `json:"-"`
}

// LicenseOptions carries the offline-activation permission.
type LicenseOptions struct {
	OfflineActivation bool `json:"offline_activation"`
}

// SigningBlock names the algorithm and the verifying key.
type SigningBlock struct {
	Alg   string `json:"alg"`
	KeyID string `json:"key_id"`
}

// VerifyLicense verifies a signed license document offline. It never touches
// the network. now is the evaluation time (callers pass time.Now()).
func VerifyLicense(document []byte, keyring *Keyring, now time.Time) Verdict {
	payload, _, _, step := openEnvelope(document, LicenseSchema, "license", keyring)
	switch step {
	case stepMalformed:
		return malformed("license envelope is malformed")
	case stepUnknownKey:
		return Verdict{Status: StatusUnknownKey}
	case stepBadSignature:
		return Verdict{Status: StatusBadSignature}
	}

	var typed LicensePayload
	if err := json.Unmarshal(payloadBytes(payload), &typed); err != nil {
		return malformed("license payload does not decode: " + err.Error())
	}

	if typed.NotBefore != nil {
		start, err := parseTime(*typed.NotBefore)
		if err != nil {
			return malformed("not_before is not RFC 3339")
		}
		// 60-second clock skew allowance, matching the TS SDK.
		if now.Add(60 * time.Second).Before(start) {
			return Verdict{Status: StatusNotYetValid, Document: &typed}
		}
	}

	if typed.ExpiresAt != nil {
		end, err := parseTime(*typed.ExpiresAt)
		if err != nil {
			return malformed("expires_at is not RFC 3339")
		}
		grace := time.Duration(max64(typed.GraceDays, 0)) * 24 * time.Hour
		if now.After(end.Add(grace)) {
			return Verdict{Status: StatusExpired, Document: &typed}
		}
	}
	return Verdict{Status: StatusValid, Document: &typed}
}

// LicenseOf casts a Verdict's document to a license payload.
func LicenseOf(v Verdict) (*LicensePayload, bool) {
	license, ok := v.Document.(*LicensePayload)
	return license, ok
}

func payloadBytes(payload map[string]any) []byte {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	return encoded
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
