package planner

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// pbkdf2SHA256 is a stdlib-only PBKDF2-HMAC-SHA256.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hLen := prf.Size()
	blocks := (keyLen + hLen - 1) / hLen
	var out []byte
	buf := make([]byte, 4)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf, uint32(b))
		prf.Write(buf)
		u := prf.Sum(nil)
		t := append([]byte{}, u...)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

const pbkdf2Iterations = 260000
const saltChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// HashPassword returns a werkzeug-compatible "pbkdf2:sha256:260000$salt$hex" string.
func HashPassword(pw string) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = saltChars[int(raw[i])%len(saltChars)]
	}
	h := pbkdf2SHA256([]byte(pw), salt, pbkdf2Iterations, 32)
	return fmt.Sprintf("pbkdf2:sha256:%d$%s$%s", pbkdf2Iterations, salt, hex.EncodeToString(h))
}

// CheckPassword verifies pw against a werkzeug pbkdf2:sha256 hash.
func CheckPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 3 {
		return false
	}
	meta := strings.Split(parts[0], ":")
	if len(meta) != 3 || meta[0] != "pbkdf2" || meta[1] != "sha256" {
		return false
	}
	iter, err := strconv.Atoi(meta[2])
	if err != nil || iter < 1 {
		return false
	}
	want, err := hex.DecodeString(parts[2])
	if err != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(pw), []byte(parts[1]), iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}
