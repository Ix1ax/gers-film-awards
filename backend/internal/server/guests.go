package server

import (
	"github.com/Ix1ax/gers-film-awards/backend/internal/identity"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type panelGuest struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Login          string `json:"login"`
	Table          int    `json:"table"`
	CustomPassword bool   `json:"customPassword"`
	Film           string `json:"film"`
}

const guestFields = "p.id,COALESCE(p.custom_name,p.display_name),COALESCE(p.custom_login,p.login_name),COALESCE(p.custom_table,p.table_number),p.password_hash IS NOT NULL,COALESCE(a.title,'')"

func (s *Server) guests(w http.ResponseWriter, r *http.Request, _ manager) {
	rows, err := s.db.Query(r.Context(), "SELECT "+guestFields+" FROM participants p LEFT JOIN votes v ON v.participant_id=p.id LEFT JOIN works a ON a.id=v.work_id WHERE p.active ORDER BY COALESCE(p.custom_table,p.table_number),COALESCE(p.custom_name,p.display_name),p.id")
	if err != nil {
		dbError(w, "list guests", err)
		return
	}
	defer rows.Close()
	items := []panelGuest{}
	for rows.Next() {
		var g panelGuest
		if err = rows.Scan(&g.ID, &g.Name, &g.Login, &g.Table, &g.CustomPassword, &g.Film); err != nil {
			dbError(w, "read guests", err)
			return
		}
		items = append(items, g)
	}
	if err = rows.Err(); err != nil {
		dbError(w, "read guests", err)
		return
	}
	send(w, 200, items)
}

func (s *Server) saveGuest(w http.ResponseWriter, r *http.Request, _ manager) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 404, "Гость не найден.")
		return
	}
	var form struct {
		Name, Login, Password string
		Table                 int
		ResetPassword         bool
	}
	if !decode(w, r, &form, 8192) {
		return
	}
	name := identity.Clean(form.Name)
	login, ok := identity.GuestLogin(form.Login)
	password := strings.TrimSpace(form.Password)
	if !ok || name == "" || utf8.RuneCountInString(name) > 100 || form.Table < 1 || form.Table > 9999 || len(password) > 256 || (form.ResetPassword && password != "") {
		problem(w, 400, "Проверьте имя, логин, стол и пароль.")
		return
	}
	var hash string
	if password != "" {
		select {
		case s.passwordSlots <- struct{}{}:
			hash = HashPassword(password)
			<-s.passwordSlots
		default:
			throttled(w)
			return
		}
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		dbError(w, "edit guest", err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(416724032)"); err != nil {
		dbError(w, "lock guests", err)
		return
	}
	var conflict bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM participants WHERE active AND id<>$1 AND COALESCE(custom_login,login_name)=$2)", id, login).Scan(&conflict); err != nil {
		dbError(w, "check guest login", err)
		return
	}
	if conflict {
		problem(w, 409, "Этот логин уже используется другим гостем. Укажите уникальный логин.")
		return
	}
	tag, err := tx.Exec(ctx, "UPDATE participants SET custom_name=$2,custom_login=$3,custom_table=$4,password_hash=CASE WHEN $5 THEN NULL WHEN $6<>'' THEN $6 ELSE password_hash END WHERE id=$1 AND active", id, name, login, form.Table, form.ResetPassword, hash)
	if err != nil {
		dbError(w, "save guest", err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 404, "Гость не найден.")
		return
	}
	if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE participant_id=$1", id); err != nil {
		dbError(w, "revoke guest sessions", err)
		return
	}
	var g panelGuest
	err = tx.QueryRow(ctx, "SELECT "+guestFields+" FROM participants p LEFT JOIN votes v ON v.participant_id=p.id LEFT JOIN works a ON a.id=v.work_id WHERE p.id=$1", id).Scan(&g.ID, &g.Name, &g.Login, &g.Table, &g.CustomPassword, &g.Film)
	if err != nil {
		dbError(w, "read saved guest", err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		dbError(w, "commit guest", err)
		return
	}
	send(w, 200, g)
}
