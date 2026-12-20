package engine_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/metatube-community/metatube-sdk-go/common/fingerprint"
	"github.com/metatube-community/metatube-sdk-go/engine"
)

func TestFingerprintModeIsPerEngine(t *testing.T) {
	off := engine.New(nil, engine.WithFingerprintMode(fingerprint.ModeOff))
	header := engine.New(nil, engine.WithFingerprintMode(fingerprint.ModeHeader))
	for _, tt := range []struct {
		e   *engine.Engine
		dnt string
	}{{off, ""}, {header, "1"}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, tt.dnt, r.Header.Get("DNT"))
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html></html>"))
		}))
		t.Cleanup(server.Close)
		p := tt.e.MustGetMovieProviderByName("JAVFREE")
		_, err := p.GetMovieInfoByURL(server.URL + "/123/fc2-ppv-456")
		require.NoError(t, err)
		resp, err := tt.e.Fetch(server.URL, p)
		require.NoError(t, err)
		resp.Body.Close()
		resp, err = tt.e.Fetch(server.URL, nil)
		require.NoError(t, err)
		resp.Body.Close()
	}
}
