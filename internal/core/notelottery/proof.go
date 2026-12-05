/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"time"

	drandcommon "github.com/drand/drand/v2/common"
	drandcrypto "github.com/drand/drand/v2/crypto"
)

const (
	ProtocolVersion   = "miuno-note-lottery-v1"
	QuicknetChainHash = "52db9ba70e0cc0f6eaf7803dd07447a1f5477735fd3f661792ba94600c84e971"
	QuicknetPublicKey = "83cf0f2896adee7eb8b5f01fcad3912212c437e0073e911fb90022d3e760183c8c4b450b6a0a6c3ac6a5776a2d1064510d1fec758c921cc22b0e17e63aaf4bcb5ed66304de9cf809bd274ca73bab4af5a6e9c76a4bc09e76eae8991ef5ece45a"
	quicknetGenesis   = int64(1692803367)
	quicknetPeriod    = int64(3)
	beaconBuffer      = 60 * time.Second
)

// DrawProof is the public, reproducible record of one lottery draw.
type DrawProof struct {
	ProtocolVersion  string   `json:"protocolVersion"`
	LotteryID        string   `json:"lotteryId"`
	NoteID           string   `json:"noteId"`
	WinnerCount      int32    `json:"winnerCount"`
	EndsAt           string   `json:"endsAt"`
	FrozenAt         string   `json:"frozenAt"`
	ParticipantIDs   []string `json:"participantIds"`
	ParticipantsHash string   `json:"participantsHash"`
	Seed             string   `json:"seed"`
	SeedCommit       string   `json:"seedCommit"`
	ChainHash        string   `json:"chainHash"`
	Round            uint64   `json:"round"`
	Signature        string   `json:"signature"`
	Randomness       string   `json:"randomness"`
	Winners          []string `json:"winners"`
}

// RoundAfterDeadline returns the first Quicknet round strictly after the
// deadline and the protocol's one-minute safety buffer.
func RoundAfterDeadline(endsAt time.Time) uint64 {
	target := endsAt.Add(beaconBuffer)
	if target.Before(time.Unix(quicknetGenesis, 0)) {
		return 1
	}
	seconds := target.Unix() - quicknetGenesis
	return uint64(seconds/quicknetPeriod + 2)
}

// NewSeed returns the private, unpredictable seed committed to at creation.
func NewSeed() ([32]byte, error) {
	var seed [32]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return seed, err
	}
	return seed, nil
}

// SeedCommitment commits to the 32-byte creation seed.
func SeedCommitment(seed []byte) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("miuno/note-lottery/seed/v1\x00"))
	hash.Write(seed)
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out
}

// ParticipantsHash hashes participant IDs in byte order with unambiguous
// length prefixes.
func ParticipantsHash(participantIDs []string) [32]byte {
	ids := append([]string(nil), participantIDs...)
	sort.Slice(ids, func(i, j int) bool {
		return bytes.Compare([]byte(ids[i]), []byte(ids[j])) < 0
	})

	hash := sha256.New()
	hash.Write([]byte("miuno/note-lottery/participants/v1\x00"))
	for _, id := range ids {
		writeLengthPrefixed(hash, []byte(id))
	}
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out
}

// DrawWinners selects a deterministic, ordered sample without replacement.
func DrawWinners(entropy []byte, participantIDs []string, winnerCount int32) ([]string, error) {
	if len(entropy) != sha256.Size || winnerCount < 1 || winnerCount > 1000 {
		return nil, ErrInvalidDrawProof
	}
	ids := append([]string(nil), participantIDs...)
	sort.Slice(ids, func(i, j int) bool {
		return bytes.Compare([]byte(ids[i]), []byte(ids[j])) < 0
	})
	for i, id := range ids {
		if id == "" || i > 0 && id == ids[i-1] {
			return nil, ErrInvalidDrawProof
		}
	}

	type scoredID struct {
		id    string
		score [sha256.Size]byte
	}
	scored := make([]scoredID, len(ids))
	for i, id := range ids {
		hash := sha256.New()
		hash.Write([]byte("miuno/note-lottery/score/v1\x00"))
		hash.Write(entropy)
		writeLengthPrefixed(hash, []byte(id))
		copy(scored[i].score[:], hash.Sum(nil))
		scored[i].id = id
	}
	sort.Slice(scored, func(i, j int) bool {
		if order := bytes.Compare(scored[i].score[:], scored[j].score[:]); order != 0 {
			return order < 0
		}
		return bytes.Compare([]byte(scored[i].id), []byte(scored[j].id)) < 0
	})

	count := min(int(winnerCount), len(scored))
	winners := make([]string, count)
	for i := range count {
		winners[i] = scored[i].id
	}
	return winners, nil
}

// VerifyQuicknetBeacon checks the pinned Quicknet signature for its round and
// returns the randomness defined by drand as SHA-256(signature).
func VerifyQuicknetBeacon(round uint64, signatureHex string) ([]byte, error) {
	if round == 0 {
		return nil, fmt.Errorf("%w: zero beacon round", ErrInvalidDrawProof)
	}
	signature, err := hex.DecodeString(signatureHex)
	if err != nil || len(signature) != 48 {
		return nil, fmt.Errorf("%w: malformed Quicknet signature", ErrInvalidDrawProof)
	}
	publicKeyBytes, err := hex.DecodeString(QuicknetPublicKey)
	if err != nil {
		return nil, fmt.Errorf("note lottery: decode pinned Quicknet key: %w", err)
	}
	scheme, err := drandcrypto.GetSchemeByID(drandcrypto.SigsOnG1ID)
	if err != nil {
		return nil, fmt.Errorf("note lottery: load Quicknet signature scheme: %w", err)
	}
	publicKey := scheme.KeyGroup.Point()
	if err := publicKey.UnmarshalBinary(publicKeyBytes); err != nil {
		return nil, fmt.Errorf("note lottery: decode pinned Quicknet public key: %w", err)
	}
	beacon := &drandcommon.Beacon{Round: round, Signature: signature}
	if err := scheme.VerifyBeacon(beacon, publicKey); err != nil {
		return nil, fmt.Errorf("%w: invalid Quicknet signature: %v", ErrInvalidDrawProof, err)
	}
	return drandcrypto.RandomnessFromSignature(signature), nil
}

// BuildProof constructs and verifies the public evidence for a frozen lottery.
func BuildProof(lotteryID, noteID string, winnerCount int32, endsAt, frozenAt time.Time, participantIDs []string, seed []byte, round uint64, signatureHex string) (DrawProof, error) {
	participantIDs = append([]string(nil), participantIDs...)
	sort.Slice(participantIDs, func(i, j int) bool {
		return bytes.Compare([]byte(participantIDs[i]), []byte(participantIDs[j])) < 0
	})
	participantsHash := ParticipantsHash(participantIDs)
	seedCommit := SeedCommitment(seed)
	proof := DrawProof{
		ProtocolVersion:  ProtocolVersion,
		LotteryID:        lotteryID,
		NoteID:           noteID,
		WinnerCount:      winnerCount,
		EndsAt:           endsAt.UTC().Format(time.RFC3339Nano),
		FrozenAt:         frozenAt.UTC().Format(time.RFC3339Nano),
		ParticipantIDs:   append([]string(nil), participantIDs...),
		ParticipantsHash: hex.EncodeToString(participantsHash[:]),
		Seed:             hex.EncodeToString(seed),
		SeedCommit:       hex.EncodeToString(seedCommit[:]),
		ChainHash:        QuicknetChainHash,
		Round:            round,
		Signature:        signatureHex,
	}
	randomness, err := VerifyQuicknetBeacon(round, signatureHex)
	if err != nil {
		return DrawProof{}, err
	}
	proof.Randomness = hex.EncodeToString(randomness)
	entropy := drawEntropy(proof, randomness, seed)
	proof.Winners, err = DrawWinners(entropy, proof.ParticipantIDs, winnerCount)
	if err != nil {
		return DrawProof{}, err
	}
	if err := VerifyProof(proof); err != nil {
		return DrawProof{}, err
	}
	return proof, nil
}

// VerifyProof independently checks all fields that determine the result.
func VerifyProof(proof DrawProof) error {
	if proof.ProtocolVersion != ProtocolVersion || proof.LotteryID == "" || proof.NoteID == "" ||
		proof.WinnerCount < 1 || proof.WinnerCount > 1000 || proof.ChainHash != QuicknetChainHash ||
		proof.Round != RoundAfterDeadline(parseProofTime(proof.EndsAt)) {
		return ErrInvalidDrawProof
	}
	endsAt, err := time.Parse(time.RFC3339Nano, proof.EndsAt)
	if err != nil {
		return fmt.Errorf("%w: invalid deadline", ErrInvalidDrawProof)
	}
	frozenAt, err := time.Parse(time.RFC3339Nano, proof.FrozenAt)
	if err != nil || frozenAt.Before(endsAt) {
		return fmt.Errorf("%w: invalid freeze time", ErrInvalidDrawProof)
	}
	ids := append([]string(nil), proof.ParticipantIDs...)
	sort.Slice(ids, func(i, j int) bool {
		return bytes.Compare([]byte(ids[i]), []byte(ids[j])) < 0
	})
	if !equalIDs(ids, proof.ParticipantIDs) {
		return fmt.Errorf("%w: participant IDs are not in canonical order", ErrInvalidDrawProof)
	}
	for i, id := range ids {
		if id == "" || i > 0 && id == ids[i-1] {
			return fmt.Errorf("%w: participant IDs are empty or repeated", ErrInvalidDrawProof)
		}
	}
	participantHash := ParticipantsHash(ids)
	if proof.ParticipantsHash != hex.EncodeToString(participantHash[:]) {
		return fmt.Errorf("%w: participant hash does not match", ErrInvalidDrawProof)
	}
	seed, err := hex.DecodeString(proof.Seed)
	if err != nil || len(seed) != 32 {
		return fmt.Errorf("%w: malformed seed", ErrInvalidDrawProof)
	}
	seedCommit := SeedCommitment(seed)
	if proof.SeedCommit != hex.EncodeToString(seedCommit[:]) {
		return fmt.Errorf("%w: seed commitment does not match", ErrInvalidDrawProof)
	}
	randomness, err := VerifyQuicknetBeacon(proof.Round, proof.Signature)
	if err != nil {
		return err
	}
	if proof.Randomness != hex.EncodeToString(randomness) {
		return fmt.Errorf("%w: beacon randomness does not match", ErrInvalidDrawProof)
	}
	winners, err := DrawWinners(drawEntropy(proof, randomness, seed), ids, proof.WinnerCount)
	if err != nil {
		return err
	}
	if !equalIDs(winners, proof.Winners) {
		return fmt.Errorf("%w: winner list does not match", ErrInvalidDrawProof)
	}
	return nil
}

func drawEntropy(proof DrawProof, randomness, seed []byte) []byte {
	hash := sha256.New()
	hash.Write([]byte("miuno/note-lottery/entropy/v1\x00"))
	writeLengthPrefixed(hash, []byte(proof.LotteryID))
	var round [8]byte
	binary.BigEndian.PutUint64(round[:], proof.Round)
	hash.Write(round[:])
	participantsHash := ParticipantsHash(proof.ParticipantIDs)
	hash.Write(participantsHash[:])
	hash.Write(seed)
	hash.Write(randomness)
	return hash.Sum(nil)
}

func writeLengthPrefixed(hash interface{ Write([]byte) (int, error) }, value []byte) {
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(value)))
	_, _ = hash.Write(length[:])
	_, _ = hash.Write(value)
}

func equalIDs(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func parseProofTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}
