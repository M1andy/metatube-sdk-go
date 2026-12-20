package fingerprint

import (
	"net/http"
	"os"
)

// Mode represents the fingerprint simulation mode.
type Mode string

const (
	// ModeOff disables fingerprint simulation.
	ModeOff Mode = "off"

	// ModeHeader enables header-level browser fingerprint only.
	ModeHeader Mode = "header"

	// ModeUTLS enables uTLS (TLS ClientHello spoofing) + header fingerprint.
	// This is the default mode.
	ModeUTLS Mode = "utls"

	// ModeRod enables headless Chromium browser (requires experimental build tag).
	ModeRod Mode = "rod"
)

// Fingerprinter applies browser fingerprint simulation to HTTP requests.
type Fingerprinter interface {
	// ApplyRequest modifies an http.Request to include browser fingerprint headers.
	ApplyRequest(req *http.Request) error

	// Transport returns a wrapped http.RoundTripper that applies
	// TLS-level fingerprint spoofing. Returns nil if no wrapping is needed.
	Transport() http.RoundTripper

	// Mode returns the fingerprint mode.
	Mode() Mode
}

// DefaultFingerprinter applies to providers constructed outside an engine.
var DefaultFingerprinter = New(ParseMode(os.Getenv("MT_FINGERPRINT_MODE")))

// New selects the fingerprint policy for one client or engine.
func New(mode Mode) Fingerprinter {
	switch mode {
	case ModeOff:
		return disabled{}
	case ModeHeader:
		return NewHeaderFingerprinter()
	default:
		return NewUTLSFingerprinter()
	}
}

type disabled struct{}

func (disabled) ApplyRequest(*http.Request) error { return nil }
func (disabled) Transport() http.RoundTripper     { return nil }
func (disabled) Mode() Mode                       { return ModeOff }
