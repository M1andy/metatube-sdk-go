package scraper

import (
	"net/http"
	"net/url"
	"time"

	"github.com/gocolly/colly/v2"
	"go.uber.org/atomic"
	"golang.org/x/text/language"

	"github.com/metatube-community/metatube-sdk-go/common/fingerprint"
	"github.com/metatube-community/metatube-sdk-go/provider"
)

var (
	_ provider.Provider             = (*Scraper)(nil)
	_ provider.ProxySetter          = (*Scraper)(nil)
	_ provider.RequestTimeoutSetter = (*Scraper)(nil)
)

// Scraper implements the basic Provider interface.
type Scraper struct {
	name            string
	baseURL         *url.URL
	priority        *atomic.Float64
	language        language.Tag
	c               *colly.Collector
	fp              fingerprint.Fingerprinter
	customTransport bool
}

// NewScraper returns a *Scraper that implements provider.Provider.
func NewScraper(name, base string, priority float64, lang language.Tag, opts ...Option) *Scraper {
	baseURL, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	s := &Scraper{
		name:     name,
		baseURL:  baseURL,
		priority: atomic.NewFloat64(priority),
		language: lang,
		c:        colly.NewCollector(),
	}
	for _, opt := range opts {
		// Apply options.
		if err := opt(s); err != nil {
			panic(err)
		}
	}
	return s
}

// NewDefaultScraper returns a *Scraper with default options enabled.
// Includes browser fingerprint simulation (uTLS by default) and random User-Agent.
func NewDefaultScraper(name, baseURL string, priority float64, lang language.Tag, opts ...Option) *Scraper {
	defaultOpts := []Option{
		WithAllowURLRevisit(),
		WithIgnoreRobotsTxt(),
	}
	// Enable fingerprint by default (uTLS + browser headers).
	if fingerprint.DefaultFingerprinter != nil {
		defaultOpts = append(defaultOpts, WithFingerprint(fingerprint.DefaultFingerprinter))
	}
	defaultOpts = append(defaultOpts, WithRandomUserAgent())
	return NewScraper(name, baseURL, priority, lang, append(defaultOpts, opts...)...)
}

func (s *Scraper) Name() string { return s.name }

func (s *Scraper) URL() *url.URL { return s.baseURL }

func (s *Scraper) Priority() float64 { return s.priority.Load() }

func (s *Scraper) SetPriority(v float64) { s.priority.Store(v) }

func (s *Scraper) Language() language.Tag { return s.language }

func (s *Scraper) NormalizeMovieID(id string) string { return id /* AS IS */ }

func (s *Scraper) ParseMovieIDFromURL(string) (string, error) { panic("unimplemented") }

func (s *Scraper) NormalizeActorID(id string) string { return id /* AS IS */ }

func (s *Scraper) ParseActorIDFromURL(string) (string, error) { panic("unimplemented") }

// ClonedCollector returns cloned internal collector.
func (s *Scraper) ClonedCollector() *colly.Collector {
	c := s.c.Clone()
	// Colly clones share the backend but start with no callbacks.
	if fp := s.fp; fp != nil {
		c.OnRequest(func(r *colly.Request) {
			req := &http.Request{Method: r.Method, URL: r.URL, Header: r.Headers.Clone()}
			_ = fp.ApplyRequest(req)
			*r.Headers = req.Header
		})
	}
	return c
}

// SetFingerprinter applies the engine's policy before the first request.
func (s *Scraper) SetFingerprinter(fp fingerprint.Fingerprinter) {
	s.fp = fp
	if s.customTransport {
		return
	}
	if fp != nil && fp.Transport() != nil {
		s.c.WithTransport(fp.Transport())
	} else {
		s.c.WithTransport(http.DefaultTransport.(*http.Transport).Clone())
	}
}

// SetProxy sets http or socks5 proxy for HTTP requests.
func (s *Scraper) SetProxy(proxyURL string) error {
	if f, ok := s.fp.(*fingerprint.UTLSFingerprinter); ok && !s.customTransport {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return err
		}
		s.SetFingerprinter(f.Clone(fingerprint.WithProxy(u)))
		return nil
	}
	return s.c.SetProxy(proxyURL)
}

// SetRequestTimeout sets timeout for HTTP requests.
func (s *Scraper) SetRequestTimeout(timeout time.Duration) { s.c.SetRequestTimeout(timeout) }

// AcceptHTML is a request callback that sets the Accept header browsers send
// for pages, for servers that only serve HTML to such requests.
func AcceptHTML(r *colly.Request) {
	r.Headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
}
