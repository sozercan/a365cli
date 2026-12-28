package mcp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

func tlsClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	server.StartTLS()
	t.Cleanup(server.Close)
	client := NewClient(server.URL, func(context.Context) (string, error) { return "token", nil }, 0)
	// Trust the test certificate without copying the server client's ALPN settings.
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{RootCAs: roots}
	t.Cleanup(client.http.CloseIdleConnections)
	return client
}

func TestHTTPSConnectionReuse(t *testing.T) {
	for _, tc := range []struct {
		name      string
		proto     int
		held, sse bool
	}{
		{"fallback", 1, false, false},
		{"json", 2, false, false},
		{"held-json", 2, true, false},
		{"held-sse", 2, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.ProtoMajor != tc.proto {
					t.Errorf("negotiated %s, want HTTP/%d", r.Proto, tc.proto)
				}
				var req jsonRPCRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if tc.sse {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: ")
				}
				fmt.Fprintf(w, "{\"id\":%d,\"result\":{}}\n\n", req.ID)
				_ = http.NewResponseController(w).Flush()
				if tc.held {
					select {
					case <-r.Context().Done():
					case <-ctx.Done():
					}
				}
			}))
			var connections atomic.Int32
			server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
				if state == http.StateNew {
					connections.Add(1)
				}
			}
			server.EnableHTTP2 = tc.proto == 2
			client := tlsClient(t, server)
			for range 3 {
				if _, err := client.CallTool(ctx, "example", nil); err != nil {
					t.Fatal(err)
				}
			}
			if got := connections.Load(); got != 1 {
				t.Errorf("opened %d connections, want 1", got)
			}
		})
	}
}

// Use separate reads for the result and the tail to detect a drain without
// racing a wall-clock deadline.
type jsonTransport struct {
	proto int
	tail  *strings.Reader
}

func (tr jsonTransport) RoundTrip(*http.Request) (*http.Response, error) {
	body := io.MultiReader(strings.NewReader(`{"id":1,"result":{}}`), tr.tail)
	return &http.Response{StatusCode: http.StatusOK, ProtoMajor: tr.proto, Body: io.NopCloser(body)}, nil
}

func TestJSONDrain(t *testing.T) {
	for proto, want := range map[int]int{1: 0, 2: 1} {
		client := NewClient("https://example.com", func(context.Context) (string, error) { return "token", nil }, 0)
		tail := strings.NewReader(" ")
		client.http.Transport = jsonTransport{proto, tail}
		if _, err := client.ListTools(t.Context()); err != nil {
			t.Fatal(err)
		}
		if tail.Len() != want {
			t.Errorf("HTTP/%d: %d bytes left after result, want %d", proto, tail.Len(), want)
		}
	}
}

// A peer may reset a stream after reading the entire tool call. Check below
// the MCP retry loop: Go 1.26's transport retries PROTOCOL_ERROR itself.
func TestHTTP2ToolCallNotReplayed(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewUnstartedServer(nil)
	server.EnableHTTP2 = true
	reset := func(_ *http.Server, conn *tls.Conn, _ http.Handler) {
		defer conn.Close()
		if _, err := io.CopyN(io.Discard, conn, int64(len(http2.ClientPreface))); err != nil {
			t.Error(err)
			return
		}
		framer := http2.NewFramer(conn, conn)
		if err := framer.WriteSettings(); err != nil {
			t.Error(err)
			return
		}
		for {
			frame, err := framer.ReadFrame()
			if err != nil {
				return
			}
			switch f := frame.(type) {
			case *http2.SettingsFrame:
				if !f.IsAck() {
					framer.WriteSettingsAck()
				}
			case *http2.DataFrame:
				if f.StreamEnded() {
					if calls.Add(1) > 1 {
						return
					}
					if err := framer.WriteRSTStream(f.StreamID, http2.ErrCodeProtocol); err != nil {
						t.Error(err)
						return
					}
				}
			}
		}
	}
	server.Config.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){"h2": reset}
	client := tlsClient(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := client.CallTool(ctx, "example", nil)
	if err == nil || ctx.Err() != nil || calls.Load() != 1 {
		t.Fatalf("got %d tool calls and %v, want one failed call", calls.Load(), err)
	}
}
