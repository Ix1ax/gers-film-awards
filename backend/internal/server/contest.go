package server

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image/jpeg"
	"net/http"
	"strings"
	"unicode/utf8"
)

type work struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Authors     string `json:"authors"`
	Description string `json:"description"`
	Image       string `json:"image"`
	Count       int    `json:"count"`
}

func workImage(id, revision string) string {
	if revision == "" {
		return ""
	}
	return "/api/covers/" + id + "/" + revision
}

func (s *Server) contest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var closed bool
	if err := s.db.QueryRow(ctx, "SELECT closed FROM contest WHERE id=1").Scan(&closed); err != nil {
		dbError(w, "contest status", err)
		return
	}
	rows, err := s.db.Query(ctx, `SELECT id,title,authors,description,COALESCE(cover_revision,'') FROM works ORDER BY created_at,id`)
	if err != nil {
		dbError(w, "list works", err)
		return
	}
	works := []work{}
	for rows.Next() {
		var item work
		var revision string
		if err = rows.Scan(&item.ID, &item.Title, &item.Authors, &item.Description, &revision); err != nil {
			rows.Close()
			dbError(w, "read works", err)
			return
		}
		item.Image = workImage(item.ID, revision)
		works = append(works, item)
	}
	if err = rows.Err(); err != nil {
		dbError(w, "read works", err)
		return
	}

	person, err := s.getGuest(r)
	if err != nil {
		dbError(w, "contest guest", err)
		return
	}
	var currentVote string
	if person != nil {
		err = s.db.QueryRow(ctx, "SELECT work_id FROM votes WHERE participant_id=$1", person.id).Scan(&currentVote)
		if err != nil && !missing(err) {
			dbError(w, "get vote", err)
			return
		}
	}
	send(w, 200, struct {
		Closed bool   `json:"closed"`
		Films  []work `json:"films"`
		Guest  *guest `json:"guest"`
		Vote   string `json:"vote"`
	}{closed, works, person, currentVote})
}

func (s *Server) vote(w http.ResponseWriter, r *http.Request) {
	person, err := s.getGuest(r)
	if err != nil {
		dbError(w, "vote session", err)
		return
	}
	if person == nil {
		problem(w, 401, "Войдите, чтобы проголосовать.")
		return
	}
	var form struct{ Film string }
	if !decode(w, r, &form, 4096) {
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		dbError(w, "start vote", err)
		return
	}
	defer tx.Rollback(ctx)
	var closed bool
	if err := tx.QueryRow(ctx, "SELECT closed FROM contest WHERE id=1 FOR SHARE").Scan(&closed); err != nil {
		dbError(w, "lock contest", err)
		return
	}
	if closed {
		problem(w, 409, "Голосование уже закрыто.")
		return
	}
	tag, err := tx.Exec(ctx, `INSERT INTO votes(participant_id,work_id) SELECT p.id,a.id FROM participants p,works a WHERE p.id=$1 AND p.active AND a.id=$2
		ON CONFLICT(participant_id) DO UPDATE SET work_id=EXCLUDED.work_id,updated_at=now()`, person.id, form.Film)
	if err != nil {
		dbError(w, "save vote", err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 404, "Это дело недоступно.")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		dbError(w, "commit vote", err)
		return
	}
	send(w, 200, map[string]string{"vote": form.Film})
}

func (s *Server) setContest(w http.ResponseWriter, r *http.Request, _ manager) {
	var form struct{ Closed *bool }
	if !decode(w, r, &form, 4096) {
		return
	}
	if form.Closed == nil {
		problem(w, 400, "Укажите состояние голосования.")
		return
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE contest SET closed=$1 WHERE id=1", *form.Closed); err != nil {
		dbError(w, "set contest status", err)
		return
	}
	send(w, 200, map[string]bool{"closed": *form.Closed})
}

func (s *Server) saveWork(w http.ResponseWriter, r *http.Request, _ manager) {
	var form struct {
		Title, Authors, Description string
		Image                       *string
	}
	if !decode(w, r, &form, 2<<20) {
		return
	}
	title, authors, description := strings.TrimSpace(form.Title), strings.TrimSpace(form.Authors), strings.TrimSpace(form.Description)
	if title == "" || authors == "" || utf8.RuneCountInString(title) > 100 || utf8.RuneCountInString(authors) > 120 || utf8.RuneCountInString(description) > 500 {
		problem(w, 400, "Проверьте название, авторов и описание дела.")
		return
	}
	var cover []byte
	var revision any
	if form.Image != nil && *form.Image != "" {
		const prefix = "data:image/jpeg;base64,"
		data, ok := strings.CutPrefix(*form.Image, prefix)
		if !ok || len(data) > 1400000 {
			problem(w, 400, "Обложка должна быть изображением JPEG размером до 1 МБ.")
			return
		}
		var err error
		cover, err = base64.StdEncoding.DecodeString(data)
		if err != nil || len(cover) > 1048576 {
			problem(w, 400, "Не удалось открыть обложку.")
			return
		}
		dimensions, err := jpeg.DecodeConfig(bytes.NewReader(cover))
		if err != nil || dimensions.Width < 1 || dimensions.Height < 1 || dimensions.Width > 1600 || dimensions.Height > 1600 {
			problem(w, 400, "Не удалось открыть обложку или её размер слишком большой.")
			return
		}
		hash := sha256.Sum256(cover)
		revision = hex.EncodeToString(hash[:16])
	}
	var item work
	var imageRevision string
	id := r.PathValue("id")
	ctx := r.Context()
	status := 200
	var err error
	if id == "" {
		status = 201
		err = s.db.QueryRow(ctx, `INSERT INTO works(id,title,authors,description,cover,cover_revision)
			VALUES($1,$2,$3,$4,$5,$6) RETURNING id,title,authors,description,COALESCE(cover_revision,'')`,
			rand.Text(), title, authors, description, cover, revision).Scan(&item.ID, &item.Title, &item.Authors, &item.Description, &imageRevision)
	} else {
		err = s.db.QueryRow(ctx, `UPDATE works SET title=$2,authors=$3,description=$4,
			cover=CASE WHEN $5 THEN $6 ELSE cover END,cover_revision=CASE WHEN $5 THEN $7 ELSE cover_revision END WHERE id=$1
			RETURNING id,title,authors,description,COALESCE(cover_revision,'')`,
			id, title, authors, description, form.Image != nil, cover, revision).Scan(&item.ID, &item.Title, &item.Authors, &item.Description, &imageRevision)
	}
	if missing(err) {
		problem(w, 404, "Дело не найдено.")
		return
	}
	if err != nil {
		dbError(w, "save work", err)
		return
	}
	item.Image = workImage(item.ID, imageRevision)
	send(w, status, item)
}

func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	var data []byte
	err := s.db.QueryRow(r.Context(), `SELECT cover FROM works WHERE id=$1 AND cover_revision=$2`, r.PathValue("id"), r.PathValue("revision")).Scan(&data)
	if missing(err) {
		problem(w, 404, "Обложка не найдена.")
		return
	}
	if err != nil {
		dbError(w, "serve cover", err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}
