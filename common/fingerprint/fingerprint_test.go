package fingerprint

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUTLSFallbackKeepsProxy(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Proxy-Authorization"))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer origin.Close()
	var tunnels atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodConnect, r.Method)
		assert.Equal(t, "example.invalid:443", r.Host)
		assert.Equal(t, "Basic dTpw", r.Header.Get("Proxy-Authorization"))
		assert.Empty(t, r.Header.Get("Authorization"))
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
		if tunnels.Add(1) == 1 {
			return
		}
		upstream, err := net.Dial("tcp", origin.Listener.Addr().String())
		if !assert.NoError(t, err) {
			return
		}
		defer upstream.Close()
		go io.Copy(upstream, conn)
		_, _ = io.Copy(conn, upstream)
	}))
	defer proxy.Close()
	u, err := url.Parse(proxy.URL)
	require.NoError(t, err)
	u.User = url.UserPassword("u", "p")
	fp := NewUTLSFingerprinter(WithSkipVerify(true), WithProxy(u))
	client := &http.Client{Transport: fp.Transport()}
	defer client.CloseIdleConnections()
	resp, err := client.Get("https://example.invalid/")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, int32(2), tunnels.Load())
}

func TestUTLSHandshakeFallback(t *testing.T) {
	var handshakes, calls atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.Copy(w, r.Body)
	}))
	server.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		if handshakes.Add(1) == 1 {
			return nil, errors.New("reject first handshake")
		}
		return nil, nil
	}}
	server.StartTLS()
	defer server.Close()

	client := &http.Client{Transport: NewUTLSFingerprinter(WithSkipVerify(true)).Transport()}
	defer client.CloseIdleConnections()
	resp, err := client.Post(server.URL, "text/plain", io.NopCloser(strings.NewReader("payload")))
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "payload", string(body))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Equal(t, int32(2), handshakes.Load())
	assert.Equal(t, int32(1), calls.Load())
}

func TestUTLSRejectsUntrustedCertificate(t *testing.T) {
	var handshakes atomic.Int32
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		handshakes.Add(1)
		return nil, nil
	}}
	server.StartTLS()
	defer server.Close()

	client := &http.Client{Transport: NewUTLSFingerprinter().Transport()}
	defer client.CloseIdleConnections()
	_, err := client.Get(server.URL)
	require.Error(t, err)
	assert.Equal(t, int32(1), handshakes.Load())
}

func TestUTLSPostHTTP2(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, 2, r.ProtoMajor)
		_, _ = io.Copy(w, r.Body)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	client := &http.Client{Transport: NewUTLSFingerprinter(WithSkipVerify(true)).Transport()}
	defer client.CloseIdleConnections()
	resp, err := client.Post(server.URL, "text/plain", io.NopCloser(strings.NewReader("sn=SSIS-033")))
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "sn=SSIS-033", string(body))
	assert.Equal(t, int32(1), calls.Load())
}

func TestHeaderFingerprinter_ApplyRequest(t *testing.T) {
	fp := NewHeaderFingerprinter()
	req, _ := http.NewRequest("GET", "https://example.com/", nil)
	err := fp.ApplyRequest(req)
	require.NoError(t, err)

	assert.NotEmpty(t, req.Header.Get("User-Agent"))
	assert.NotEmpty(t, req.Header.Get("Accept"))
	assert.NotEmpty(t, req.Header.Get("Accept-Language"))
	assert.Empty(t, req.Header.Get("Accept-Encoding"))
	assert.Equal(t, "1", req.Header.Get("DNT"))

	req.Header.Set("Accept", "*/*")
	require.NoError(t, fp.ApplyRequest(req))
	assert.Equal(t, "*/*", req.Header.Get("Accept"))
}

func TestHeaderFingerprinter_Mode(t *testing.T) {
	fp := NewHeaderFingerprinter()
	assert.Equal(t, ModeHeader, fp.Mode())
}

func TestHeaderFingerprinter_Transport_Nil(t *testing.T) {
	fp := NewHeaderFingerprinter()
	assert.Nil(t, fp.Transport())
}

func TestHeaderFingerprinter_Rotate(t *testing.T) {
	fp := NewHeaderFingerprinter(WithProfileRotation(true))
	req, _ := http.NewRequest("GET", "https://example.com/", nil)
	_ = fp.ApplyRequest(req)
	ua1 := req.Header.Get("User-Agent")

	req2, _ := http.NewRequest("GET", "https://example.com/", nil)
	_ = fp.ApplyRequest(req2)
	ua2 := req2.Header.Get("User-Agent")
	t.Logf("UA1=%s UA2=%s", ua1, ua2)
}

func TestUTLSFingerprinter_Transport(t *testing.T) {
	fp := NewUTLSFingerprinter()
	tr := fp.Transport()
	assert.NotNil(t, tr)
}

func TestUTLSFingerprinter_Mode(t *testing.T) {
	fp := NewUTLSFingerprinter()
	assert.Equal(t, ModeUTLS, fp.Mode())
}

func TestUTLSFingerprinter_ApplyRequest(t *testing.T) {
	fp := NewUTLSFingerprinter()
	req, _ := http.NewRequest("GET", "https://example.com/", nil)
	err := fp.ApplyRequest(req)
	require.NoError(t, err)
	assert.NotEmpty(t, req.Header.Get("User-Agent"))
	assert.NotEmpty(t, req.Header.Get("Accept"))
}

func TestUTLSFingerprinter_SkipVerify(t *testing.T) {
	fp := NewUTLSFingerprinter(WithSkipVerify(true))
	assert.True(t, fp.skipVerify)
}

func TestDefaultFingerprinter_NotNil(t *testing.T) {
	require.NotNil(t, DefaultFingerprinter)
	switch ParseMode(os.Getenv("MT_FINGERPRINT_MODE")) {
	case ModeOff, ModeHeader:
		assert.Nil(t, DefaultFingerprinter.Transport())
	default:
		assert.Equal(t, ModeUTLS, DefaultFingerprinter.Mode())
	}
}

func TestParseMode(t *testing.T) {
	tests := []struct {
		input string
		want  Mode
	}{
		{"utls", ModeUTLS},
		{"UTLS", ModeUTLS},
		{"tls", ModeUTLS},
		{"header", ModeHeader},
		{"headers", ModeHeader},
		{"off", ModeOff},
		{"go", ModeOff},
		{"none", ModeOff},
		{"disable", ModeOff},
		{"disabled", ModeOff},
		{"rod", ModeRod},
		{"chrome", ModeRod},
		{"", ModeUTLS},
		{"unknown", ModeUTLS},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.want, ParseMode(tt.input))
		})
	}
}

func TestRandomProfile(t *testing.T) {
	p := RandomProfile()
	assert.NotEmpty(t, p.Accept)
}

func TestProfiles(t *testing.T) {
	ps := Profiles()
	assert.GreaterOrEqual(t, len(ps), 4)
	for i, p := range ps {
		assert.NotEmpty(t, p.Accept, "profile %d accept empty", i)
	}
}
