package anylab

import (
	"crypto/ed25519"
	"encoding/base64"
	"time"
)

// Where envelope verification stopped. Verifiers map these to their own
// verdict names (license/grant/manifest share the first three).
type envelopeStep int

const (
	stepOK           envelopeStep = iota
	stepMalformed                 // schema wrong, shape wrong, canonicalization failed
	stepUnknownKey                // signing.key_id not in the keyring
	stepBadSignature              // signature does not verify
)

// openEnvelope parses and verifies the shared envelope structure.
// It returns the parsed payload, the payload's key id and the envelope
// signature; step reports the first failed stage.
func openEnvelope(document []byte, schema, payloadKey string, keyring *Keyring) (map[string]any, string, string, envelopeStep) {
	root, err := parseJSONCanonical(document)
	if err != nil {
		return nil, "", "", stepMalformed
	}
	envelope, ok := root.(map[string]any)
	if !ok {
		return nil, "", "", stepMalformed
	}
	if got, _ := envelope["schema"].(string); got != schema {
		return nil, "", "", stepMalformed
	}
	sigStr, _ := envelope["signature"].(string)
	if sigStr == "" {
		return nil, "", "", stepMalformed
	}
	rawPayload, ok := envelope[payloadKey]
	if !ok {
		return nil, "", "", stepMalformed
	}
	payload, ok := rawPayload.(map[string]any)
	if !ok {
		return nil, "", "", stepMalformed
	}
	signing, ok := payload["signing"].(map[string]any)
	if !ok {
		return nil, "", "", stepMalformed
	}
	keyID, _ := signing["key_id"].(string)
	if keyID == "" {
		return nil, "", "", stepMalformed
	}
	if !keyring.Has(keyID) {
		return nil, "", "", stepUnknownKey
	}
	signature, err := base64.StdEncoding.DecodeString(sigStr)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return nil, "", "", stepMalformed
	}
	canonical, err := canonicalize(payload)
	if err != nil {
		return nil, "", "", stepMalformed
	}
	if !keyring.Verify(keyID, canonical, signature) {
		return nil, "", "", stepBadSignature
	}
	return payload, keyID, sigStr, stepOK
}

// parseTime accepts RFC 3339 timestamps with a trailing Z or offset.
func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, value)
}

// malformed builds a malformed verdict with a reason.
func malformed(reason string) Verdict { return Verdict{Status: StatusMalformed, Reason: reason} }
