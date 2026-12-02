/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package passwd hashes and verifies user passwords.
//
// The upstream implementation uses bcryptjs with a cost factor of eight
// (packages/backend/src/core/SignupService.ts). bcryptjs emits the standard
// `$2a$` modular crypt format, which golang.org/x/crypto/bcrypt reads and
// writes unchanged, so hashes stay interchangeable between the two
// implementations.
//
// The cost factor of this port is twelve rather than the eight of the upstream
// backend, and the hashes of the accounts that were made with the eight are
// rehashed the next time their owner signs in (see `NeedsRehash` and
// `Rehash`). The reason is that the cost is the only thing that stands between
// a stolen table of the passwords and the passwords themselves: the eight is
// what the upstream backend chose when bcrypt was young, and it is a factor of
// two thousand and fifty-six cheaper than the twelve at a hardware of 2026.
//
// The two implementations still read each other's hashes. The cost factor is
// written into the hash itself, so a hash of the eight is verified with the
// eight and a hash of the twelve is verified with the twelve, and a port that
// holds a table of the upstream backend keeps the accounts of it. What changed
// is the cost of the hashes that this port writes, and the fact that the hashes
// are no longer byte identical to the ones of the upstream backend - the
// upstream backend writes cost eight, this port writes cost twelve, and the two
// of them are the same format but not the same bytes.
//
// The verifier also reads Argon2id hashes. The tables of the instances that
// come from a fork hold them: Iceshrimp writes argon2 for every password that
// it makes, and the accounts of it have to sign in before anything else can be
// done with them. This port does not write Argon2id: the hashes that it writes
// are bcrypt at Cost. An Argon2id hash is verified and then left as it is -
// `NeedsRehash` answers false for it - because a hash that is stronger than the
// one this port writes is not this port's business to lower, and because
// rewriting it would be a decision about the table that nobody asked for.
package passwd

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// Cost is the bcrypt cost factor of the hashes that this port writes.
//
// The upstream backend writes eight (packages/backend/src/core/SignupService.ts,
// `bcrypt.genSalt(8)`), and the two are kept apart on purpose:
//
//   - The cost of the upstream backend is a property of the upstream backend.
//     A port that copies it copies a decision of 2018 without a reason.
//
//   - The cost of this port is a property of the data that this port stores.
//     A table of the passwords of an instance of 2026 is worth more than a
//     table of the passwords of an instance of 2018, and the cost is what
//     makes an offline attack on it expensive.
//
// The twelve is the cost that is reasonable for a hardware of 2026 on a service
// of this size: it is about a quarter of a second on a machine of 2026, which
// is a delay that a person does not notice and a brute force of a table of the
// passwords does.
//
// Source: the plan of the hardening of the architecture, stage B1
// (../docs/plan/04-architecture-hardening.md).
const Cost = 12

// LegacyCost is the cost factor of the upstream backend.
//
// It is named here rather than kept out of the package because the hashes of
// the accounts that were made with it are still in the tables of the instances
// that were made before the cost was raised, and the code that raises them
// needs to know what they are made of.
const LegacyCost = 8

// ErrInvalidHash is returned when a stored hash is not a hash that this package
// reads.
var ErrInvalidHash = errors.New("passwd: invalid password hash")

// Hash returns the bcrypt hash of plain at the cost of this port.
//
// The upstream backend uses bcryptjs, which emits the `$2b$` version tag.
// golang.org/x/crypto/bcrypt always emits `$2a$`; the digest itself does not
// depend on the version tag, so the prefix is rewritten to keep the hashes
// readable by the upstream backend, which is the direction that matters: a
// table of the hashes of this port is readable by the upstream backend and the
// other way round.
func Hash(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), Cost)
	if err != nil {
		return "", fmt.Errorf("passwd: hash: %w", err)
	}
	return normalizeVersion(string(h)), nil
}

// normalizeVersion rewrites the bcrypt version tag to the one used upstream.
func normalizeVersion(hash string) string {
	if strings.HasPrefix(hash, "$2a$") {
		return "$2b$" + hash[len("$2a$"):]
	}
	return hash
}

// Verify reports whether plain matches the stored hash.
//
// Two formats are read, and the format is taken from the hash itself, so the
// caller does not have to know which one it holds before it verifies the
// password:
//
//   - bcrypt, which is the format that this port and the upstream backend
//     write. The cost of the stored hash is the one that is used, so a hash of
//     the upstream backend is verified with the cost of the upstream backend
//     and a hash of this port is verified with the cost of this port.
//
//   - Argon2id, which is the format that the forks write (Iceshrimp writes
//     argon2 for every password that it makes). The parameters are read out of
//     the hash, and the answer is false for a hash whose parameters are outside
//     the bounds of `verifyArgon2id`, because a hash of a table that nobody
//     controls must not be allowed to ask this process for an unbounded amount
//     of memory at a sign in.
func Verify(hash, plain string) bool {
	switch {
	case strings.HasPrefix(hash, "$argon2id$"):
		return verifyArgon2id(hash, plain)
	case strings.HasPrefix(hash, "$2"):
		return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
	default:
		return false
	}
}

// The bounds of the parameters of an Argon2id hash that this package verifies.
//
// The bounds are not a policy of the passwords of the instance; they are the
// limit of what a sign in may ask of the process. A hash of a foreign table is
// a value of a foreign database, and a row of it that names a memory of a
// terabyte would turn one sign in into a denial of service for all of them.
const (
	// argon2idVersion is the version of the algorithm that the Argon2id
	// hashes of the modern implementations carry (0x13).
	argon2idVersion = 19

	// argon2idMinMemoryKiB and argon2idMaxMemoryKiB bound the memory of a
	// hash. The minimum is the smallest value that the specification allows;
	// the maximum is above the 64 MiB that the forks write and below the
	// point where a sign in stops being a sign in.
	argon2idMinMemoryKiB = 8
	argon2idMaxMemoryKiB = 256 * 1024

	// argon2idMaxIterations and argon2idMaxParallelism bound the work of a
	// hash. The values that the forks write are far below them.
	argon2idMaxIterations  = 16
	argon2idMaxParallelism = 16

	// argon2idMinSaltBytes and argon2idMinDigestBytes are the smallest
	// values that a hash can carry and still be a hash.
	argon2idMinSaltBytes   = 8
	argon2idMinDigestBytes = 16
)

// verifyArgon2id reads a hash in the modular crypt format of Argon2id
// (`$argon2id$v=19$m=65536,t=3,p=4$<salt>$<digest>`) and reports whether plain
// matches it.
//
// The format is the one of the PHC and of the libraries that the forks use; the
// variant of the algorithm is fixed to Argon2id, which is the hybrid that the
// specification recommends, and the versions other than 19 are refused rather
// than guessed.
// argon2idParams is what a hash holds before the algorithm is run. Reading it
// is cheap; computing Argon2 is not, so the two are separate steps.
type argon2idParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt        []byte
	digest      []byte
}

// parseArgon2id reads a hash in the modular crypt format and answers whether
// this package can verify it. It does not compute Argon2, so a caller can
// census a whole table of foreign hashes without spending the memory that
// one of them asks for.
func parseArgon2id(hash string) (argon2idParams, bool) {
	var p argon2idParams

	// The leading `$` makes the first part empty:
	// ["", "argon2id", "v=19", "m=…,t=…,p=…", salt, digest].
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return p, false
	}

	if parts[2] != "v="+strconv.Itoa(argon2idVersion) {
		return p, false
	}

	var (
		seenMemory      bool
		seenIterations  bool
		seenParallelism bool
	)

	for _, parameter := range strings.Split(parts[3], ",") {
		name, value, ok := strings.Cut(parameter, "=")
		if !ok || value == "" {
			return p, false
		}

		number, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return p, false
		}

		switch name {
		case "m":
			if seenMemory {
				return p, false
			}
			seenMemory = true
			p.memory = uint32(number)
		case "t":
			if seenIterations {
				return p, false
			}
			seenIterations = true
			p.iterations = uint32(number)
		case "p":
			if seenParallelism {
				return p, false
			}
			seenParallelism = true
			if number > argon2idMaxParallelism {
				return p, false
			}
			p.parallelism = uint8(number)
		default:
			// An unknown parameter is a hash of a format that this
			// package does not know, and guessing at it would be worse
			// than refusing it.
			return p, false
		}
	}

	if !seenMemory || !seenIterations || !seenParallelism {
		return p, false
	}

	if p.memory < argon2idMinMemoryKiB || p.memory > argon2idMaxMemoryKiB {
		return p, false
	}
	if p.iterations < 1 || p.iterations > argon2idMaxIterations {
		return p, false
	}
	if p.parallelism < 1 {
		return p, false
	}

	salt, ok := decodeArgon2id(parts[4])
	if !ok || len(salt) < argon2idMinSaltBytes {
		return p, false
	}
	p.salt = salt

	digest, ok := decodeArgon2id(parts[5])
	if !ok || len(digest) < argon2idMinDigestBytes {
		return p, false
	}
	p.digest = digest

	return p, true
}

func verifyArgon2id(hash, plain string) bool {
	p, ok := parseArgon2id(hash)
	if !ok {
		return false
	}
	computed := argon2.IDKey([]byte(plain), p.salt, p.iterations, p.memory, p.parallelism, uint32(len(p.digest)))
	return subtle.ConstantTimeCompare(computed, p.digest) == 1
}

// Verifiable reports whether a hash of a foreign table is one this package
// can verify at all.
//
// A migration tool needs this before it copies a table of passwords: `Verify`
// refuses an unknown format, but a hash whose prefix says argon2id and whose
// parameters are outside the bounds is refused just as surely and looks fine
// to a census that only reads prefixes. Such an account can never sign in.
func Verifiable(hash string) bool {
	switch {
	case strings.HasPrefix(hash, "$argon2id$"):
		_, ok := parseArgon2id(hash)
		return ok
	case strings.HasPrefix(hash, "$2"):
		_, err := bcrypt.Cost([]byte(hash))
		return err == nil
	default:
		return false
	}
}

// decodeArgon2id decodes a field of the modular crypt format of Argon2id.
//
// The format writes the fields in the standard alphabet of base64 without the
// padding, and some of the implementations that write it keep the padding.
// Both are read, because refusing a hash over the padding of a field would be
// refusing an account over a detail that does not change the digest.
func decodeArgon2id(field string) ([]byte, bool) {
	if decoded, err := base64.RawStdEncoding.DecodeString(field); err == nil {
		return decoded, true
	}
	if decoded, err := base64.StdEncoding.DecodeString(field); err == nil {
		return decoded, true
	}
	return nil, false
}

// HashCost returns the cost factor embedded in a bcrypt hash.
//
// An Argon2id hash has no bcrypt cost, and the answer for it is ErrInvalidHash:
// the function speaks about the cost of bcrypt because that is the only cost
// that this port manages. `Verify` reads both formats, and `NeedsRehash`
// answers false for the one that this function cannot read.
func HashCost(hash string) (int, error) {
	c, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidHash, err)
	}
	return c, nil
}

// NeedsRehash reports whether the stored hash is weaker than the hash that
// this port writes now.
//
// A hash is weaker when its cost is below the cost of this port. The answer is
// false for a hash that cannot be read, because a hash that cannot be read is
// a hash that the caller must not touch: rewriting it would replace a broken
// value with a working one, and the account would be let in with a password
// that nobody knows.
//
// The answer is false for a hash that is already at the cost of this port, and
// false for one that is above it: a hash that is stronger than this port writes
// is not this port's business to lower. That is why the answer is false for an
// Argon2id hash as well: it is read by `Verify`, it signs its owner in, and it
// is left in the table as the stronger hash that it is.
func NeedsRehash(hash string) bool {
	cost, err := HashCost(hash)
	if err != nil {
		return false
	}
	return cost < Cost
}

// Rehash returns the hash of plain at the cost of this port.
//
// The caller must have verified the password already, and the caller must
// know that the stored hash is one that needs rehashing (`NeedsRehash`). The
// function does not verify: rehashing a password that was not verified would
// write a hash of a wrong password over a right one and lock the account out.
func Rehash(plain string) (string, error) {
	return Hash(plain)
}
