package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

type Config struct {
	Origin string
	Secure bool
	Proxy  bool
}

type Server struct {
	db            *pgxpool.Pool
	cfg           Config
	guestIP       *throttle
	guestAccount  *throttle
	adminIP       *throttle
	passwordSlots chan struct{}
	dummyPassword string
}

func New(db *pgxpool.Pool, cfg Config) *Server {
	return &Server{
		db: db, cfg: cfg, guestIP: newThrottle(80, 1200),
		guestAccount:  newThrottle(rate.Every(15*time.Second), 6),
		adminIP:       newThrottle(rate.Every(8*time.Second), 8),
		passwordSlots: make(chan struct{}, 6),
		dummyPassword: HashPassword("invalid-server-generated-" + randomToken()),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/healthz", s.health)
	mux.HandleFunc("GET /api/contest", s.contest)
	mux.HandleFunc("GET /api/covers/{id}/{revision}", s.cover)
	mux.HandleFunc("POST /api/guest/login", s.guestLogin)
	mux.HandleFunc("POST /api/guest/logout", s.guestLogout)
	mux.HandleFunc("PUT /api/guest/vote", s.vote)
	mux.HandleFunc("POST /api/panel/login", s.adminLogin)
	mux.HandleFunc("POST /api/panel/logout", s.adminLogout)
	mux.HandleFunc("GET /api/panel/session", s.admin(s.adminSession))
	mux.HandleFunc("PUT /api/panel/contest", s.admin(s.setContest))
	mux.HandleFunc("POST /api/panel/works", s.admin(s.saveWork))
	mux.HandleFunc("PUT /api/panel/works/{id}", s.admin(s.saveWork))
	mux.HandleFunc("GET /api/panel/results", s.admin(s.results))
	mux.HandleFunc("GET /api/panel/voters", s.admin(s.voters))
	mux.HandleFunc("GET /api/panel/guests", s.admin(s.guests))
	mux.HandleFunc("PUT /api/panel/guests/{id}", s.admin(s.saveGuest))
	mux.HandleFunc("GET /api/panel/managers", s.owner(s.managers))
	mux.HandleFunc("POST /api/panel/managers", s.owner(s.saveManager))
	mux.HandleFunc("PUT /api/panel/managers/{id}", s.owner(s.saveManager))
	mux.HandleFunc("DELETE /api/panel/managers/{id}", s.owner(s.deleteManager))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		problem(w, 404, "Страница не найдена.")
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := r.Header.Get("Origin")
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" || (origin != "" && origin != s.cfg.Origin) {
				problem(w, 403, "Недопустимый источник запроса.")
				return
			}
			if r.Method != http.MethodDelete {
				mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if mediaType != "application/json" {
					problem(w, 415, "Ожидается запрос в формате JSON.")
					return
				}
			}
		}

		timeout := 12 * time.Second
		if strings.HasPrefix(r.URL.Path, "/api/panel/works") {
			timeout = 20 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		problem(w, 503, "База данных недоступна.")
		return
	}
	send(w, 200, map[string]string{"status": "ok"})
}

func decode(w http.ResponseWriter, r *http.Request, dst any, max int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	var trailing any
	if err == nil && decoder.Decode(&trailing) == io.EOF {
		return true
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		problem(w, 413, "Слишком большой запрос.")
	} else {
		problem(w, 400, "Проверьте данные запроса.")
	}
	return false
}

func send(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func problem(w http.ResponseWriter, status int, message string) {
	send(w, status, map[string]string{"error": message})
}

func dbError(w http.ResponseWriter, operation string, err error) {
	// Driver details may contain participant values. Log only the operation and class.
	slog.Error("database request failed", "operation", operation, "class", pgClass(err))
	problem(w, 503, "Сервис временно недоступен. Попробуйте ещё раз.")
}

func missing(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

type limiterEntry struct {
	limiter *rate.Limiter
	seen    time.Time
}
type throttle struct {
	mu        sync.Mutex
	entries   map[string]limiterEntry
	rate      rate.Limit
	burst     int
	lastClean time.Time
}

func newThrottle(limit rate.Limit, burst int) *throttle {
	return &throttle{entries: map[string]limiterEntry{}, rate: limit, burst: burst}
}

func (t *throttle) allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if now.Sub(t.lastClean) >= time.Minute {
		for k, entry := range t.entries {
			if now.Sub(entry.seen) > 10*time.Minute {
				delete(t.entries, k)
			}
		}
		t.lastClean = now
	}
	entry, exists := t.entries[key]
	if !exists {
		if len(t.entries) >= 30000 {
			return false
		}
		entry.limiter = rate.NewLimiter(t.rate, t.burst)
	}
	entry.seen = now
	t.entries[key] = entry
	return entry.limiter.AllowN(now, 1)
}

func (s *Server) ip(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.cfg.Proxy {
		if addr, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil {
			return addr.Unmap().String()
		}
	}
	return host
}

func throttled(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "15")
	problem(w, 429, "Слишком много попыток. Попробуйте чуть позже.")
}
