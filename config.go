package lidl

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is the version of this package.
const Version = "0.1.0"

// Defaults of the configuration.
const (
	DefaultUserAgent       = "lidl-go/" + Version + " (+https://github.com/NiekNijland/lidl-go)"
	DefaultLeafletsBaseURL = "https://endpoints.leaflets.schwarz"
	DefaultStoresBaseURL   = "https://live.api.schwarz"
	DefaultWebsiteBaseURL  = "https://www.lidl.nl"
	DefaultGeocoderBaseURL = "https://api.pdok.nl"
	DefaultTimeout         = 20 * time.Second
	DefaultConnectTimeout  = 5 * time.Second
	DefaultReadAttempts    = 2
	DefaultRequestInterval = 500 * time.Millisecond

	minReadAttempts    = 1
	maxReadAttempts    = 3
	maxRequestInterval = 60 * time.Second
	redacted           = "[redacted]"
)

var storesAPIKeyPattern = regexp.MustCompile(`^[\x21-\x7e]{8,200}$`)

// Config holds the options of a Client. Override the defaults with the With options of New.
type Config struct {
	// UserAgent is the User-Agent of every request. Keep it honest and add a way to contact you.
	UserAgent string
	// Timeout is the total timeout of one request.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of one request.
	ConnectTimeout time.Duration
	// ReadAttempts is the number of attempts of a read, clamped to 1 to 3.
	ReadAttempts int
	// RequestInterval is the minimum spacing between two requests of one client across all hosts,
	// 0 disables it, at most one minute.
	RequestInterval time.Duration
	// StoresAPIKey is the store API key. Empty means it is discovered from the public site once per
	// client. It is 8 to 200 printable characters without spaces.
	StoresAPIKey string
	// LeafletsBaseURL is the folder service, overridable for tests.
	LeafletsBaseURL string
	// StoresBaseURL is the stores gateway, overridable for tests.
	StoresBaseURL string
	// WebsiteBaseURL is the website, overridable for tests. Pages and key discovery use it.
	WebsiteBaseURL string
	// GeocoderBaseURL is the PDOK Locatieserver, overridable for tests.
	GeocoderBaseURL string
}

// DefaultConfig returns the default options.
func DefaultConfig() Config {
	return Config{
		UserAgent:       DefaultUserAgent,
		Timeout:         DefaultTimeout,
		ConnectTimeout:  DefaultConnectTimeout,
		ReadAttempts:    DefaultReadAttempts,
		RequestInterval: DefaultRequestInterval,
		LeafletsBaseURL: DefaultLeafletsBaseURL,
		StoresBaseURL:   DefaultStoresBaseURL,
		WebsiteBaseURL:  DefaultWebsiteBaseURL,
		GeocoderBaseURL: DefaultGeocoderBaseURL,
	}
}

// String hides the store API key.
func (c Config) String() string {
	key := "none"
	if c.StoresAPIKey != "" {
		key = redacted
	}

	return "lidl.Config{UserAgent: " + c.UserAgent +
		", Timeout: " + c.Timeout.String() +
		", ConnectTimeout: " + c.ConnectTimeout.String() +
		", ReadAttempts: " + strconv.Itoa(c.ReadAttempts) +
		", RequestInterval: " + c.RequestInterval.String() +
		", StoresAPIKey: " + key +
		", LeafletsBaseURL: " + c.LeafletsBaseURL +
		", StoresBaseURL: " + c.StoresBaseURL +
		", WebsiteBaseURL: " + c.WebsiteBaseURL +
		", GeocoderBaseURL: " + c.GeocoderBaseURL + "}"
}

// GoString is the same as String.
func (c Config) GoString() string {
	return c.String()
}

// attempts returns the clamped number of read attempts.
func (c Config) attempts() int {
	return max(minReadAttempts, min(maxReadAttempts, c.ReadAttempts))
}

// Validate checks the options and returns an Error with ReasonConfiguration when one is invalid.
func (c Config) Validate() error {
	checks := []struct {
		invalid bool
		message string
	}{
		{c.UserAgent == "" || controlCharacters(c.UserAgent), "The user agent must be a non-empty single line."},
		{c.Timeout < time.Second || c.ConnectTimeout < time.Second, "Timeouts must be at least one second."},
		{c.RequestInterval < 0 || c.RequestInterval > maxRequestInterval, "The request interval must be between 0 and 60000 milliseconds."},
		{c.StoresAPIKey != "" && !storesAPIKeyPattern.MatchString(c.StoresAPIKey), "The stores API key must be 8 to 200 printable characters without spaces."},
		{!validBaseURL(c.LeafletsBaseURL), baseURLMessage("leaflets")},
		{!validBaseURL(c.StoresBaseURL), baseURLMessage("stores")},
		{!validBaseURL(c.WebsiteBaseURL), baseURLMessage("website")},
		{!validBaseURL(c.GeocoderBaseURL), baseURLMessage("geocoder")},
	}

	for _, check := range checks {
		if check.invalid {
			return configurationError(check.message)
		}
	}

	return nil
}

func baseURLMessage(name string) string {
	return "The " + name + " base URL must be an http(s) URL without credentials, query or fragment."
}

func controlCharacters(value string) bool {
	for _, char := range value {
		if char < ' ' || char == 0x7f {
			return true
		}
	}

	return false
}

func validBaseURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || controlCharacters(raw) || strings.Contains(raw, " ") {
		return false
	}

	return (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" &&
		parsed.User == nil && parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == "" && !strings.Contains(raw, "#")
}

// normalized returns the config with trailing slashes removed from the base URLs.
func (c Config) normalized() Config {
	c.LeafletsBaseURL = strings.TrimRight(c.LeafletsBaseURL, "/")
	c.StoresBaseURL = strings.TrimRight(c.StoresBaseURL, "/")
	c.WebsiteBaseURL = strings.TrimRight(c.WebsiteBaseURL, "/")
	c.GeocoderBaseURL = strings.TrimRight(c.GeocoderBaseURL, "/")

	return c
}
