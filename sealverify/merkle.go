package sealverify

import (
	"crypto/sha256"
	"errors"
)

func MerkleLeaf(chunk []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte{0})
	h.Write(chunk)
	var leaf [32]byte
	h.Sum(leaf[:0])
	return leaf
}

// MerkleRoot promotes an unpaired node unchanged.
func MerkleRoot(leaves [][32]byte) ([32]byte, error) {
	if len(leaves) == 0 {
		return [32]byte{}, errors.New("merkle: no leaves")
	}
	return reduce(append([][32]byte(nil), leaves...)), nil
}

// merkleRootOfBytes reads leaves from a flat buffer, copying only the first level.
func merkleRootOfBytes(flat []byte) ([32]byte, error) {
	n := len(flat) / 32
	if n == 0 || len(flat)%32 != 0 {
		return [32]byte{}, errors.New("merkle: leaf bytes are not a multiple of 32")
	}
	if n == 1 {
		var leaf [32]byte
		copy(leaf[:], flat)
		return leaf, nil
	}
	level := make([][32]byte, (n+1)/2)
	for i := 0; i < n; i += 2 {
		if i+1 == n {
			copy(level[i/2][:], flat[i*32:])
			continue
		}
		level[i/2] = hashNode(flat[i*32:i*32+32], flat[i*32+32:i*32+64])
	}
	return reduce(level), nil
}

func hashNode(left, right []byte) [32]byte {
	var node [65]byte
	node[0] = 1
	copy(node[1:], left)
	copy(node[33:], right)
	return sha256.Sum256(node[:])
}

func reduce(level [][32]byte) [32]byte {
	for len(level) > 1 {
		next := level[:0]
		for i := 0; i < len(level); i += 2 {
			if i+1 == len(level) {
				next = append(next, level[i])
				continue
			}
			next = append(next, hashNode(level[i][:], level[i+1][:]))
		}
		level = next
	}
	return level[0]
}
