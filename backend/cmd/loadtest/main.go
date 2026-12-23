package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const count = 1000

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	const base = "http://127.0.0.1:18080/api"
	dsn := os.Getenv("DATABASE_URL")
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil || cfg.ConnConfig.Database != "gers_awards_loadtest" {
		return fmt.Errorf("load test requires isolated gers_awards_loadtest database and API on loopback port 18080")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	var existing int
	if err = db.QueryRow(ctx, "SELECT (SELECT count(*) FROM participants)+(SELECT count(*) FROM works)").Scan(&existing); err != nil {
		return err
	}
	if existing != 0 {
		return fmt.Errorf("the load-test database must start empty")
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i := 0; i < count; i++ {
		name := guestName(i)
		if _, err = tx.Exec(ctx, `INSERT INTO participants(display_name,login_name,table_number) VALUES($1,$2,7)`, name, strings.ToLower(name)); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO works(id,title,authors) VALUES('load-a','Дело A','Статистика'),('load-b','Дело B','Статистика')`); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}

	target, _ := url.Parse(base)
	transport := &http.Transport{MaxIdleConns: count, MaxIdleConnsPerHost: count, MaxConnsPerHost: count}
	defer transport.CloseIdleConnections()
	var wg sync.WaitGroup
	start := make(chan struct{})
	type outcome struct {
		took time.Duration
		err  error
	}
	out := make(chan outcome, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Transport: transport, Jar: jar, Timeout: 15 * time.Second}
			<-start
			now := time.Now()
			err := do(client, http.MethodGet, base+"/contest", nil, 200)
			if err == nil {
				err = do(client, http.MethodPost, base+"/guest/login", map[string]string{"name": guestName(i), "table": "07"}, 200)
			}
			if err == nil && len(jar.Cookies(target)) != 1 {
				err = fmt.Errorf("missing session cookie")
			}
			if err == nil {
				err = do(client, http.MethodPut, base+"/guest/vote", map[string]string{"film": "load-a"}, 200)
			}
			if err == nil {
				err = do(client, http.MethodPut, base+"/guest/vote", map[string]string{"film": "load-b"}, 200)
			}
			out <- outcome{time.Since(now), err}
		}(i)
	}
	begin := time.Now()
	close(start)
	wg.Wait()
	close(out)
	var times []time.Duration
	var firstErr error
	failed := 0
	for result := range out {
		times = append(times, result.took)
		if result.err != nil {
			failed++
			if firstErr == nil {
				firstErr = result.err
			}
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	var votes int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM votes WHERE work_id='load-b'`).Scan(&votes); err != nil {
		return err
	}
	fmt.Printf("Concurrent visitors: %d; failed flows: %d; final votes: %d; wall: %s; p95 (4 requests): %s\n", count, failed, votes, time.Since(begin).Round(time.Millisecond), times[949].Round(time.Millisecond))
	if failed > 0 || votes != count {
		return fmt.Errorf("load verification failed: %v", firstErr)
	}
	return nil
}

func guestName(number int) string {
	suffix := []byte{'A', 'A', 'A'}
	for i := len(suffix) - 1; i >= 0; i-- {
		suffix[i] += byte(number % 26)
		number /= 26
	}
	return "Participant Guest" + string(suffix)
}

func do(client *http.Client, method, address string, body any, status int) error {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	request, err := http.NewRequest(method, address, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != status {
		return fmt.Errorf("%s %s: %d", method, request.URL.Path, response.StatusCode)
	}
	return nil
}
