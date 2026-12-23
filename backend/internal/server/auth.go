package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"

	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/argon2"

	"github.com/Ix1ax/gers-film-awards/backend/internal/identity"
)

const (
	guestCookie = "gers_guest_session"
	adminCookie = "gers_admin_session"
)

type guest struct {
	id    int64
	Name  string `json:"name"`
	Table int    `json:"table"`
}

type manager struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Login string `json:"login"`
	Role  string `json:"role"`
}

func HashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	digest := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	return base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(digest)
}

func VerifyPassword(password, hash string) bool {
	saltEncoded, keyEncoded, ok := strings.Cut(hash, ".")
	if !ok {
		return false
	}
	salt, e1 := base64.RawStdEncoding.DecodeString(saltEncoded)
	expected, e2 := base64.RawStdEncoding.DecodeString(keyEncoded)
	if e1 != nil || e2 != nil || len(salt) != 16 || len(expected) != 32 {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func randomToken() string {
	bytes := make([]byte, 32)
	_, _ = rand.Read(bytes)
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func cookieDigest(r *http.Request, name string) []byte {
	cookie, err := r.Cookie(name)
	if err != nil || len(cookie.Value) != 43 {
		return nil
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	return hash[:]
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: s.cfg.Secure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request, name string, participantID, managerID any, ttl time.Duration) error {
	ctx := r.Context()
	token := randomToken()
	hash := sha256.Sum256([]byte(token))
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if previous := cookieDigest(r, name); previous != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE token=$1", previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions(token,participant_id,manager_id,expires_at) VALUES($1,$2,$3,$4)`, hash[:], participantID, managerID, time.Now().Add(ttl)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.setCookie(w, name, token, int(ttl.Seconds()))
	return nil
}

func (s *Server) dropSession(w http.ResponseWriter, r *http.Request, name string) {
	if token := cookieDigest(r, name); token != nil {
		if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE token=$1", token); err != nil {
			dbError(w, "logout", err)
			return
		}
	}
	s.setCookie(w, name, "", -1)
	w.WriteHeader(204)
}

func (s *Server) guestLogout(w http.ResponseWriter, r *http.Request) {
	s.dropSession(w, r, guestCookie)
}
func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	s.dropSession(w, r, adminCookie)
}

func (s *Server) guestLogin(w http.ResponseWriter, r *http.Request) {
	if !s.guestIP.allow(s.ip(r)) {
		throttled(w)
		return
	}
	var form struct {
		Name  string
		Table string
	}
	if !decode(w, r, &form, 4096) {
		return
	}
	login, nameOK := identity.GuestLogin(form.Name)
	password := strings.TrimSpace(form.Table)
	table, _ := identity.Table(password)
	if !nameOK || password == "" || len(password) > 256 {
		problem(w, 401, "Проверьте логин и пароль.")
		return
	}
	if !s.guestAccount.allow(s.ip(r) + ":" + login) {
		throttled(w)
		return
	}
	var person guest
	var hash string
	err := s.db.QueryRow(r.Context(), "SELECT id,COALESCE(custom_name,display_name),COALESCE(custom_table,table_number),COALESCE(password_hash,'') FROM participants WHERE COALESCE(custom_login,login_name)=$1 AND active AND (password_hash IS NOT NULL OR COALESCE(custom_table,table_number)=$2) ORDER BY (password_hash IS NOT NULL) DESC LIMIT 1", login, table).Scan(&person.id, &person.Name, &person.Table, &hash)
	if missing(err) {
		problem(w, 401, "Проверьте логин и пароль.")
		return
	}
	if err != nil {
		dbError(w, "guest login", err)
		return
	}
	if hash != "" {
		select {
		case s.passwordSlots <- struct{}{}:
			ok := VerifyPassword(password, hash)
			<-s.passwordSlots
			if !ok {
				problem(w, 401, "Проверьте логин и пароль.")
				return
			}
		default:
			throttled(w)
			return
		}
	}
	if err = s.createSession(w, r, guestCookie, person.id, nil, 12*time.Hour); err != nil {
		dbError(w, "guest session", err)
		return
	}
	send(w, 200, person)
}

func (s *Server) getGuest(r *http.Request) (*guest, error) {
	token := cookieDigest(r, guestCookie)
	if token == nil {
		return nil, nil
	}
	var g guest
	err := s.db.QueryRow(r.Context(), `SELECT p.id,COALESCE(p.custom_name,p.display_name),COALESCE(p.custom_table,p.table_number) FROM sessions s JOIN participants p ON p.id=s.participant_id WHERE s.token=$1 AND s.expires_at>now() AND p.active`, token).Scan(&g.id, &g.Name, &g.Table)
	if missing(err) {
		return nil, nil
	}
	return &g, err
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if !s.adminIP.allow(s.ip(r)) {
		throttled(w)
		return
	}
	var form struct {
		Login    string
		Password string
	}
	if !decode(w, r, &form, 4096) {
		return
	}
	login := strings.ToLower(strings.TrimSpace(form.Login))
	password := strings.TrimSpace(form.Password)
	if len(login) > 40 || len(password) > 256 || len(password) == 0 {
		problem(w, 401, "Неверный логин или пароль.")
		return
	}
	select {
	case s.passwordSlots <- struct{}{}:
		defer func() { <-s.passwordSlots }()
	default:
		throttled(w)
		return
	}
	var m manager
	hash := s.dummyPassword
	err := s.db.QueryRow(r.Context(), `SELECT id,name,login,role,password_hash FROM managers WHERE login=$1`, login).Scan(&m.ID, &m.Name, &m.Login, &m.Role, &hash)
	if err != nil && !missing(err) {
		dbError(w, "manager login", err)
		return
	}
	ok := VerifyPassword(password, hash)
	if !ok || missing(err) {
		problem(w, 401, "Неверный логин или пароль.")
		return
	}
	if err := s.createSession(w, r, adminCookie, nil, m.ID, 8*time.Hour); err != nil {
		dbError(w, "manager session", err)
		return
	}
	send(w, 200, m)
}

type managerHandler func(http.ResponseWriter, *http.Request, manager)

func (s *Server) admin(handler managerHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := cookieDigest(r, adminCookie)
		if token == nil {
			problem(w, 401, "Войдите в оргкомитет.")
			return
		}
		var m manager
		err := s.db.QueryRow(r.Context(), `SELECT m.id,m.name,m.login,m.role FROM sessions s JOIN managers m ON m.id=s.manager_id WHERE s.token=$1 AND s.expires_at>now()`, token).Scan(&m.ID, &m.Name, &m.Login, &m.Role)
		if missing(err) {
			problem(w, 401, "Войдите в оргкомитет.")
			return
		}
		if err != nil {
			dbError(w, "validate manager session", err)
			return
		}
		handler(w, r, m)
	}
}

func (s *Server) owner(handler managerHandler) http.HandlerFunc {
	return s.admin(func(w http.ResponseWriter, r *http.Request, m manager) {
		if m.Role != "owner" {
			problem(w, 403, "Доступно только главному менеджеру.")
			return
		}
		handler(w, r, m)
	})
}

func (s *Server) adminSession(w http.ResponseWriter, _ *http.Request, m manager) {
	send(w, 200, m)
}

func pgClass(err error) string {
	var databaseError *pgconn.PgError
	if errors.As(err, &databaseError) {
		return databaseError.Code
	}
	return "transport"
}

func (s *Server) PurgeSessions(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_, _ = s.db.Exec(queryCtx, "DELETE FROM sessions WHERE expires_at<=now()")
			cancel()
		}
	}
}
