package token

import (
	"testing"

	"github.com/zalando/go-keyring"
)

func TestRoundTrip(t *testing.T) {
	keyring.MockInit() // an in-memory keychain, so the test never touches the real one
	s := Store{Dir: t.TempDir()}
	const server = "http://localhost:4200"
	if tok, err := s.Get(server); tok != "" || err != nil {
		t.Fatalf("before Set: %q, %v", tok, err)
	}
	if err := s.Set(server, "abc"); err != nil {
		t.Fatal(err)
	}
	if tok, _ := s.Get(server); tok != "abc" {
		t.Fatalf("after Set: %q", tok)
	}
	if tok, _ := s.Get("https://other"); tok != "" {
		t.Fatalf("other server: %q", tok)
	}
	if err := s.Delete(server); err != nil {
		t.Fatal(err)
	}
	if tok, _ := s.Get(server); tok != "" {
		t.Fatalf("after Delete: %q", tok)
	}
}

func TestFileFallback(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	s := Store{Dir: t.TempDir()}
	if err := s.Set("http://x", "abc"); err != nil {
		t.Fatal(err)
	}
	if tok, _ := s.Get("http://x"); tok != "abc" {
		t.Fatalf("fallback: %q", tok)
	}
	if err := s.Delete("http://x"); err != nil && err != keyring.ErrUnsupportedPlatform {
		t.Fatal(err)
	}
	if tok, _ := s.Get("http://x"); tok != "" {
		t.Fatalf("after Delete: %q", tok)
	}
}
