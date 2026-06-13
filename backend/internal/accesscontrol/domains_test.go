package accesscontrol

import "testing"

func TestNormalizePattern(t *testing.T) {
	tests := map[string]string{
		"https://Example.COM/path": "example.com",
		"EXAMPLE.com.":             "example.com",
		"*.Example.com/path":       "*.example.com",
		"example.com:8443":         "example.com",
	}
	for raw, want := range tests {
		got, err := NormalizePattern(raw)
		if err != nil {
			t.Fatalf("NormalizePattern(%q) error = %v", raw, err)
		}
		if got != want {
			t.Fatalf("NormalizePattern(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMatchesPattern(t *testing.T) {
	if !MatchesPattern("cdn.example.com", "*.example.com") {
		t.Fatal("wildcard suffix should match subdomain")
	}
	if MatchesPattern("example.com", "*.example.com") {
		t.Fatal("wildcard suffix should not match the apex host")
	}
	if !MatchesPattern("example.com", "example.com") {
		t.Fatal("exact host should match")
	}
}

func TestHostFromRefererRejectsInvalid(t *testing.T) {
	if _, ok := HostFromReferer("not a url"); ok {
		t.Fatal("invalid referer was accepted")
	}
	host, ok := HostFromReferer("https://Example.com:8443/path")
	if !ok || host != "example.com" {
		t.Fatalf("HostFromReferer host=%q ok=%t", host, ok)
	}
}
