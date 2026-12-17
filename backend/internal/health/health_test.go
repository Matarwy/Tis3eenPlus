package health

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeServer starts a TCP server on a free local port and runs handle for each
// connection. It returns the server address.
func fakeServer(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				handle(conn)
			}()
		}
	}()
	return ln.Addr().String()
}

// closedAddr returns a local address where nothing is listening.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func withTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// silent accepts the connection, reads, and never answers.
func silent(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) }

func TestCheckRedis(t *testing.T) {
	reply := func(text string) string {
		return fakeServer(t, func(conn net.Conn) {
			buf := make([]byte, 64)
			n, _ := conn.Read(buf)
			if string(buf[:n]) != "*1\r\n$4\r\nPING\r\n" {
				return
			}
			_, _ = conn.Write([]byte(text))
		})
	}

	tests := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{"pong", reply("+PONG\r\n"), false},
		{"password required still means alive", reply("-NOAUTH Authentication required.\r\n"), false},
		{"unexpected reply", reply("HTTP/1.1 200 OK\r\n"), true},
		{"connection refused", closedAddr(t), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := withTimeout(time.Second)
			defer cancel()
			err := CheckRedis(ctx, tt.addr)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckPostgres(t *testing.T) {
	// reply starts a fake server that checks the 8-byte SSLRequest and answers with b.
	reply := func(b byte) string {
		return fakeServer(t, func(conn net.Conn) {
			buf := make([]byte, 8)
			if _, err := io.ReadFull(conn, buf); err != nil {
				return
			}
			want := []byte{0, 0, 0, 8, 0x04, 0xd2, 0x16, 0x2f}
			if string(buf) != string(want) {
				return
			}
			_, _ = conn.Write([]byte{b})
		})
	}
	dsn := func(addr string) string { return "postgres://u:secret@" + addr + "/db?sslmode=disable" }

	tests := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{"no ssl", dsn(reply('N')), false},
		{"ssl", dsn(reply('S')), false},
		{"not postgres", dsn(reply('X')), true},
		{"connection refused", dsn(closedAddr(t)), true},
		{"invalid dsn", "not a url \x7f", true},
		{"missing host", "postgres:///db", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := withTimeout(time.Second)
			defer cancel()
			err := CheckPostgres(ctx, tt.dsn)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckPostgresErrorDoesNotLeakPassword(t *testing.T) {
	ctx, cancel := withTimeout(time.Second)
	defer cancel()
	err := CheckPostgres(ctx, "postgres://u:topsecret@bad host/db")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("error leaks the password: %v", err)
	}
}

func TestCheckKafka(t *testing.T) {
	ctx, cancel := withTimeout(time.Second)
	defer cancel()

	if err := CheckKafka(ctx, fakeServer(t, silent)); err != nil {
		t.Fatalf("listening broker: %v", err)
	}
	if err := CheckKafka(ctx, closedAddr(t)); err == nil {
		t.Fatal("expected an error for a closed port")
	}
}

func TestChecksGiveUpAtTheDeadline(t *testing.T) {
	addr := fakeServer(t, silent) // accepts, never answers

	for name, check := range map[string]func(context.Context) error{
		"redis":    func(ctx context.Context) error { return CheckRedis(ctx, addr) },
		"postgres": func(ctx context.Context) error { return CheckPostgres(ctx, "postgres://u:p@"+addr+"/db") },
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := withTimeout(200 * time.Millisecond)
			defer cancel()

			start := time.Now()
			err := check(ctx)
			if err == nil {
				t.Fatal("expected a timeout error")
			}
			if elapsed := time.Since(start); elapsed > time.Second {
				t.Fatalf("took %v, want about 200ms", elapsed)
			}
		})
	}
}

func TestRun(t *testing.T) {
	ok := func(name string) Checker {
		return Checker{Name: name, Check: func(context.Context) error { return nil }}
	}
	fail := func(name string) Checker {
		return Checker{Name: name, Check: func(context.Context) error { return errors.New("down") }}
	}

	t.Run("results keep the checker order", func(t *testing.T) {
		ctx, cancel := withTimeout(time.Second)
		defer cancel()
		got := Run(ctx, []Checker{ok("a"), fail("b"), ok("c")})
		if len(got) != 3 || got[0].Name != "a" || got[1].Name != "b" || got[2].Name != "c" {
			t.Fatalf("unexpected results: %+v", got)
		}
		if got[0].Err != nil || got[1].Err == nil || got[2].Err != nil {
			t.Fatalf("unexpected errors: %+v", got)
		}
	})

	t.Run("no checkers", func(t *testing.T) {
		ctx, cancel := withTimeout(time.Second)
		defer cancel()
		if got := Run(ctx, nil); len(got) != 0 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("checks run at the same time", func(t *testing.T) {
		sleepy := func(name string) Checker {
			return Checker{Name: name, Check: func(context.Context) error {
				time.Sleep(200 * time.Millisecond)
				return nil
			}}
		}
		ctx, cancel := withTimeout(2 * time.Second)
		defer cancel()

		start := time.Now()
		Run(ctx, []Checker{sleepy("a"), sleepy("b"), sleepy("c")})
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("took %v: checks look sequential (3 x 200ms)", elapsed)
		}
	})

	t.Run("a check that ignores the deadline is reported as failed", func(t *testing.T) {
		stuck := make(chan struct{})
		t.Cleanup(func() { close(stuck) })
		hang := Checker{Name: "hang", Check: func(context.Context) error { <-stuck; return nil }}

		ctx, cancel := withTimeout(100 * time.Millisecond)
		defer cancel()

		start := time.Now()
		got := Run(ctx, []Checker{ok("fine"), hang})
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("Run took %v, want about 100ms", elapsed)
		}
		if got[0].Err != nil {
			t.Fatalf("fine check failed: %v", got[0].Err)
		}
		if got[1].Err == nil {
			t.Fatal("hanging check should be reported as failed")
		}
	})
}
