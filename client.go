package lidl

// Client is the entry point to the Lidl data. It is anonymous, read-only and safe for concurrent use.
// Requests of one client are serialised and spaced by Config.RequestInterval.
type Client struct {
	cfg      *Config
	clock    Clock
	http     *exchanger
	key      *storeKey
	geocoder Geocoder
}

// New validates the options and creates a Client.
func New(opts ...Option) (*Client, error) {
	chosen := settings{config: DefaultConfig()}

	for _, opt := range opts {
		opt(&chosen)
	}

	if err := chosen.config.Validate(); err != nil {
		return nil, err
	}

	cfg := chosen.config.normalized()

	if chosen.transport == nil {
		chosen.transport = NewHTTPTransport(cfg.Timeout, cfg.ConnectTimeout)
	}

	if chosen.clock == nil {
		chosen.clock = SystemClock{}
	}

	exchange := newExchanger(chosen.transport, chosen.clock, cfg)

	if chosen.geocoder == nil {
		chosen.geocoder = pdokGeocoder{http: exchange, base: cfg.GeocoderBaseURL}
	}

	return &Client{
		cfg:      &cfg,
		clock:    chosen.clock,
		http:     exchange,
		key:      newStoreKey(exchange, cfg.StoresAPIKey),
		geocoder: chosen.geocoder,
	}, nil
}

// Config returns the configuration of the client with trailing slashes removed from the base URLs.
func (c *Client) Config() Config {
	return *c.cfg
}

// Geocoder returns the geocoder Stores.ByPostalCode uses: PDOK Locatieserver unless WithGeocoder
// replaced it.
func (c *Client) Geocoder() Geocoder {
	return c.geocoder
}

// Leaflets returns the weekly folder.
func (c *Client) Leaflets() Leaflets {
	return Leaflets{client: c}
}

// Stores returns the store finder.
func (c *Client) Stores() Stores {
	return Stores{client: c}
}

// Catalogue returns the in-store catalogue pages.
func (c *Client) Catalogue() Catalogue {
	return Catalogue{client: c}
}

// Offers returns the derived current offers.
func (c *Client) Offers() Offers {
	return Offers{client: c}
}

// String describes the client without the store API key.
func (c *Client) String() string {
	return "lidl.Client{" + c.cfg.String() + "}"
}

// GoString is the same as String.
func (c *Client) GoString() string {
	return c.String()
}
