package realms

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/df-mc/go-xsapi/v2/xal/xsts"
	"github.com/sandertv/gophertunnel/minecraft/auth"
)

// Concurrent xboxToken calls must not race on the cached XBL token.
func TestXboxTokenConcurrentSafe(t *testing.T) {
	var info xsts.UserInfo
	info.UserHash = "uhs"
	valid := &auth.XBLToken{AuthorizationToken: &xsts.Token{
		Token:         "tok",
		NotAfter:      time.Now().Add(time.Hour),
		DisplayClaims: xsts.DisplayClaims{UserInfo: []xsts.UserInfo{info}},
	}}
	c := &Client{xblToken: valid}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := c.xboxToken(context.Background())
			if err != nil || tok != valid {
				t.Errorf("xboxToken = (%v, %v)", tok, err)
			}
		}()
	}
	wg.Wait()
}
