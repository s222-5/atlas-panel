// Package auth provides password hashing, TOTP, session management, and
// first-time setup for Atlas Panel. Pure Go stdlib — no external deps.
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
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// PBKDF2-HMAC-SHA256 (RFC 2898)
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

// VerifyPassword checks a password against a stored hash and salt.
// Uses constant-time comparison to prevent timing attacks.
func VerifyPassword(password, hash, salt string) bool {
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
