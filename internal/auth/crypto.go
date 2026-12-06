// Package auth provides password hashing (argon2id, PBKDF2 legacy), TOTP,
// session management, and first-time setup for Atlas Panel.
// Only external dependency: golang.org/x/crypto (argon2).
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// ---------------------------------------------------------------------------
// PBKDF2-HMAC-SHA256 (RFC 2898) — legacy hashes from pre-argon2id releases.
// New hashes use argon2id (next section); VerifyPassword dispatches on the
// stored format and the login flow rehashes legacy hashes on success.
// ---------------------------------------------------------------------------

const (
	pbkdf2Iterations = 600_000
	pbkdf2KeyLen     = 32 // bytes
	saltLen          = 32 // bytes
)

// pbkdf2 derives a key from password and salt using HMAC-SHA256.
func pbkdf2(password, salt []byte, iter, keyLen int) []byte {
	numBlocks := (keyLen + sha256.Size - 1) / sha256.Size
	dk := make([]byte, 0, numBlocks*sha256.Size)

	for block := 1; block <= numBlocks; block++ {
		// U1 = PRF(password, salt || INT_32_BE(block))
		prf := hmac.New(sha256.New, password)
		prf.Write(salt)
		buf := make([]byte, 4)
		buf[0] = byte(block >> 24)
		buf[1] = byte(block >> 16)
		buf[2] = byte(block >> 8)
		buf[3] = byte(block)
		prf.Write(buf)
		u := prf.Sum(nil)

		result := make([]byte, len(u))
		copy(result, u)

		for i := 1; i < iter; i++ {
			prf = hmac.New(sha256.New, password)
			prf.Write(u)
			u = prf.Sum(nil)
			for j := range result {
				result[j] ^= u[j]
			}
		}
		dk = append(dk, result...)
	}
	return dk[:keyLen]
}

// HashPassword creates a PBKDF2-HMAC-SHA256 hash with a random salt.
// Returns base64-encoded hash and salt.
func HashPassword(password string) (hash, salt string, err error) {
	saltBytes := make([]byte, saltLen)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", "", fmt.Errorf("auth: generate salt: %w", err)
	}
	dk := pbkdf2([]byte(password), saltBytes, pbkdf2Iterations, pbkdf2KeyLen)
	return base64.StdEncoding.EncodeToString(dk),
		base64.StdEncoding.EncodeToString(saltBytes),
		nil
}

// VerifyPassword checks a password against a stored hash. argon2id PHC
// strings carry their own salt and parameters; anything else is treated as
// a legacy PBKDF2 hash verified against the stored salt. Both paths compare
// in constant time to prevent timing attacks.
func VerifyPassword(password, hash, salt string) bool {
	if IsArgon2id(hash) {
		return verifyArgon2id(password, hash)
	}
	saltBytes, err := base64.StdEncoding.DecodeString(salt)
	if err != nil {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(hash)
	if err != nil {
		return false
	}
	dk := pbkdf2([]byte(password), saltBytes, pbkdf2Iterations, pbkdf2KeyLen)
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

// ---------------------------------------------------------------------------
// Argon2id (RFC 9106) — primary KDF, PHC string encoding
// ---------------------------------------------------------------------------

const (
	argon2Time    uint32 = 3         // passes (t)
	argon2Memory  uint32 = 64 * 1024 // memory in KiB (m) = 64 MiB
	argon2Threads uint32 = 4         // parallelism (p)
	argon2KeyLen         = 32        // bytes
	argon2SaltLen        = 16        // bytes
)

// HashPasswordArgon2id derives an argon2id key for the password with a fresh
// random salt and encodes the result as a PHC string:
//
//	$argon2id$v=19$m=65536,t=3,p=4$<b64salt>$<b64hash>
//
// (base64 without padding). Salt and parameters travel inside the string, so
// the user record needs no separate salt field.
func HashPasswordArgon2id(password string) (string, error) {
	salt := make([]byte, argon2SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate salt: %w", err)
	}
	return encodeArgon2idPHC([]byte(password), salt, argon2Time, argon2Memory, argon2Threads), nil
}

// encodeArgon2idPHC computes the PHC encoding of an argon2id derivation.
func encodeArgon2idPHC(password, salt []byte, t, m, p uint32) string {
	dk := argon2.IDKey(password, salt, t, m, uint8(p), argon2KeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", m, t, p,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk))
}

// IsArgon2id reports whether the stored hash is an argon2id PHC string.
func IsArgon2id(hash string) bool {
	return strings.HasPrefix(hash, "$argon2id$")
}

// parseArgon2idPHC decodes a PHC string into its parameters and key material.
// It fails closed on any malformed field, unsupported version, or out-of-range
// parameter so a corrupt hash can never allocate unbounded memory or panic.
func parseArgon2idPHC(phc string) (salt, hash []byte, t, m, p uint32, ok bool) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return nil, nil, 0, 0, 0, false
	}
	fields := strings.Split(parts[3], ",")
	if len(fields) != 3 {
		return nil, nil, 0, 0, 0, false
	}
	names := [3]string{"m", "t", "p"}
	var vals [3]uint64
	for i, f := range fields {
		k, v, found := strings.Cut(f, "=")
		if !found || k != names[i] {
			return nil, nil, 0, 0, 0, false
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || n == 0 {
			return nil, nil, 0, 0, 0, false
		}
		vals[i] = n
	}
	// Spec minimum m >= 8*p; upper bound guards against a corrupt hash
	// causing a multi-terabyte allocation; p must fit uint8.
	if vals[0] < 8*vals[2] || vals[0] > 1<<26 || vals[2] > 255 {
		return nil, nil, 0, 0, 0, false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return nil, nil, 0, 0, 0, false
	}
	hash, err = base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(hash) == 0 {
		return nil, nil, 0, 0, 0, false
	}
	return salt, hash, uint32(vals[1]), uint32(vals[0]), uint32(vals[2]), true
}

// verifyArgon2id checks the password against an argon2id PHC string in
// constant time relative to the stored key length.
func verifyArgon2id(password, phc string) bool {
	salt, expected, t, m, p, ok := parseArgon2idPHC(phc)
	if !ok {
		return false
	}
	dk := argon2.IDKey([]byte(password), salt, t, m, uint8(p), uint32(len(expected)))
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

// NeedsRehash reports whether a stored hash should be upgraded to the current
// argon2id parameters. Legacy PBKDF2 hashes and older/weaker argon2id
// parameter sets both qualify; verification still succeeds for them, so the
// upgrade can happen transparently on the next successful login.
func NeedsRehash(hash string) bool {
	if !IsArgon2id(hash) {
		return true
	}
	_, expected, t, m, p, ok := parseArgon2idPHC(hash)
	return !ok || len(expected) != argon2KeyLen ||
		t != argon2Time || m != argon2Memory || p != argon2Threads
}

// ---------------------------------------------------------------------------
// TOTP (RFC 6238 / RFC 4226)
// ---------------------------------------------------------------------------

const (
	totpPeriod = 30 // seconds
	totpDigits = 6
	totpSkew   = 1 // ±1 step tolerance
)

// hotp computes an HOTP value per RFC 4226.
func hotp(secret []byte, counter uint64) string {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(buf)
	h := mac.Sum(nil)

	offset := h[len(h)-1] & 0x0f
	code := (uint32(h[offset]&0x7f) << 24) |
		(uint32(h[offset+1]) << 16) |
		(uint32(h[offset+2]) << 8) |
		uint32(h[offset+3])

	otp := code % 1_000_000
	return fmt.Sprintf("%06d", otp)
}

// totp computes a TOTP value for the given time.
func totp(secret []byte, t time.Time) string {
	counter := uint64(t.Unix()) / uint64(totpPeriod)
	return hotp(secret, counter)
}

// GenerateTOTPSecret creates a new random TOTP secret (base32 encoded).
func GenerateTOTPSecret() (string, error) {
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("auth: generate TOTP secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret), nil
}

// GenerateTOTPURI creates an otpauth:// URI for QR code generation.
func GenerateTOTPURI(secret, username, issuer string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		url.PathEscape(issuer),
		url.PathEscape(username),
		secret,
		url.QueryEscape(issuer),
	)
}

// ValidateTOTP checks a 6-digit code against the secret with ±1 step tolerance.
// Leading/trailing whitespace in the code (e.g. pasted input) is ignored.
func ValidateTOTP(secret, code string) bool {
	code = strings.TrimSpace(code)
	secretBytes, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(
		strings.ToUpper(strings.TrimSpace(secret)),
	)
	if err != nil {
		return false
	}
	now := time.Now()
	for i := -totpSkew; i <= totpSkew; i++ {
		t := now.Add(time.Duration(i*totpPeriod) * time.Second)
		if subtle.ConstantTimeCompare([]byte(totp(secretBytes, t)), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

// GenerateRecoveryCodes creates n random 8-character alphanumeric recovery codes.
func GenerateRecoveryCodes(count int) ([]string, error) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no I/O/0/1 confusion
	codes := make([]string, count)
	for i := range codes {
		code := make([]byte, 8)
		for j := range code {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
			if err != nil {
				return nil, fmt.Errorf("auth: generate recovery code: %w", err)
			}
			code[j] = charset[n.Int64()]
		}
		codes[i] = string(code)
	}
	return codes, nil
}

// ---------------------------------------------------------------------------
// Secure random token generation
// ---------------------------------------------------------------------------

// GenerateToken creates a cryptographically random hex-encoded token.
func GenerateToken(byteLen int) string {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		panic("auth: crypto/rand unavailable")
	}
	return hex.EncodeToString(b)
}

// RecoveryCodeDigest is the stored form of a one-time MFA recovery code.
func RecoveryCodeDigest(secret, code string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
}

// MatchRecoveryCode accepts previously issued plaintext codes until they are
// consumed or the user regenerates the set.
func MatchRecoveryCode(secret, candidate, stored string) bool {
	candidate = strings.ToUpper(strings.TrimSpace(candidate))
	if len(candidate) != 8 {
		return false
	}
	if strings.HasPrefix(stored, "hmac-sha256:") {
		candidate = RecoveryCodeDigest(secret, candidate)
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(stored)) == 1
}
