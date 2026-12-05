package rest

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const (
	loginAttemptsPerMinute = 20
	maxLoginClients        = 4096
)

type loginWindow struct {
	attempts int
	expires  time.Time
}

type loginLimiter struct {
	mu        sync.Mutex
	clients   map[string]loginWindow
	cleanupAt time.Time
}

func (l *loginLimiter) retryAfter(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !now.Before(l.cleanupAt) {
		for key, window := range l.clients {
			if !now.Before(window.expires) {
				delete(l.clients, key)
			}
		}
		l.cleanupAt = now.Add(time.Minute)
	}

	window, exists := l.clients[ip]
	if !exists {
		if len(l.clients) >= maxLoginClients {
			return l.cleanupAt.Sub(now)
		}
		window.expires = now.Add(time.Minute)
	} else if !now.Before(window.expires) {
		window = loginWindow{expires: now.Add(time.Minute)}
	}
	if window.attempts >= loginAttemptsPerMinute {
		return window.expires.Sub(now)
	}
	window.attempts++
	l.clients[ip] = window
	return 0
}

func (l *loginLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if retry := l.retryAfter(remoteIP(r.RemoteAddr), time.Now()); retry > 0 {
			seconds := int((retry + time.Second - 1) / time.Second)
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			respondError(w, http.StatusTooManyRequests, "Too many login attempts")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func remoteIP(remoteAddr string) string {
	address, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		address = remoteAddr
	}
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return ""
	}
	return ip.WithZone("").Unmap().String()
}
