package lidl

import (
	"context"
	"regexp"
	"sync"
)

var (
	storeVersionPattern = regexp.MustCompile(`storesearch-frontend/(\d+_\d+_\d+)/`)
	storeKeyPattern     = regexp.MustCompile("x-apikey`,`([A-Za-z0-9]{32})")
)

// storeKey is the static x-apikey of the stores API. A configured key is used as is. Otherwise it is
// read once per client from the public JavaScript of the site's own store finder and kept in memory
// only: never written to disk, logged, put in an error or printed.
type storeKey struct {
	http       *exchanger
	supplied   string
	mu         sync.Mutex
	discovered string
}

func newStoreKey(http *exchanger, supplied string) *storeKey {
	return &storeKey{http: http, supplied: supplied}
}

func (k *storeKey) isUserSupplied() bool {
	return k.supplied != ""
}

func (k *storeKey) current(ctx context.Context) (string, error) {
	if k.supplied != "" {
		return k.supplied, nil
	}

	k.mu.Lock()
	defer k.mu.Unlock()

	if k.discovered != "" {
		return k.discovered, nil
	}

	key, err := k.discover(ctx)
	if err != nil {
		return "", err
	}

	k.discovered = key

	return key, nil
}

// forget drops a discovered key so the next current call reads it again.
func (k *storeKey) forget() {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.discovered = ""
}

// String never shows a key.
func (k *storeKey) String() string {
	return "lidl.storeKey{" + redacted + "}"
}

// GoString is the same as String.
func (k *storeKey) GoString() string {
	return k.String()
}

func (k *storeKey) discover(ctx context.Context) (string, error) {
	index, err := k.fetch(ctx, storeIndexPath, storeIndexPattern, pageHTML)
	if err != nil {
		return "", err
	}

	version := storeVersionPattern.FindStringSubmatch(index)
	if version == nil {
		return "", keyUnavailable()
	}

	script, err := k.fetch(ctx, "/s/storesearch-frontend/"+version[1]+"/entry/index.js", storeScriptPattern, pageScript)
	if err != nil {
		return "", err
	}

	key := storeKeyPattern.FindStringSubmatch(script)
	if key == nil {
		return "", keyUnavailable()
	}

	return key[1], nil
}

func (k *storeKey) fetch(ctx context.Context, path string, pattern *regexp.Regexp, kind pageKind) (string, error) {
	body, err := k.http.getPage(ctx, path, pattern, kind)
	if err != nil {
		if reason, _ := ReasonOf(err); reason == ReasonNotFound {
			return "", keyUnavailable()
		}

		return "", err
	}

	return body, nil
}

func keyUnavailable() *Error {
	return &Error{Reason: ReasonKeyUnavailable, Message: "The Lidl store API key could not be found. Supply stores_api_key."}
}
