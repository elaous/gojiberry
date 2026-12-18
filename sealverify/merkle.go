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
	level := append([][32]byte(nil), leaves...)
	for len(level) > 1 {
		next := level[:0]
		for i := 0; i < len(level); i += 2 {
			if i+1 == len(level) {
				next = append(next, level[i])
				continue
			}
			var node [65]byte
			node[0] = 1
			copy(node[1:], level[i][:])
			copy(node[33:], level[i+1][:])
			next = append(next, sha256.Sum256(node[:]))
		}
		level = next
	}
	return level[0], nil
}
