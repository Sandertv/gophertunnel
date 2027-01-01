package auth

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

// Typed-nil XBLTokenCache in context must not panic in ContextSession or RequestXBLToken.
func TestTypedNilXBLTokenCacheDoesNotPanic(t *testing.T) {
	var nilCache *XBLTokenCache
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Header: make(http.Header), Body: http.NoBody, Request: req}, nil
	})}
	ctx := WithXBLTokenCache(WithContextClient(context.Background(), client), nilCache)
	if sess := ContextSession(ctx, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "a"})); sess == nil {
		t.Fatal("ContextSession returned nil")
	}
	if _, err := RequestXBLToken(ctx, &oauth2.Token{AccessToken: "a", Expiry: time.Now().Add(time.Hour)}, "http://xboxlive.com"); err == nil {
		t.Fatal("expected HTTP 401 error, got nil")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := f(r)
	if resp != nil && resp.Body == nil {
		resp.Body = io.NopCloser(strings.NewReader(""))
	}
	return resp, err
}
