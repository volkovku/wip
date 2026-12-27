// Package password manages the dashboard verifier in the owner's configuration.
package password

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	MaxBytes   = 4096
	prefix     = "$argon2id$v=19$m=19456,t=2,p=1$"
	recordSize = len(prefix) + 22 + 1 + 43
)

var invalidRecord = errors.New("invalid verifier. Run wip password-set to replace it")

type Verifier struct {
	salt [16]byte
	hash [32]byte
}

func Set(value []byte) error {
	if len(value) > MaxBytes || !utf8.Valid(value) || len(bytes.TrimSpace(value)) == 0 || bytes.IndexFunc(value, unicode.IsControl) >= 0 {
		return errors.New("expected 1–4096 bytes of nonblank UTF-8 without controls")
	}
	var v Verifier
	rand.Read(v.salt[:])
	copy(v.hash[:], v.derive(value))
	encode := base64.RawStdEncoding.EncodeToString
	return save(prefix + encode(v.salt[:]) + "$" + encode(v.hash[:]))
}

func parse(record string) (*Verifier, error) {
	if len(record) != recordSize || !strings.HasPrefix(record, prefix) {
		return nil, invalidRecord
	}
	salt, hash, _ := strings.Cut(record[len(prefix):], "$")
	var v Verifier
	if !decode(v.salt[:], salt) || !decode(v.hash[:], hash) {
		return nil, invalidRecord
	}
	return &v, nil
}

func decode(dst []byte, text string) bool {
	data, err := base64.RawStdEncoding.Strict().DecodeString(text)
	if err != nil || len(data) != len(dst) || base64.RawStdEncoding.EncodeToString(data) != text {
		return false
	}
	copy(dst, data)
	return true
}

func (v *Verifier) derive(value []byte) []byte {
	return argon2.IDKey(value, v.salt[:], 2, 19456, 1, 32)
}

func (v *Verifier) Matches(value string) bool {
	return len(value) <= MaxBytes && subtle.ConstantTimeCompare(v.derive([]byte(value)), v.hash[:]) == 1
}
