// Package health checks that the services the API depends on are reachable.
package health

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/config"
)

// Checker is one dependency check. Check should return quickly once ctx ends.
type Checker struct {
	Name  string
	Check func(ctx context.Context) error
}

// Result is the outcome of one Checker. Err is nil when the dependency is healthy.
type Result struct {
	Name string
	Err  error
}

// FromConfig builds the checks for PostgreSQL, Redis and Kafka from the app config.
func FromConfig(cfg config.Config) []Checker {
	return []Checker{
		{Name: "postgres", Check: func(ctx context.Context) error { return CheckPostgres(ctx, cfg.PostgresDSN) }},
		{Name: "redis", Check: func(ctx context.Context) error { return CheckRedis(ctx, cfg.RedisAddr) }},
		{Name: "kafka", Check: func(ctx context.Context) error { return CheckKafka(ctx, cfg.KafkaBroker) }},
	}
}

// Run executes all checkers at the same time, so the total time is the slowest
// check, not the sum. It always returns once ctx ends: a check that is still
// running at that point is reported as failed.
func Run(ctx context.Context, checkers []Checker) []Result {
	type indexed struct {
		i int
		r Result
	}

	finished := make(chan indexed, len(checkers)) // buffered: goroutines never block
	for i, c := range checkers {
		go func() {
			finished <- indexed{i, Result{Name: c.Name, Err: c.Check(ctx)}}
		}()
	}

	results := make([]Result, len(checkers))
	for i, c := range checkers {
		results[i] = Result{Name: c.Name, Err: errors.New("check timed out")}
	}
	for range checkers {
		select {
		case f := <-finished:
			results[f.i] = f.r
		case <-ctx.Done():
			return results
		}
	}
	return results
}

// dial opens a TCP connection. Reads and writes on it give up at the ctx deadline.
func dial(ctx context.Context, addr string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

// CheckKafka verifies that the broker accepts TCP connections.
func CheckKafka(ctx context.Context, broker string) error {
	conn, err := dial(ctx, broker)
	if err != nil {
		return err
	}
	return conn.Close()
}

// CheckRedis sends PING and expects PONG. A NOAUTH reply (password required)
// also proves the server is alive.
func CheckRedis(ctx context.Context, addr string) error {
	conn, err := dial(ctx, addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
		return err
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.HasPrefix(reply, "+PONG") || strings.HasPrefix(reply, "-NOAUTH") {
		return nil
	}
	return fmt.Errorf("unexpected redis reply %q", reply)
}

// CheckPostgres sends the PostgreSQL SSLRequest handshake and expects 'S' or 'N'.
// It proves a PostgreSQL server is answering, but it does not log in, so wrong
// credentials or a missing database are not detected.
func CheckPostgres(ctx context.Context, dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() == "" {
		// Do not include err: it contains the DSN, and the DSN contains the password.
		return errors.New("invalid POSTGRES_DSN")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}

	conn, err := dial(ctx, net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return err
	}
	defer conn.Close()

	request := make([]byte, 8)
	binary.BigEndian.PutUint32(request[0:4], 8)        // message length
	binary.BigEndian.PutUint32(request[4:8], 80877103) // SSLRequest code
	if _, err := conn.Write(request); err != nil {
		return err
	}

	answer := make([]byte, 1)
	if _, err := conn.Read(answer); err != nil {
		return err
	}
	if answer[0] != 'S' && answer[0] != 'N' {
		return fmt.Errorf("unexpected postgres reply %q", answer[0])
	}
	return nil
}
