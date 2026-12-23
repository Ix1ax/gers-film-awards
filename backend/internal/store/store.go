package store

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ix1ax/gers-film-awards/backend/internal/roster"
)

//go:embed schema.sql
var schema string

func Migrate(ctx context.Context, db *pgxpool.Pool) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(416724031)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, schema); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ImportRoster(ctx context.Context, db *pgxpool.Pool, guests []roster.Guest) error {
	if len(guests) == 0 {
		return fmt.Errorf("empty roster")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(416724032)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE incoming_roster (display_name text, login_name text, table_number integer, PRIMARY KEY(login_name,table_number)) ON COMMIT DROP`); err != nil {
		return err
	}
	rows := make([][]any, 0, len(guests))
	for _, person := range guests {
		rows = append(rows, []any{person.Name, person.Login, person.Table})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"incoming_roster"}, []string{"display_name", "login_name", "table_number"}, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO participants(display_name,login_name,table_number)
		SELECT display_name,login_name,table_number FROM incoming_roster
		ON CONFLICT (login_name,table_number) DO UPDATE SET display_name=EXCLUDED.display_name,active=true
		WHERE NOT participants.active OR participants.display_name IS DISTINCT FROM EXCLUDED.display_name`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE participants p SET active=false
		WHERE active AND NOT EXISTS (SELECT 1 FROM incoming_roster i WHERE (i.login_name,i.table_number)=(p.login_name,p.table_number))`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions s USING participants p WHERE s.participant_id=p.id AND NOT p.active`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
