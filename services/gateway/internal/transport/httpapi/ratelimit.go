package httpapi

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// reasonRateLimited tells a client that it is the one sending too much, as opposed to a 429 that
// only says a service behind the gateway is busy.
const reasonRateLimited = "RATE_LIMITED"

// idleKeyLifetime is how long a client that sends nothing is remembered.
const idleKeyLifetime = 10 * time.Minute

// RateLimits say how many requests a client may send (ADR 0004). Each is a bucket of tokens: it
// holds as many as the limit per minute and gets one back every minute/limit, so a new client may
// send the whole limit at once and then one request per refill.
type RateLimits struct {
	LoginPerMinutePerIP         int // Register and Login, counted apart from everything else
	RequestsPerMinutePerIP      int // all other requests, with or without a token
	RequestsPerMinutePerAccount int // requests with a valid token, whatever the address
	// MaxTrackedKeys bounds the memory: so many addresses (and so many accounts) are remembered at
	// most. A new one over that is refused until an idle one expires.
	MaxTrackedKeys int
}

// keyedLimiter keeps a bucket of tokens for each key (an address, an account).
type keyedLimiter struct {
	mutex     sync.Mutex
	buckets   map[string]*bucket
	perMinute int
	maxKeys   int
	now       func() time.Time

	// While the table is full, a request with a new key looks for idle keys to forget. That costs
	// a pass over the whole table, so it is done once a second at most, however many requests ask
	// (an attacker that fills the table must not also make every request expensive).
	lastPurge  time.Time
	nextExpiry time.Time // when the first key that is not idle yet becomes idle, as of the last pass
}

type bucket struct {
	tokenBucket *rate.Limiter
	lastSeen    time.Time
}

// minPurgeInterval is the shortest time between two passes over a full table.
const minPurgeInterval = time.Second

func newKeyedLimiter(perMinute, maxKeys int, now func() time.Time) *keyedLimiter {
	if perMinute < 1 || maxKeys < 1 {
		panic("httpapi: a rate limit and the number of keys must be at least 1")
	}
	return &keyedLimiter{buckets: make(map[string]*bucket), perMinute: perMinute, maxKeys: maxKeys, now: now}
}

// allow takes a token of the key. When there is none, it says how long until there is one.
func (limiter *keyedLimiter) allow(key string) (allowed bool, retryAfter time.Duration) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	now := limiter.now()
	entry, known := limiter.buckets[key]
	if !known {
		if len(limiter.buckets) >= limiter.maxKeys && now.Sub(limiter.lastPurge) >= minPurgeInterval {
			limiter.forgetIdleKeys(now)
		}
		if len(limiter.buckets) >= limiter.maxKeys {
			return false, max(time.Second, limiter.nextExpiry.Sub(now))
		}
		entry = &bucket{tokenBucket: rate.NewLimiter(rate.Limit(float64(limiter.perMinute)/60), limiter.perMinute)}
		limiter.buckets[key] = entry
	}
	entry.lastSeen = now

	reservation := entry.tokenBucket.ReserveN(now, 1)
	if wait := reservation.DelayFrom(now); wait > 0 {
		reservation.CancelAt(now) // a refused request must not use up a token
		return false, wait
	}
	return true, 0
}

func (limiter *keyedLimiter) forgetIdleKeys(now time.Time) {
	limiter.lastPurge = now
	limiter.nextExpiry = time.Time{}
	for key, entry := range limiter.buckets {
		expiry := entry.lastSeen.Add(idleKeyLifetime)
		if !now.Before(expiry) {
			delete(limiter.buckets, key)
		} else if limiter.nextExpiry.IsZero() || expiry.Before(limiter.nextExpiry) {
			limiter.nextExpiry = expiry
		}
	}
}

// writeRateLimited answers 429 and says when to come back.
func writeRateLimited(writer http.ResponseWriter, retryAfter time.Duration) {
	markRejectedByLimit(writer)
	// milliseconds first: the library works in floating point and 12 s may come out as 12.000001 s
	seconds := math.Ceil(retryAfter.Round(time.Millisecond).Seconds())
	writer.Header().Set("Retry-After", strconv.Itoa(max(1, int(seconds))))
	problem := newProblem(http.StatusTooManyRequests, "too many requests, wait and try again")
	problem.Reason = reasonRateLimited
	writeProblem(writer, problem)
}

// limitRatePerAddress counts the requests of each client address. Signing in has a limit of its
// own, so that guessing passwords is slowed down without taking browsing away. Health checks have
// none. It stands before the limit of requests in flight: an address that sends too much must not
// hold the places meant for the others.
func limitRatePerAddress(limits RateLimits, trustedProxies []netip.Prefix, now func() time.Time, next http.Handler) http.Handler {
	signIns := newKeyedLimiter(limits.LoginPerMinutePerIP, limits.MaxTrackedKeys, now)
	everythingElse := newKeyedLimiter(limits.RequestsPerMinutePerIP, limits.MaxTrackedKeys, now)

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isHealthCheck(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		limiter := everythingElse
		if isSignInRequest(request) {
			limiter = signIns
		}
		if allowed, retryAfter := limiter.allow(clientAddress(request, trustedProxies)); !allowed {
			writeRateLimited(writer, retryAfter)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func isSignInRequest(request *http.Request) bool {
	return request.Method == http.MethodPost &&
		(request.URL.Path == "/v1/auth/login" || request.URL.Path == "/v1/auth/register")
}

// clientAddress tells where a request comes from. The address of the connection is the proxy's
// when there is one, so the header X-Forwarded-For is read, but only if the connection comes from
// a proxy we trust: anyone can write that header. A proxy appends the address it saw to the end
// of it, so the last address that is not a trusted proxy is the client, and whatever stands before
// it is only what the client claims.
func clientAddress(request *http.Request, trustedProxies []netip.Prefix) string {
	connectionAddress := addressOfConnection(request)
	if !isTrustedProxy(connectionAddress, trustedProxies) {
		return keyOfAddress(connectionAddress)
	}
	// a proxy may add its own line to the header instead of appending to the client's line
	forwardedFor := strings.Join(request.Header.Values("X-Forwarded-For"), ",")
	if forwardedFor == "" {
		return keyOfAddress(connectionAddress)
	}
	hops := strings.Split(forwardedFor, ",")
	for index := len(hops) - 1; index >= 0; index-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[index]))
		if err != nil {
			return keyOfAddress(connectionAddress) // not an address: believe nothing of the header
		}
		if hop = hop.Unmap(); !isTrustedProxy(hop, trustedProxies) {
			return keyOfAddress(hop)
		}
	}
	return keyOfAddress(connectionAddress)
}

// keyOfAddress is what a client is counted by. An IPv6 client owns a whole /64 network and can
// send from any address in it, so it is counted by the network; the name of the interface in an
// address (fe80::1%eth0) is no part of who the client is.
func keyOfAddress(address netip.Addr) string {
	address = address.WithZone("")
	if address.Is6() {
		network, err := address.Prefix(64)
		if err == nil {
			return network.String()
		}
	}
	return address.String()
}

func addressOfConnection(request *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return address.Unmap()
}

func isTrustedProxy(address netip.Addr, trustedProxies []netip.Prefix) bool {
	for _, network := range trustedProxies {
		if network.Contains(address) {
			return true
		}
	}
	return false
}
