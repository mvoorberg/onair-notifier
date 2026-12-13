package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.3", "0.1.2", true},
		{"0.2.0", "0.1.9", true},
		{"1.0.0", "0.9.9", true},
		{"0.1.10", "0.1.9", true},
		{"v0.1.3", "0.1.2", true},
		{"0.1.2", "0.1.2", false},
		{"0.1.1", "0.1.2", false},
		{"0.1.3", "dev", false},
		{"0.1.3", "0.0.0-dev.abc1234", false},
		{"garbage", "0.1.2", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/download/latest" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"version":"0.2.0","files":{"` + Platform() + `":{"url":"https://x/api/download/` + Platform() + `"}}}`))
	}))
	defer srv.Close()
	ctx := context.Background()

	r, err := Check(ctx, srv.Client(), srv.URL, "0.1.2")
	if err != nil || r == nil || r.Version != "0.2.0" || r.URL != "https://x/api/download/"+Platform() {
		t.Fatalf("Check(0.1.2) = %+v, %v; want 0.2.0 with this computer's link", r, err)
	}
	if r, err := Check(ctx, srv.Client(), srv.URL, "0.2.0"); err != nil || r != nil {
		t.Errorf("Check(0.2.0) = %+v, %v; want nothing newer", r, err)
	}
	if r, err := Check(ctx, srv.Client(), srv.URL, "dev"); err != nil || r != nil {
		t.Errorf("Check(dev) = %+v, %v; dev builds should not ask", r, err)
	}
}
