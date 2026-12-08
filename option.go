package lidl

import "time"

type settings struct {
	config    Config
	transport Transport
	clock     Clock
	geocoder  Geocoder
}

// Option configures New.
type Option func(*settings)

// WithConfig replaces the whole Config. Start from DefaultConfig.
func WithConfig(config Config) Option {
	return func(s *settings) { s.config = config }
}

// WithUserAgent sets the User-Agent of every request.
func WithUserAgent(userAgent string) Option {
	return func(s *settings) { s.config.UserAgent = userAgent }
}

// WithTimeout sets the total request timeout. It applies to the default transport.
func WithTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.config.Timeout = timeout }
}

// WithConnectTimeout sets the connect timeout. It applies to the default transport.
func WithConnectTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.config.ConnectTimeout = timeout }
}

// WithReadAttempts sets the number of attempts of reads, clamped to 1 to 3.
func WithReadAttempts(attempts int) Option {
	return func(s *settings) { s.config.ReadAttempts = attempts }
}

// WithRequestInterval sets the minimum spacing between two requests of the client. Zero disables it.
func WithRequestInterval(interval time.Duration) Option {
	return func(s *settings) { s.config.RequestInterval = interval }
}

// WithStoresAPIKey sets the store API key. An empty key means it is discovered from the public site.
func WithStoresAPIKey(key string) Option {
	return func(s *settings) { s.config.StoresAPIKey = key }
}

// WithLeafletsBaseURL sets the base URL of the folder service.
func WithLeafletsBaseURL(baseURL string) Option {
	return func(s *settings) { s.config.LeafletsBaseURL = baseURL }
}

// WithStoresBaseURL sets the base URL of the stores gateway.
func WithStoresBaseURL(baseURL string) Option {
	return func(s *settings) { s.config.StoresBaseURL = baseURL }
}

// WithWebsiteBaseURL sets the base URL of the website.
func WithWebsiteBaseURL(baseURL string) Option {
	return func(s *settings) { s.config.WebsiteBaseURL = baseURL }
}

// WithGeocoderBaseURL sets the base URL of the PDOK Locatieserver.
func WithGeocoderBaseURL(baseURL string) Option {
	return func(s *settings) { s.config.GeocoderBaseURL = baseURL }
}

// WithTransport replaces the HTTP transport.
func WithTransport(transport Transport) Option {
	return func(s *settings) { s.transport = transport }
}

// WithClock replaces the clock.
func WithClock(clock Clock) Option {
	return func(s *settings) { s.clock = clock }
}

// WithGeocoder replaces the geocoder used by Stores.ByPostalCode.
func WithGeocoder(geocoder Geocoder) Option {
	return func(s *settings) { s.geocoder = geocoder }
}
