package anylab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// ReleaseSchema is the v1 release manifest schema tag.
const ReleaseSchema = "anylab.release/v1"

// ReleaseArtifact is one downloadable, signed artifact of a release.
type ReleaseArtifact struct {
	ID        string       `json:"id"`
	OS        string       `json:"os"`
	Arch      string       `json:"arch"`
	Kind      string       `json:"kind"`
	Target    *string      `json:"target"`
	Size      int64        `json:"size"`
	SHA256    string       `json:"sha256"`
	URL       string       `json:"url"`
	Signature string       `json:"signature"`
	Signing   SigningBlock `json:"signing"`
}

// ReleaseDependency points at another product's acceptable versions.
type ReleaseDependency struct {
	Product string `json:"product"`
	Version string `json:"version"`
}

// ReleasePayload is the typed view of a signed release manifest.
type ReleasePayload struct {
	ID            string              `json:"id"`
	Product       string              `json:"product"`
	Version       string              `json:"version"`
	Channel       string              `json:"channel"`
	CreatedAt     string              `json:"created_at"`
	PublishedAt   string              `json:"published_at"`
	Changelog     string              `json:"changelog"`
	Compatibility map[string]any      `json:"compatibility"`
	Dependencies  []ReleaseDependency `json:"dependencies"`
	Artifacts     []ReleaseArtifact   `json:"artifacts"`
	Status        string              `json:"status"`
	Signing       SigningBlock        `json:"signing"`
}

// ReleaseVerdict reports the outcome of manifest verification.
type ReleaseVerdict struct {
	Status  string
	Release *ReleasePayload
	Reason  string
}

// VerifyReleaseManifest verifies a signed release manifest offline.
func VerifyReleaseManifest(document []byte, keyring *Keyring) ReleaseVerdict {
	payload, _, _, step := openEnvelope(document, ReleaseSchema, "release", keyring)
	switch step {
	case stepMalformed:
		return ReleaseVerdict{Status: StatusMalformed, Reason: "release envelope is malformed"}
	case stepUnknownKey:
		return ReleaseVerdict{Status: StatusUnknownKey}
	case stepBadSignature:
		return ReleaseVerdict{Status: StatusBadSignature}
	}
	var release ReleasePayload
	if err := json.Unmarshal(payloadBytes(payload), &release); err != nil {
		return ReleaseVerdict{Status: StatusMalformed, Reason: "release payload does not decode: " + err.Error()}
	}
	return ReleaseVerdict{Status: StatusValid, Release: &release}
}

// VerifyArtifact checks one artifact's SHA-256 digest and Ed25519 signature
// against the downloaded bytes, in that order.
func VerifyArtifact(artifact ReleaseArtifact, data []byte, keyring *Keyring) (bool, string) {
	digest := sha256.Sum256(data)
	if strings.ToLower(artifact.SHA256) != hex.EncodeToString(digest[:]) {
		return false, "checksum mismatch"
	}
	if !keyring.Has(artifact.Signing.KeyID) {
		return false, "unknown artifact key"
	}
	signed := artifactSignedBytes(data)
	if !keyring.Verify(artifact.Signing.KeyID, signed, mustBase64(artifact.Signature)) {
		return false, "artifact signature mismatch"
	}
	return true, ""
}

// ArtifactSignedBytes exposes the signed byte string for artifact signatures:
// "anylab-artifact-v1:" + SHA-256 digest.
func ArtifactSignedBytes(data []byte) []byte {
	return artifactSignedBytes(data)
}

func mustBase64(value string) []byte {
	decoded, err := b64.DecodeString(value)
	if err != nil {
		return nil
	}
	return decoded
}
