package auth

import (
	"encoding/base32"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// PBKDF2 password hashing
// ---------------------------------------------------------------------------

func TestPasswordHashRoundtrip(t *testing.T) {
	hash, salt, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "" || salt == "" {
		t.Fatal("HashPassword returned empty hash or salt")
	}
	if !VerifyPassword("correct horse battery staple", hash, salt) {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("wrong password", hash, salt) {
		t.Fatal("wrong password accepted")
	}
	// Invalid base64 inputs fail closed without hashing.
	if VerifyPassword("x", hash, "!!!not-base64!!!") {
		t.Fatal("invalid salt accepted")
	}
	if VerifyPassword("x", "!!!not-base64!!!", salt) {
		t.Fatal("invalid hash accepted")
	}
}

func TestHashPasswordUniqueSalt(t *testing.T) {
	h1, s1, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	h2, s2, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if s1 == s2 {
		t.Fatal("two hashes share the same salt")
	}
	if h1 == h2 {
		t.Fatal("two hashes are identical despite different salts")
	}
}

// ---------------------------------------------------------------------------
// TOTP (RFC 6238)
// ---------------------------------------------------------------------------

func decodeSecret(t *testing.T, secret string) []byte {
	t.Helper()
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(
		strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		t.Fatalf("decode TOTP secret: %v", err)
	}
	return b
}

func TestGenerateAndValidateTOTP(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if secret == "" {
		t.Fatal("empty TOTP secret")
	}

	code := totp(decodeSecret(t, secret), time.Now())
	if len(code) != 6 {
		t.Fatalf("code length = %d, want 6", len(code))
	}
	if !ValidateTOTP(secret, code) {
		t.Fatal("current code rejected")
	}
	// Case-insensitive and whitespace-tolerant input.
	if !ValidateTOTP(strings.ToLower(secret), "  "+code+"  ") {
		t.Fatal("code with whitespace/lowercase secret rejected")
	}
}

func TestValidateTOTPRejectsInvalidCodes(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	secretBytes := decodeSecret(t, secret)

	// A code from a far-away counter is outside the ±1 step window.
	farCode := hotp(secretBytes, uint64(time.Now().Unix())/30+10)
	if ValidateTOTP(secret, farCode) {
		t.Fatal("far-away code accepted")
	}
	if ValidateTOTP(secret, "12345") {
		t.Fatal("wrong-length code accepted")
	}
	if ValidateTOTP("!!!not-base32!!!", "123456") {
		t.Fatal("invalid secret accepted")
	}
}

func TestGenerateTOTPURI(t *testing.T) {
	uri := GenerateTOTPURI("SECRET123", "admin", "Atlas Panel")
	want := "otpauth://totp/Atlas%20Panel:admin?secret=SECRET123&issuer=Atlas+Panel&algorithm=SHA1&digits=6&period=30"
	if uri != want {
		t.Fatalf("URI = %q\nwant %q", uri, want)
	}
}

// ---------------------------------------------------------------------------
// Recovery codes & tokens
// ---------------------------------------------------------------------------

func TestGenerateRecoveryCodes(t *testing.T) {
	codes, err := GenerateRecoveryCodes(10)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	if len(codes) != 10 {
		t.Fatalf("got %d codes, want 10", len(codes))
	}
	seen := make(map[string]bool, len(codes))
	for _, c := range codes {
		if len(c) != 8 {
			t.Fatalf("code %q length = %d, want 8", c, len(c))
		}
		for _, r := range c {
			if !((r >= 'A' && r <= 'Z') || (r >= '2' && r <= '9')) {
				t.Fatalf("code %q contains ambiguous char %q", c, r)
			}
		}
		if seen[c] {
			t.Fatalf("duplicate code %q", c)
		}
		seen[c] = true
	}
}

func TestGenerateToken(t *testing.T) {
	a := GenerateToken(32)
	b := GenerateToken(32)
	if len(a) != 64 {
		t.Fatalf("token length = %d, want 64", len(a))
	}
	if _, err := hex.DecodeString(a); err != nil {
		t.Fatalf("token is not hex: %v", err)
	}
	if a == b {
		t.Fatal("two tokens are identical")
	}
}
