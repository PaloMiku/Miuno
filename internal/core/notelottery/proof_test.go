/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package notelottery

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestRoundAfterDeadlineIsStrictlyLaterThanSixtySecondBuffer(t *testing.T) {
	endsAt := time.Unix(quicknetGenesis+60, 0).UTC()
	if got, want := RoundAfterDeadline(endsAt), uint64(42); got != want {
		t.Fatalf("round is %d, want %d", got, want)
	}
	if got, want := RoundAfterDeadline(endsAt.Add(3*time.Second)), uint64(43); got != want {
		t.Fatalf("round at the next exact boundary is %d, want %d", got, want)
	}
}

func TestParticipantsHashUsesByteOrderAndLengthDelimiters(t *testing.T) {
	first := ParticipantsHash([]string{"bc", "a"})
	reordered := ParticipantsHash([]string{"a", "bc"})
	ambiguous := ParticipantsHash([]string{"ab", "c"})
	if first != reordered {
		t.Fatalf("participant hash depends on input order: %x != %x", first, reordered)
	}
	if first == ambiguous {
		t.Fatalf("length-delimited participant hash collides: %x", first)
	}
}

func TestDrawWinnersIsDeterministicAndWithoutReplacement(t *testing.T) {
	entropy := bytes.Repeat([]byte{0x42}, 32)
	participants := []string{"user-c", "user-a", "user-b", "user-d"}
	first, err := DrawWinners(entropy, participants, 3)
	if err != nil {
		t.Fatalf("draw winners: %v", err)
	}
	second, err := DrawWinners(entropy, participants, 3)
	if err != nil {
		t.Fatalf("repeat draw: %v", err)
	}
	if len(first) != 3 || !equalStrings(first, second) {
		t.Fatalf("draws are %v and %v, want three stable winners", first, second)
	}
	seen := make(map[string]bool, len(first))
	for _, winner := range first {
		if seen[winner] {
			t.Fatalf("winner %q was selected twice: %v", winner, first)
		}
		seen[winner] = true
	}
	all, err := DrawWinners(entropy, participants, 10)
	if err != nil || len(all) != len(participants) {
		t.Fatalf("draw more winners than participants: %v, error %v", all, err)
	}
}

func TestQuicknetBeaconSignatureAndRoundAreVerified(t *testing.T) {
	const signature = "95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a"
	randomness, err := VerifyQuicknetBeacon(42, signature)
	if err != nil {
		t.Fatalf("verify official Quicknet round 42: %v", err)
	}
	if len(randomness) != 32 {
		t.Fatalf("randomness has %d bytes, want 32", len(randomness))
	}
	if _, err := VerifyQuicknetBeacon(43, signature); err == nil {
		t.Fatal("round 42 signature was accepted as round 43")
	}
	if _, err := VerifyQuicknetBeacon(42, hex.EncodeToString(bytes.Repeat([]byte{0}, 48))); err == nil {
		t.Fatal("an invalid Quicknet signature was accepted")
	}
}

func TestProofV1MatchesTheSharedCrossLanguageVector(t *testing.T) {
	const signature = "95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a"
	endsAt := time.Unix(quicknetGenesis+60, 0).UTC()
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i)
	}
	proof, err := BuildProof("lottery-01", "note-01", 2, endsAt, endsAt, []string{"user-c", "user-a", "user-b"}, seed, 42, signature)
	if err != nil {
		t.Fatalf("build deterministic proof: %v", err)
	}
	wantJSON, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "note-lottery", "proof-v1.json"))
	if err != nil {
		t.Fatalf("read shared proof vector: %v", err)
	}
	var want DrawProof
	if err := json.Unmarshal(wantJSON, &want); err != nil {
		t.Fatalf("decode shared proof vector: %v", err)
	}
	if !reflect.DeepEqual(proof, want) {
		gotJSON, _ := json.MarshalIndent(proof, "", "  ")
		t.Fatalf("proof differs from the shared cross-language vector:\n%s", gotJSON)
	}
}

func TestProofV1RejectsTamperedSeedParticipantsRoundAndWinners(t *testing.T) {
	const signature = "95a9f9f5b231b7714de1553105d8ffdf3dcda24cfdb1e689319bccf79a9c8ce430a91b811fbfaf763900bc998b5d686a"
	endsAt := time.Unix(quicknetGenesis+60, 0).UTC()
	seed := bytes.Repeat([]byte{0x31}, 32)
	valid, err := BuildProof("lottery-02", "note-02", 2, endsAt, endsAt, []string{"user-a", "user-b", "user-c"}, seed, 42, signature)
	if err != nil {
		t.Fatalf("build proof: %v", err)
	}
	for _, test := range []struct {
		name   string
		change func(*DrawProof)
	}{
		{name: "seed", change: func(proof *DrawProof) { proof.Seed = hex.EncodeToString(bytes.Repeat([]byte{0x32}, 32)) }},
		{name: "participant order", change: func(proof *DrawProof) {
			proof.ParticipantIDs[0], proof.ParticipantIDs[1] = proof.ParticipantIDs[1], proof.ParticipantIDs[0]
		}},
		{name: "round", change: func(proof *DrawProof) { proof.Round++ }},
		{name: "winners", change: func(proof *DrawProof) { proof.Winners[0] = "not-a-participant" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			proof := valid
			proof.ParticipantIDs = append([]string(nil), valid.ParticipantIDs...)
			proof.Winners = append([]string(nil), valid.Winners...)
			test.change(&proof)
			if err := VerifyProof(proof); err == nil {
				t.Fatal("tampered proof was accepted")
			}
		})
	}
}

func equalStrings(left, right []string) bool {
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
