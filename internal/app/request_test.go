package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen", r.Method+" "+r.Header.Get("X-Token"))
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, "got %s", body)
	}))
	defer srv.Close()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close() // nothing listens there now
	m := withPlugins(t, configDir(t, fmt.Sprintf(`
fn configure(config: hang.Config) -> hang.Config {
	return hang.bindAll(config, [
		hang.Binding(hang.normal, "space r", "Post", fn(ctx) {
			[hang.Request("POST", %q, ["X-Token": "secret"], "hello", fn(later, res) {
				if res.status == 201 { [hang.Notify(res.body + " / " + res.headers["x-seen"])] } else { [hang.Notify("status")] }
			})]
		}),
		hang.Binding(hang.normal, "space x", "Fail", fn(ctx) {
			[hang.Request("GET", %q, [:], "", fn(later, res) {
				if res.status == 0 { [hang.Notify("failed: " + res.error)] } else { [hang.Notify("answered")] }
			})]
		}),
	])
}
`, srv.URL, closed.URL)), "text")
	if m.isError {
		t.Fatalf("config: %s", m.message)
	}
	d := drive(t, m)
	d.press("space r")
	d.until("the response", func() bool { return strings.HasPrefix(m.message, "got hello") || m.isError })
	if m.message != "got hello / POST secret" {
		t.Errorf("message %q", m.message)
	}
	d.press("space x")
	d.until("the failure", func() bool { return strings.HasPrefix(m.message, "failed: ") })
	if !strings.Contains(m.message, "refused") {
		t.Errorf("message %q", m.message)
	}
}
