package anylab

// Verdict status values shared by license / grant / manifest verification.
const (
	StatusValid         = "valid"
	StatusExpired       = "expired"
	StatusNotYetValid   = "not_yet_valid"
	StatusUnknownKey    = "unknown_key"
	StatusBadSignature  = "bad_signature"
	StatusMalformed     = "malformed"
	StatusNonceMismatch = "nonce_mismatch"
)

// Verdict is the result of verifying a signed document. Status is one of the
// Status* constants; Document holds the typed payload where applicable.
type Verdict struct {
	Status   string
	Document any
	Reason   string
}
