package auth

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	rateBurst   = 5
	rateWindow  = time.Minute // rateBurst attempts per window, refilled continuously
	rateIdleTTL = 10 * time.Minute
)

type visitor struct {
	limiter *rate.Limiter
	last    time.Time
}

// RateLimiter is a per-IP token bucket for login and first-run.
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
}

func NewRateLimiter() *RateLimiter { return &RateLimiter{visitors: map[string]*visitor{}} }

// Allow spends one token for ip; false means the caller is over the limit.
func (r *RateLimiter) Allow(ip string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.visitors[ip]
	if !ok {
		v = &visitor{limiter: rate.NewLimiter(rate.Every(rateWindow/rateBurst), rateBurst)}
		r.visitors[ip] = v
	}
	v.last = now
	return v.limiter.AllowN(now, 1)
}

// Sweep drops entries idle for more than rateIdleTTL.
func (r *RateLimiter) Sweep(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for ip, v := range r.visitors {
		if now.Sub(v.last) > rateIdleTTL {
			delete(r.visitors, ip)
		}
	}
}

func (r *RateLimiter) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.visitors)
}
