package lidltest

import (
	"context"
	"errors"
	"sync"

	lidl "github.com/NiekNijland/lidl-go"
)

// ErrNoReply is returned by a FakeTransport that has no reply for a request.
var ErrNoReply = errors.New("no fake reply for the request")

// ErrConnection is a ready-made transport failure for Fail.
var ErrConnection = errors.New("fake connection failure")

// Responder builds the reply of a FakeTransport from the request.
type Responder func(req *lidl.Request) (*lidl.Response, error)

// Reply is one scripted answer of a FakeTransport: a response, a failure or a function.
type Reply struct {
	response  *lidl.Response
	err       error
	responder Responder
}

// Respond answers with a response.
func Respond(response *lidl.Response) Reply {
	return Reply{response: response}
}

// Fail answers with a transport failure such as ErrConnection or lidl.ErrResponseTooLarge.
func Fail(err error) Reply {
	return Reply{err: err}
}

// ReplyFunc answers with the result of a function.
func ReplyFunc(responder Responder) Reply {
	return Reply{responder: responder}
}

// JSON answers with a status and a JSON body.
func JSON(status int, body string) Reply {
	return Respond(lidl.NewResponse(status, body).WithHeader("Content-Type", "application/json"))
}

// HTML answers with a status and an HTML body.
func HTML(status int, body string) Reply {
	return Respond(lidl.NewResponse(status, body).WithHeader("Content-Type", "text/html; charset=utf-8"))
}

// Script answers with a JavaScript body.
func Script(status int, body string) Reply {
	return Respond(lidl.NewResponse(status, body).WithHeader("Content-Type", "text/javascript"))
}

// Redirect answers with a redirect to a location.
func Redirect(status int, location string) Reply {
	return Respond(lidl.NewResponse(status, "").WithHeader("Location", location))
}

// FakeTransport is a lidl.Transport that replays scripted replies and records every request, so the
// real client can be tested without the network. A reply for a path is preferred over the shared
// queue, which is preferred over a fixed reply. A request without any reply fails with ErrNoReply. It
// is safe for concurrent use.
type FakeTransport struct {
	mu       sync.Mutex
	queue    []Reply
	routes   map[string][]Reply
	fixed    map[string]Reply
	requests []*lidl.Request
}

// NewFakeTransport creates an empty transport.
func NewFakeTransport() *FakeTransport {
	return &FakeTransport{routes: map[string][]Reply{}, fixed: map[string]Reply{}}
}

// Queue adds replies for any path, consumed in order.
func (t *FakeTransport) Queue(replies ...Reply) *FakeTransport {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.queue = append(t.queue, replies...)

	return t
}

// On adds replies for one path (for example /v4/flyer), consumed in order.
func (t *FakeTransport) On(path string, replies ...Reply) *FakeTransport {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.routes[path] = append(t.routes[path], replies...)

	return t
}

// Always answers every request to a path with the same reply once its other replies are used up.
func (t *FakeTransport) Always(path string, reply Reply) *FakeTransport {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.fixed[path] = reply

	return t
}

// Requests returns the requests received so far.
func (t *FakeTransport) Requests() []*lidl.Request {
	t.mu.Lock()
	defer t.mu.Unlock()

	return append([]*lidl.Request(nil), t.requests...)
}

// RequestsTo returns the requests received for a path.
func (t *FakeTransport) RequestsTo(path string) []*lidl.Request {
	var matching []*lidl.Request

	for _, request := range t.Requests() {
		if request.Path() == path {
			matching = append(matching, request)
		}
	}

	return matching
}

// URLs returns the URLs of the requests received so far.
func (t *FakeTransport) URLs() []string {
	requests := t.Requests()
	urls := make([]string, 0, len(requests))

	for _, request := range requests {
		urls = append(urls, request.URL)
	}

	return urls
}

// Do replays the next scripted reply and records the request.
func (t *FakeTransport) Do(_ context.Context, req *lidl.Request) (*lidl.Response, error) {
	next, ok := t.next(req)
	if !ok {
		return nil, ErrNoReply
	}

	switch {
	case next.responder != nil:
		return next.responder(req)
	case next.err != nil:
		return nil, next.err
	default:
		return next.response, nil
	}
}

func (t *FakeTransport) next(req *lidl.Request) (Reply, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.requests = append(t.requests, req)
	path := req.Path()

	if replies := t.routes[path]; len(replies) > 0 {
		t.routes[path] = replies[1:]

		return replies[0], true
	}

	if len(t.queue) > 0 {
		reply := t.queue[0]
		t.queue = t.queue[1:]

		return reply, true
	}

	reply, ok := t.fixed[path]

	return reply, ok
}
