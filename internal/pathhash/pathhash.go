// Package pathhash holds the path hash bash's path_hash (bin/lib/build.sh) printed: six hex digits
// of POSIX cksum's CRC of a project's path. They tell two project dirs of one name apart, in the
// backlog conductor's agent name and in a project's herdr workspace labels. The binary's _path-hash
// entry runs it for bash's path_hash, and internal/drive's BacklogConductor runs it too. swarms'
// Python in bin/lib/agents.sh keeps a copy of its own until swarms runs in Go.
package pathhash

import "fmt"

// cksumPoly is POSIX cksum's CRC-32 polynomial, and cksumTop the CRC's top bit: cksum shifts each byte
// in from the top, so the polynomial is used as written, never bit-reversed as hash/crc32's is.
const (
	cksumPoly = 0x04C11DB7
	cksumTop  = 1 << 31
)

// hashMod is what path_hash took cksum's CRC modulo: 2^24, so six hex digits hold it.
const hashMod = 1 << 24

// PathHash is the hash path_hash printed for path: `printf '%s' <path> | cksum`'s first field (the
// CRC) modulo 2^24, as six lowercase hex digits with leading zeros, as `printf '%06x'` printed it.
// The path is taken as bytes, as cksum read them, so a path with UTF-8 bytes hashes as on disk, and
// it need not exist.
func PathHash(path string) string {
	return fmt.Sprintf("%06x", cksum(path)%hashMod)
}

// cksum is POSIX cksum's CRC of data: the bytes, then the length in bytes, least significant byte
// first and with no zero bytes past its top one (none for an empty input), then the complement.
func cksum(data string) uint32 {
	var crc uint32
	add := func(c byte) {
		crc ^= uint32(c) << 24
		for range 8 {
			if crc&cksumTop != 0 {
				crc = crc<<1 ^ cksumPoly
			} else {
				crc <<= 1
			}
		}
	}
	for i := range len(data) {
		add(data[i])
	}
	for n := len(data); n > 0; n >>= 8 {
		add(byte(n))
	}
	return ^crc
}
