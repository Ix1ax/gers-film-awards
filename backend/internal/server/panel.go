package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ix1ax/gers-film-awards/backend/internal/identity"
)

func (s *Server) results(w http.ResponseWriter, r *http.Request, _ manager) {
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		dbError(w, "start results", err)
		return
	}
	defer tx.Rollback(ctx)
	var closed bool
	if err = tx.QueryRow(ctx, "SELECT closed FROM contest WHERE id=1").Scan(&closed); err != nil {
		dbError(w, "results status", err)
		return
	}
	rows, err := tx.Query(ctx, `SELECT a.id,a.title,a.authors,a.description,COALESCE(a.cover_revision,''),count(v.participant_id)
		FROM works a LEFT JOIN votes v ON v.work_id=a.id GROUP BY a.id ORDER BY count(v.participant_id) DESC,a.created_at,a.id`)
	if err != nil {
		dbError(w, "results query", err)
		return
	}
	result := []work{}
	total := 0
	for rows.Next() {
		var item work
		var revision string
		if err = rows.Scan(&item.ID, &item.Title, &item.Authors, &item.Description, &revision, &item.Count); err != nil {
			rows.Close()
			dbError(w, "read results", err)
			return
		}
		item.Image = workImage(item.ID, revision)
		total += item.Count
		result = append(result, item)
	}
	if err = rows.Err(); err != nil {
		dbError(w, "read results", err)
		return
	}
	send(w, 200, map[string]any{"closed": closed, "rows": result, "total": total})
}

func (s *Server) voters(w http.ResponseWriter, r *http.Request, _ manager) {
	params := r.URL.Query()
	name, film := identity.Normalize(params.Get("q")), params.Get("film")
	page, _ := strconv.Atoi(params.Get("page"))
	limit, _ := strconv.Atoi(params.Get("limit"))
	if len(name) > 256 || len(film) > 64 || page < 0 || page > 1000000 {
		problem(w, 400, "Некорректный фильтр.")
		return
	}
	if limit != 5 && limit != 10 && limit != 20 {
		limit = 5
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		dbError(w, "start voters", err)
		return
	}
	defer tx.Rollback(ctx)
	const scope = ` FROM votes v JOIN participants p ON p.id=v.participant_id JOIN works a ON a.id=v.work_id
		WHERE ($1='' OR a.id=$1) AND NOT EXISTS(SELECT 1 FROM unnest($2::text[]) word WHERE position(word in COALESCE(p.custom_login,p.login_name))=0 AND position(word in replace(lower(COALESCE(p.custom_name,p.display_name)),'ё','е'))=0)`
	args := []any{film, strings.Fields(name)}
	var total int
	if err = tx.QueryRow(ctx, "SELECT count(*)"+scope, args...).Scan(&total); err != nil {
		dbError(w, "count voters", err)
		return
	}
	if page > 0 && page*limit >= total {
		page = max(0, (total-1)/limit)
	}
	rows, err := tx.Query(ctx, "SELECT p.id,COALESCE(p.custom_name,p.display_name),COALESCE(p.custom_table,p.table_number),a.title"+scope+" ORDER BY p.login_name,p.id LIMIT $3 OFFSET $4", film, strings.Fields(name), limit, page*limit)
	if err != nil {
		dbError(w, "list voters", err)
		return
	}
	type voter struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Table int    `json:"table"`
		Film  string `json:"film"`
	}
	result := []voter{}
	for rows.Next() {
		var v voter
		if err = rows.Scan(&v.ID, &v.Name, &v.Table, &v.Film); err != nil {
			rows.Close()
			dbError(w, "read voters", err)
			return
		}
		result = append(result, v)
	}
	if err = rows.Err(); err != nil {
		dbError(w, "read voters", err)
		return
	}
	send(w, 200, map[string]any{"rows": result, "total": total, "page": page, "limit": limit})
}

func (s *Server) managers(w http.ResponseWriter, r *http.Request, _ manager) {
	rows, err := s.db.Query(r.Context(), `SELECT id,name,login,role FROM managers ORDER BY (role='owner') DESC,login`)
	if err != nil {
		dbError(w, "list managers", err)
		return
	}
	items := []manager{}
	for rows.Next() {
		var item manager
		if err = rows.Scan(&item.ID, &item.Name, &item.Login, &item.Role); err != nil {
			rows.Close()
			dbError(w, "read managers", err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		dbError(w, "read managers", err)
		return
	}
	send(w, 200, items)
}

var managerLogin = regexp.MustCompile(`^[a-z0-9._-]{3,40}$`)

func (s *Server) saveManager(w http.ResponseWriter, r *http.Request, _ manager) {
	var form struct{ Name, Login, Password string }
	if !decode(w, r, &form, 8192) {
		return
	}
	name, login, password := identity.Clean(form.Name), strings.ToLower(strings.TrimSpace(form.Login)), strings.TrimSpace(form.Password)
	if name == "" || utf8.RuneCountInString(name) > 100 || !managerLogin.MatchString(login) {
		problem(w, 400, "Проверьте ФИО и логин менеджера.")
		return
	}
	rawID := r.PathValue("id")
	if (rawID == "" || password != "") && (utf8.RuneCountInString(password) < 12 || len(password) > 256) {
		problem(w, 400, "Пароль должен содержать не меньше 12 символов.")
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
		dbError(w, "write manager", err)
		return
	}
	defer tx.Rollback(ctx)
	var item manager
	status := 200
	if rawID == "" {
		status = 201
		err = tx.QueryRow(ctx, `INSERT INTO managers(name,login,password_hash,role) VALUES($1,$2,$3,'manager') RETURNING id,name,login,role`, name, login, hash).Scan(&item.ID, &item.Name, &item.Login, &item.Role)
	} else {
		id, parseErr := strconv.ParseInt(rawID, 10, 64)
		if parseErr != nil || id <= 0 {
			problem(w, 404, "Менеджер не найден.")
			return
		}
		err = tx.QueryRow(ctx, `UPDATE managers SET name=$2,login=$3,password_hash=COALESCE(NULLIF($4,''),password_hash)
			WHERE id=$1 AND role='manager' RETURNING id,name,login,role`, id, name, login, hash).Scan(&item.ID, &item.Name, &item.Login, &item.Role)
		if err == nil && hash != "" {
			_, err = tx.Exec(ctx, "DELETE FROM sessions WHERE manager_id=$1", id)
		}
	}
	if missing(err) {
		problem(w, 404, "Менеджер не найден.")
		return
	}
	if pgClass(err) == "23505" {
		problem(w, 409, "Этот логин уже занят.")
		return
	}
	if err != nil {
		dbError(w, "save manager", err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		dbError(w, "commit manager", err)
		return
	}
	send(w, status, item)
}

func (s *Server) deleteManager(w http.ResponseWriter, r *http.Request, _ manager) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		problem(w, 404, "Менеджер не найден.")
		return
	}
	tag, err := s.db.Exec(r.Context(), "DELETE FROM managers WHERE id=$1 AND role='manager'", id)
	if err != nil {
		dbError(w, "delete manager", err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 404, "Менеджер не найден.")
		return
	}
	w.WriteHeader(204)
}
