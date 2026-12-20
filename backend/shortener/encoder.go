// Package shortener turns database IDs into short codes.
//
// Codes are derived from a unique, monotonically increasing ID rather than a
// hash of the URL, so two different URLs can never get the same code. To keep
// codes from being sequential (and trivially enumerable), the ID is first run
// through a keyed Feistel permutation over 40 bits: a bijection, so it is
// still collision-free, and reversible for anyone holding the key.
package shortener

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

	idBits   = 40
	halfBits = idBits / 2
	halfMask = 1<<halfBits - 1
	rounds   = 4

	// MaxID is the largest ID that can be encoded (~1.1 trillion).
	MaxID uint64 = 1<<idBits - 1
	// CodeLen is the fixed length of every generated code (62^7 > 2^40).
	CodeLen = 7
)

var ErrIDOutOfRange = errors.New("shortener: id out of range")

type Encoder struct {
	keys [rounds]uint32
}

// NewEncoder derives the round keys from secret.
func NewEncoder(secret string) *Encoder {
	sum := sha256.Sum256([]byte(secret))
	var e Encoder
	for i := range e.keys {
		e.keys[i] = binary.BigEndian.Uint32(sum[i*4:])
	}
	return &e
}

// Encode returns the CodeLen-character code for id. id must be in [0, MaxID].
func (e *Encoder) Encode(id uint64) (string, error) {
	if id > MaxID {
		return "", fmt.Errorf("%w: %d", ErrIDOutOfRange, id)
	}
	n := e.permute(id)
	var buf [CodeLen]byte
	for i := CodeLen - 1; i >= 0; i-- {
		buf[i] = alphabet[n%62]
		n /= 62
	}
	return string(buf[:]), nil
}

// Decode is the inverse of Encode.
func (e *Encoder) Decode(code string) (uint64, error) {
	if len(code) != CodeLen {
		return 0, fmt.Errorf("shortener: code must be %d characters", CodeLen)
	}
	var n uint64
	for i := 0; i < len(code); i++ {
		d := strings.IndexByte(alphabet, code[i])
		if d < 0 {
			return 0, fmt.Errorf("shortener: invalid character %q", code[i])
		}
		n = n*62 + uint64(d)
	}
	if n > MaxID {
		return 0, ErrIDOutOfRange
	}
	return e.unpermute(n), nil
}

func (e *Encoder) permute(x uint64) uint64 {
	l, r := uint32(x>>halfBits)&halfMask, uint32(x)&halfMask
	for i := 0; i < rounds; i++ {
		l, r = r, l^roundFn(r, e.keys[i])
	}
	return uint64(l)<<halfBits | uint64(r)
}

func (e *Encoder) unpermute(x uint64) uint64 {
	l, r := uint32(x>>halfBits)&halfMask, uint32(x)&halfMask
	for i := rounds - 1; i >= 0; i-- {
		l, r = r^roundFn(l, e.keys[i]), l
	}
	return uint64(l)<<halfBits | uint64(r)
}

// roundFn is a 32-bit integer mixer (murmur3 finalizer) truncated to a half.
func roundFn(x, k uint32) uint32 {
	h := x ^ k
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h & halfMask
}
