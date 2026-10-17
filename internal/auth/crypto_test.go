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
// Argon2id (RFC 9106) — PHC format
// ---------------------------------------------------------------------------

// Official known-answer vectors from the argon2 reference implementation
// (P-H-C/phc-winner-argon2, src/test.c: argon2_hash without secret/ad —
// exactly what x/crypto/argon2.IDKey computes).
func TestArgon2idKnownAnswer(t *testing.T) {
	tests := []struct {
		name          string
		phc, password string
		salt          string
		t, m, p       uint32
	}{
		{
			name:     "m=65536,t=2,p=1",
			phc:      "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc",
			password: "password", salt: "somesalt",
			t: 2, m: 65536, p: 1,
		},
		{
			name:     "m=256,t=2,p=2",
			phc:      "$argon2id$v=19$m=256,t=2,p=2$c29tZXNhbHQ$bQk8UB/VmZZF4Oo79iDXuL5/0ttZwg2f/5U52iv1cDc",
			password: "password", salt: "somesalt",
			t: 2, m: 256, p: 2,
		},
		{
			name:     "differentpassword",
			phc:      "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$C4TWUs9rDEvq7w3+J4umqA32aWKB1+DSiRuBfYxFj94",
			password: "differentpassword", salt: "somesalt",
			t: 2, m: 65536, p: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Byte-exact recomputation pins the encoder to the reference.
			if got := encodeArgon2idPHC([]byte(tc.password), []byte(tc.salt), tc.t, tc.m, tc.p); got != tc.phc {
				t.Fatalf("encode = %q\nwant   %q", got, tc.phc)
			}
			if !VerifyPassword(tc.password, tc.phc, "") {
				t.Fatal("reference vector rejected")
			}
			if VerifyPassword("wrong-password", tc.phc, "") {
				t.Fatal("wrong password accepted")
			}
		})
	}
}

func TestArgon2idRoundtrip(t *testing.T) {
	h1, err := HashPasswordArgon2id("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPasswordArgon2id: %v", err)
	}
	if !IsArgon2id(h1) || !strings.HasPrefix(h1, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("unexpected PHC encoding: %q", h1)
	}
	if !VerifyPassword("correct horse battery staple", h1, "") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("wrong password", h1, "") {
		t.Fatal("wrong password accepted")
	}
	// A separate (even valid) salt must not matter for PHC verification.
	if !VerifyPassword("correct horse battery staple", h1, "c2FsdA") {
		t.Fatal("PHC verification depended on the legacy salt field")
	}
	if NeedsRehash(h1) {
		t.Fatal("freshly minted hash flagged for rehash")
	}

	h2, err := HashPasswordArgon2id("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPasswordArgon2id: %v", err)
	}
	if h1 == h2 {
		t.Fatal("two hashes are identical despite fresh salts")
	}
}

func TestNeedsRehash(t *testing.T) {
	legacy, salt, err := HashPassword("legacy-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !NeedsRehash(legacy) {
		t.Fatal("legacy PBKDF2 hash not flagged for rehash")
	}
	// Legacy hashes keep verifying so the upgrade can happen on login.
	if !VerifyPassword("legacy-password", legacy, salt) {
		t.Fatal("legacy hash no longer verifies")
	}

	// Older argon2id parameters (from the reference vectors) are flagged.
	weaker := "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	if !NeedsRehash(weaker) {
		t.Fatal("weaker argon2id parameters not flagged")
	}
	if !VerifyPassword("password", weaker, "") {
		t.Fatal("weaker-but-valid hash rejected")
	}

	for _, malformed := range []string{
		"",
		"$argon2id$",
		"$argon2i$m=65536,t=3,p=4$c29tZXNhbHQ$hash",                // unsupported variant
		"$argon2id$v=16$m=65536,t=3,p=4$c29tZXNhbHQ$hash",          // unsupported version
		"$argon2id$v=19$m=65536,t=3,p=4$c29tZXNhbHQ$",              // empty hash
		"$argon2id$v=19$m=0,t=3,p=4$c29tZXNhbHQ$aGFzaA",            // zero memory
		"$argon2id$v=19$m=999999999999,t=3,p=4$c29tZXNhbHQ$aGFzaA", // overflow
	} {
		if VerifyPassword("x", malformed, "c2FsdA") {
			t.Errorf("malformed hash accepted: %q", malformed)
		}
		if !NeedsRehash(malformed) {
			t.Errorf("malformed hash not flagged: %q", malformed)
		}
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
