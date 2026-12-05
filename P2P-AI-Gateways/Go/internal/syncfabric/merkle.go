package syncfabric

// merkle.go — bucketed Merkle digests for anti-entropy (brainstorm/07 L1). Two replicas compare one root hash; if it
// differs they compare 256 bucket hashes and exchange only the keys of differing buckets, so the bytes moved grow
// with the number of differences, not the size of the inventory.

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
)

// Buckets is the fan-out of the digest (keys are bucketed by the first byte of SHA-256(key)).
const Buckets = 256

// Digest summarises a key -> value-hash map.
type Digest struct {
	Root    [32]byte
	Buckets [Buckets][32]byte
}

// BucketOf returns the bucket a key falls in.
func BucketOf(key string) int { h := sha256.Sum256([]byte(key)); return int(h[0]) }

// DigestOf computes the digest of entries (key -> SHA-256 of the entry's canonical value). Keys are hashed in sorted
// order with length prefixes, so equal maps always give equal digests and no two different maps share an encoding.
func DigestOf(entries map[string][32]byte) Digest {
	per := make([][]string, Buckets)
	for k := range entries {
		b := BucketOf(k)
		per[b] = append(per[b], k)
	}
	var d Digest
	root := sha256.New()
	for b := 0; b < Buckets; b++ {
		keys := per[b]
		sort.Strings(keys)
		h := sha256.New()
		var n [8]byte
		for _, k := range keys {
			binary.BigEndian.PutUint64(n[:], uint64(len(k)))
			h.Write(n[:])
			h.Write([]byte(k))
			v := entries[k]
			h.Write(v[:])
		}
		copy(d.Buckets[b][:], h.Sum(nil))
		root.Write(d.Buckets[b][:])
	}
	copy(d.Root[:], root.Sum(nil))
	return d
}

// Diff returns the buckets whose hashes differ (empty when the roots match).
func (d Digest) Diff(o Digest) []int {
	if d.Root == o.Root {
		return nil
	}
	var out []int
	for b := 0; b < Buckets; b++ {
		if d.Buckets[b] != o.Buckets[b] {
			out = append(out, b)
		}
	}
	return out
}
