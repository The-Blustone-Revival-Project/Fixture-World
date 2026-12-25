// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

// The stock RankUpEquipment form omits otp. Correlate it only with the
// most recent PV-validated player in this world's verified adapter session.
// Never persist a binding or substitute it for a fresh PV validation.
const bindingTTL = 10 * time.Minute
const bindingCapacity = 4096

type bindingKey struct{}
type bindingCache struct {
	mu      sync.Mutex
	entries map[string]*verifiedPlayer
}
type verifiedPlayer struct {
	id      uint32
	otp     string
	expires time.Time
}
type binding struct {
	cache  *bindingCache
	handle string
}

// Called exclusively after verifying the Transport client certificate.
func (cache *bindingCache) attach(r *http.Request) *http.Request {
	values := r.Header.Values("X-Blustone-Session")
	if len(values) != 1 || len(values[0]) != 64 {
		return r
	}
	if _, err := hex.DecodeString(values[0]); err != nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), bindingKey{}, binding{cache, values[0]}))
}

func (b binding) lookup(id uint32) string {
	if b.cache == nil {
		return ""
	}
	b.cache.mu.Lock()
	defer b.cache.mu.Unlock()
	v := b.cache.entries[b.handle]
	if v == nil || v.id != id || !time.Now().Before(v.expires) {
		return ""
	}
	return v.otp
}

func (b binding) remember(id uint32, otp string) {
	if b.cache == nil {
		return
	}
	b.cache.mu.Lock()
	defer b.cache.mu.Unlock()
	if v := b.cache.entries[b.handle]; v != nil {
		v.id, v.otp, v.expires = id, otp, time.Now().Add(bindingTTL)
		return
	}
	if len(b.cache.entries) >= bindingCapacity {
		return
	}
	b.cache.entries[b.handle] = &verifiedPlayer{id, otp, time.Now().Add(bindingTTL)}
	// One timer per active binding. Even an idle server releases expired OTPs.
	time.AfterFunc(bindingTTL, b.expire)
}

func (b binding) expire() {
	b.cache.mu.Lock()
	defer b.cache.mu.Unlock()
	if v := b.cache.entries[b.handle]; v != nil {
		if remaining := time.Until(v.expires); remaining > 0 {
			time.AfterFunc(remaining, b.expire)
			return
		}
		delete(b.cache.entries, b.handle)
	}
}
