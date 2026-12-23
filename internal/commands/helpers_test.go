package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// request is what a mock server was sent.
type request struct {
	ID     int    `json:"id"`
	Server string // the last part of the URL
	Method string `json:"method"`
	Params struct {
		Name string `json:"name"`
		Args object `json:"arguments"`
	} `json:"params"`
}

// mockServer answers tool calls with the results that reply returns, or with an
// HTTP status if that is an int. It returns a Context that prints JSON to out.
func mockServer(t *testing.T, reply func(request) any) (ctx *Context, out *bytes.Buffer) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	chatRetryDelay = 0
	t.Cleanup(func() { chatRetryDelay = time.Second })
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		req.Server = strings.Trim(r.URL.Path, "/")
		response := object{"jsonrpc": "2.0", "id": req.ID, "result": object{}}
		if req.Method != "initialize" {
			mu.Lock()
			result := reply(req)
			mu.Unlock()
			if status, ok := result.(int); ok {
				http.Error(w, "failed", status)
				return
			}
			if err, ok := result.(*mcp.RPCError); ok {
				delete(response, "result")
				response["error"] = err
			} else {
				response["result"] = result
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("A365_WORKIQ_ENDPOINT", server.URL+"/WorkIQ/")
	out = &bytes.Buffer{}
	return &Context{
		Ctx:     t.Context(),
		Gateway: config.Gateway{ServersURL: server.URL},
		Tokens:  map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: staticToken("gateway"), config.WorkIQSignIn: staticToken("workiq")},
		Output:  &output.Formatter{Format: output.FormatJSON, Writer: out, Notes: out},
	}, out
}

// text is the result of a tool that answers with text.
func text(texts ...string) object {
	var content []any
	for _, text := range texts {
		content = append(content, object{"type": "text", "text": text})
	}
	return object{"content": content}
}

func staticToken(token string) mcp.TokenProvider {
	return func(context.Context) (string, error) { return token, nil }
}

func service(name string) config.Service {
	service, _ := config.LookupService(name)
	return service
}
