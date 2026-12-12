package api

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/raydak-labs/travo/internal/auth"
)

// The daemon's http.Server sets ReadTimeout and WriteTimeout (invariants §4). These tests
// run a real http.Server over in-memory pipes inside synctest so server deadlines fire on
// virtual time and prove the two long requests set their own per-request deadlines: the
// dashboard stream outlives WriteTimeout, and an upload with a BodyReadTimeout (the
// firmware image) outlives ReadTimeout.
const tinyTimeout = 150 * time.Millisecond

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }

type pipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{ch: make(chan net.Conn), closed: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

func (l *pipeListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.ch <- server:
		return client, nil
	case <-l.closed:
		_ = client.Close()
		_ = server.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		_ = client.Close()
		_ = server.Close()
		return nil, ctx.Err()
	}
}

func startPipeServer(t *testing.T, srv *http.Server) (*http.Client, func()) {
	t.Helper()
	ln := newPipeListener()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	client := &http.Client{
		Transport: &http.Transport{DialContext: ln.DialContext},
	}
	stop := func() {
		client.CloseIdleConnections()
		_ = srv.Close()
		<-done
	}
	return client, stop
}

func TestDashboardStreamOutlivesServerWriteTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := auth.NewStore(zeroEntropy())
		clock := &fakeClock{t: time.Now()}
		token, _, err := store.Create(clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		s := &server{}
		s.Sessions, s.Clock = store, clock
		svc := newDashboardEventService(t.Context(), 8, nil)
		heartbeat := make(chan time.Time, 1)
		srv := &http.Server{
			WriteTimeout: tinyTimeout,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sub, err := svc.subscribe()
				if err != nil {
					return
				}
				defer sub.close()
				w.Header().Set("Content-Type", "text/event-stream")
				s.serveDashboardEvents(r.Context(), w, sub, authed{token: token}, heartbeat, time.Second)
			}),
		}
		client, stop := startPipeServer(t, srv)
		defer stop()

		resp, err := client.Get("http://pipe/")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		lines := bufio.NewReader(resp.Body)
		if line, err := lines.ReadString('\n'); err != nil || line != ": connected\n" {
			t.Fatalf("first line %q, %v", line, err)
		}
		time.Sleep(4 * tinyTimeout)
		heartbeat <- time.Now()
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				t.Fatalf("stream ended after the server write timeout: %v", err)
			}
			if line == ": heartbeat\n" {
				return
			}
		}
	})
}

func TestBodyReadTimeoutOutlivesServerReadTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mux := http.NewServeMux()
		a := humago.New(mux, huma.DefaultConfig("test", "1"))
		type upload struct {
			RawBody []byte `contentType:"application/octet-stream"`
		}
		type out struct{ Body struct{ Size int } }
		huma.Register(a, huma.Operation{OperationID: "up", Method: http.MethodPost, Path: "/up", BodyReadTimeout: time.Minute},
			func(_ context.Context, in *upload) (*out, error) {
				o := &out{}
				o.Body.Size = len(in.RawBody)
				return o, nil
			})
		srv := &http.Server{
			ReadTimeout: tinyTimeout,
			Handler:     mux,
		}
		client, stop := startPipeServer(t, srv)
		defer stop()

		body, w := io.Pipe()
		go func() {
			for range 4 { // trickle past the server ReadTimeout
				_, _ = w.Write([]byte("chunk"))
				time.Sleep(tinyTimeout)
			}
			_ = w.Close()
		}()
		resp, err := client.Post("http://pipe/up", "application/octet-stream", body)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		got, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(got), `"Size":20`) {
			t.Fatalf("%d %s", resp.StatusCode, got)
		}
	})
}
