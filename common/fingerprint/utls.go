package fingerprint

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	utls "github.com/refraction-networking/utls"
)

var _ Fingerprinter = (*UTLSFingerprinter)(nil)

// UTLSFingerprinter combines uTLS ClientHello spoofing with browser
// header injection. This is the default fingerprint mode (ModeUTLS).
type UTLSFingerprinter struct {
	headerFP      *HeaderFingerprinter
	clientHelloID utls.ClientHelloID
	skipVerify    bool
	proxy         *url.URL
	http1Only     bool
	transport     http.RoundTripper
}

// NewUTLSFingerprinter creates a UTLSFingerprinter with Chrome ClientHello.
func NewUTLSFingerprinter(opts ...Option) *UTLSFingerprinter {
	f := &UTLSFingerprinter{
		headerFP:      NewHeaderFingerprinter(),
		clientHelloID: utls.HelloChrome_Auto,
	}
	for _, opt := range opts {
		opt(f)
	}
	f.transport = f.newTransport()
	return f
}

// Clone creates an independent connection pool with the given overrides.
func (f *UTLSFingerprinter) Clone(opts ...Option) *UTLSFingerprinter {
	clone := *f
	header := *f.headerFP
	clone.headerFP = &header
	for _, opt := range opts {
		opt(&clone)
	}
	clone.transport = clone.newTransport()
	return &clone
}

// WithProxy selects a fixed proxy for this client.
func WithProxy(proxy *url.URL) Option {
	return func(v any) {
		if f, ok := v.(*UTLSFingerprinter); ok {
			f.proxy = proxy
		}
	}
}

// WithHTTP1Only restricts ALPN to HTTP/1.1 for incompatible origins.
func WithHTTP1Only() Option {
	return func(v any) {
		if f, ok := v.(*UTLSFingerprinter); ok {
			f.http1Only = true
		}
	}
}

// WithSkipVerify configures TLS skip verification.
func WithSkipVerify(skip bool) Option {
	return func(v any) {
		if f, ok := v.(*UTLSFingerprinter); ok {
			f.skipVerify = skip
		}
	}
}

// WithClientHelloID sets the uTLS ClientHello ID.
func WithClientHelloID(id utls.ClientHelloID) Option {
	return func(v any) {
		if f, ok := v.(*UTLSFingerprinter); ok {
			f.clientHelloID = id
		}
	}
}

func (f *UTLSFingerprinter) ApplyRequest(req *http.Request) error {
	return f.headerFP.ApplyRequest(req)
}

func (f *UTLSFingerprinter) Transport() http.RoundTripper { return f.transport }

func (f *UTLSFingerprinter) Mode() Mode { return ModeUTLS }

// Let net/http handle framing, connection reuse and HTTP/2 after the handshake.
type utlsTransport struct {
	standard, https *http.Transport
}

func (f *UTLSFingerprinter) newTransport() *utlsTransport {
	standard := http.DefaultTransport.(*http.Transport).Clone()
	if f.proxy != nil {
		standard.Proxy = http.ProxyURL(f.proxy)
	}
	if f.http1Only {
		standard.Protocols = new(http.Protocols)
		standard.Protocols.SetHTTP1(true)
	}
	https := standard.Clone()
	https.Proxy = nil
	https.ForceAttemptHTTP2 = !f.http1Only
	https.DialTLSContext = f.dialTLS
	return &utlsTransport{standard: standard, https: https}
}

type proxyKey struct{}

func (t *utlsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return t.standard.RoundTrip(req)
	}
	if t.standard.Proxy == nil {
		return t.https.RoundTrip(req)
	}
	proxy, err := t.standard.Proxy(req)
	if err != nil || (proxy != nil && proxy.Scheme != "http") {
		return t.standard.RoundTrip(req)
	}
	if proxy != nil {
		req = req.WithContext(context.WithValue(req.Context(), proxyKey{}, proxy))
	}
	return t.https.RoundTrip(req)
}

func (t *utlsTransport) CloseIdleConnections() {
	t.https.CloseIdleConnections()
	t.standard.CloseIdleConnections()
}

func (f *UTLSFingerprinter) dialTLS(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := dial(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	u := utls.UClient(conn, &utls.Config{ServerName: host, InsecureSkipVerify: f.skipVerify}, f.clientHelloID)
	protos := []string{"h2", "http/1.1"}
	if f.http1Only {
		protos = []string{"http/1.1"}
		err = u.BuildHandshakeState()
		for _, ext := range u.Extensions {
			if alpn, ok := ext.(*utls.ALPNExtension); ok {
				alpn.AlpnProtocols = protos
			}
		}
	}
	if err == nil {
		err = u.HandshakeContext(ctx)
	}
	if err == nil {
		return &tlsConn{u}, nil
	}
	conn.Close()
	var certErr *utls.CertificateVerificationError
	if ctx.Err() != nil || errors.As(err, &certErr) {
		return nil, err
	}

	// Retry the handshake on the same route before net/http writes any request.
	raw, fallbackErr := dial(ctx, network, addr)
	if fallbackErr == nil {
		c := tls.Client(raw, &tls.Config{
			ServerName: host, InsecureSkipVerify: f.skipVerify,
			NextProtos: protos,
		})
		if fallbackErr = c.HandshakeContext(ctx); fallbackErr == nil {
			return c, nil
		}
		raw.Close()
	}
	return nil, fmt.Errorf("uTLS: %w; Go TLS: %w", err, fallbackErr)
}

// Go's HTTP transport checks this exact method signature to dispatch ALPN.
type tlsConn struct{ *utls.UConn }

func (c *tlsConn) ConnectionState() tls.ConnectionState {
	s := c.UConn.ConnectionState()
	return tls.ConnectionState{
		Version: s.Version, HandshakeComplete: s.HandshakeComplete, DidResume: s.DidResume,
		CipherSuite: s.CipherSuite, NegotiatedProtocol: s.NegotiatedProtocol,
		NegotiatedProtocolIsMutual: s.NegotiatedProtocolIsMutual, ServerName: s.ServerName,
		PeerCertificates: s.PeerCertificates, VerifiedChains: s.VerifiedChains,
		SignedCertificateTimestamps: s.SignedCertificateTimestamps,
		OCSPResponse:                s.OCSPResponse, TLSUnique: s.TLSUnique,
	}
}

func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{}
	proxy, _ := ctx.Value(proxyKey{}).(*url.URL)
	if proxy == nil {
		return d.DialContext(ctx, network, addr)
	}
	port := proxy.Port()
	if port == "" {
		port = "80"
	}
	conn, err := d.DialContext(ctx, network, net.JoinHostPort(proxy.Hostname(), port))
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	req := &http.Request{
		Method: http.MethodConnect, URL: &url.URL{Opaque: addr}, Host: addr,
		Header: make(http.Header),
	}
	if proxy.User != nil {
		password, _ := proxy.User.Password()
		auth := base64.StdEncoding.EncodeToString([]byte(proxy.User.Username() + ":" + password))
		req.Header.Set("Proxy-Authorization", "Basic "+auth)
	}
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("write CONNECT: %w", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("read CONNECT: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		conn.Close()
		return nil, fmt.Errorf("proxy CONNECT: %s", resp.Status)
	}
	return conn, nil
}

// ParseMode converts a string to a fingerprint Mode.
func ParseMode(s string) Mode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off", "none", "false", "disable", "disabled", "go", "http":
		return ModeOff
	case "header", "headers":
		return ModeHeader
	case "utls", "tls", "ja3":
		return ModeUTLS
	case "rod", "browser", "chrome", "chromium":
		return ModeRod
	default:
		return ModeUTLS
	}
}
