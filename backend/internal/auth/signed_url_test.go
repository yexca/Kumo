package auth

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestSignedImageURLVerifiesAndExpires(t *testing.T) {
	svc := NewService(&sql.DB{}, "http://localhost:7651", "test-secret")
	expires := time.Now().UTC().Add(time.Hour)

	signed, err := svc.SignedImageURL("img-1", expires)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(signed, "/i/img-1?") {
		t.Fatalf("unexpected signed URL: %s", signed)
	}

	expiresRaw := signed[strings.Index(signed, "expires=")+len("expires="):]
	if cut := strings.IndexByte(expiresRaw, '&'); cut >= 0 {
		expiresRaw = expiresRaw[:cut]
	}
	sig := signed[strings.Index(signed, "sig=")+len("sig="):]
	if cut := strings.IndexByte(sig, '&'); cut >= 0 {
		sig = sig[:cut]
	}
	if !svc.VerifySignedImageURL("img-1", expiresRaw, sig, time.Now().UTC()) {
		t.Fatal("signed URL did not verify")
	}
	if svc.VerifySignedImageURL("img-2", expiresRaw, sig, time.Now().UTC()) {
		t.Fatal("signature verified for a different image")
	}
	if svc.VerifySignedImageURL("img-1", expiresRaw, sig, expires.Add(time.Second)) {
		t.Fatal("expired signature verified")
	}
}

func TestSignedImageURLRejectsTooLongDuration(t *testing.T) {
	svc := NewService(&sql.DB{}, "http://localhost:7651", "test-secret")
	if _, err := svc.SignedImageURL("img-1", time.Now().UTC().Add(MaxSignedURLDuration+time.Minute)); err == nil {
		t.Fatal("expected too-long duration to fail")
	}
}
