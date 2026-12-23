package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ix1ax/gers-film-awards/backend/internal/roster"
	"github.com/Ix1ax/gers-film-awards/backend/internal/server"
	"github.com/Ix1ax/gers-film-awards/backend/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("gers-awards", "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}
	var guests []roster.Guest
	switch command {
	case "check-roster", "import-roster":
		if len(args) != 2 && !(command == "import-roster" && len(args) == 3 && args[2] == "--allow-incomplete") {
			return fmt.Errorf("usage: gers-awards %s seating.xlsx", command)
		}
		list, report, err := roster.Parse(args[1])
		_ = json.NewEncoder(os.Stdout).Encode(report)
		if err != nil {
			return err
		}
		if len(report.Conflicts) > 0 || len(report.Issues) > 0 {
			return fmt.Errorf("resolve seating issues before importing")
		}
		if command == "check-roster" {
			return nil
		}
		if len(report.Incomplete) > 0 && len(args) != 3 {
			return fmt.Errorf("incomplete entries: correct the file or import complete entries with --allow-incomplete")
		}
		guests = list
	case "serve", "migrate":
		if len(args) > 1 {
			return fmt.Errorf("unexpected arguments")
		}
	default:
		return fmt.Errorf("unknown command %q", command)
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	dbConfig, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL")
	}
	dbConfig.MaxConns = 36
	dbConfig.MinConns = 4
	dbConfig.MaxConnIdleTime = 5 * time.Minute
	dbConfig.ConnConfig.ConnectTimeout = 5 * time.Second

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	start, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	db, err := pgxpool.NewWithConfig(start, dbConfig)
	if err != nil {
		return fmt.Errorf("database pool unavailable")
	}
	defer db.Close()
	if err = store.Migrate(start, db); err != nil {
		return fmt.Errorf("database setup failed: %w", err)
	}
	if command == "migrate" {
		return nil
	}
	if command == "import-roster" {
		if err = store.ImportRoster(start, db, guests); err != nil {
			return fmt.Errorf("roster import failed")
		}
		fmt.Printf("Imported %d participants.\n", len(guests))
		return nil
	}
	if err = ensureOwner(start, db); err != nil {
		return err
	}
	origin := strings.TrimRight(os.Getenv("APP_ORIGIN"), "/")
	secure := strings.HasPrefix(origin, "https://")
	if !secure && origin != "http://127.0.0.1:8080" && origin != "http://127.0.0.1:5173" && origin != "http://localhost:5173" {
		return fmt.Errorf("APP_ORIGIN must be the site's HTTPS origin or a local development origin")
	}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	app := server.New(db, server.Config{Origin: origin, Secure: secure, Proxy: os.Getenv("TRUST_PROXY") == "true"})
	go app.PurgeSessions(ctx)
	httpServer := &http.Server{
		Addr: address, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 25 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	go func() {
		<-ctx.Done()
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := httpServer.Shutdown(shutdown); err != nil {
			slog.Error("shutdown", "error", err)
		}
	}()
	slog.Info("serving API", "address", address)
	if err = httpServer.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func ensureOwner(ctx context.Context, db *pgxpool.Pool) error {
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM managers WHERE role='owner')`).Scan(&exists); err != nil {
		return fmt.Errorf("could not check owner account")
	}
	if exists {
		return nil
	}
	login := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_LOGIN")))
	password := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
	if len(login) < 3 || len(login) > 40 || len(password) < 12 || len(password) > 256 {
		return fmt.Errorf("configure ADMIN_LOGIN and a password of at least 12 characters")
	}
	if _, err := db.Exec(ctx, `INSERT INTO managers(name,login,password_hash,role) VALUES('Оргкомитет',$1,$2,'owner') ON CONFLICT DO NOTHING`, login, server.HashPassword(password)); err != nil {
		return fmt.Errorf("could not initialize owner account")
	}
	return nil
}
