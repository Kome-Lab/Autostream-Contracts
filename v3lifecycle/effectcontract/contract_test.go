package effectcontract

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type fixtureCase struct {
	id  string
	run func(*testing.T)
}

func TestContractFixtures(t *testing.T) {
	groups := [][]fixtureCase{
		identityFixtureCases(),
		resultFixtureCases(),
		cleanupFixtureCases(),
		stateFixtureCases(),
	}
	byID := make(map[string]func(*testing.T), 118)
	for _, group := range groups {
		for _, fixture := range group {
			if _, found := byID[fixture.id]; found {
				t.Fatalf("duplicate case ID %s", fixture.id)
			}
			if fixture.run == nil {
				t.Fatalf("missing test body for %s", fixture.id)
			}
			byID[fixture.id] = fixture.run
		}
	}
	requireEqual(t, len(byID), 118)
	for _, group := range []struct {
		prefix string
		count  int
	}{
		{"IF", 28}, {"RQ", 28}, {"UH", 26}, {"C1", 36},
	} {
		for number := 1; number <= group.count; number++ {
			id := fmt.Sprintf("%s-%02d", group.prefix, number)
			test, found := byID[id]
			if !found {
				t.Fatalf("missing case ID %s", id)
			}
			t.Run(id, test)
		}
	}
}

func requireEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func requireError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got error %v, want %v", got, want)
	}
}

func requireBytes(t *testing.T, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func requireFixtureValue(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// These values are independent, published ASEK and ASPL wire literals.
const (
	goldenScopeHex    = "4153454b01000100010001000017077265616c6d2d61067261636b2d31020363616d023031"
	goldenQueryHex    = "4153454b0200010001000100005900254153454b01000100010001000017077265616c6d2d61067261636b2d31020363616d02303103656e63076f776e65722d31036a6f62046f702d3103612d310a6c697374656e65722d31050462696e6402056163712d3100"
	goldenCleanupHex  = "4153454b0200010001000100006200254153454b01000100010001000017077265616c6d2d61067261636b2d31020363616d02303103656e63076f776e65722d31036a6f62046f702d3103612d310a6c697374656e65722d310905636c6f73650307636c6f73652d3101056163712d31"
	goldenPayloadHex  = "4153504c0001000100001d0466782d3106706c616e2d3100000000000000020101067661722d3031"
	goldenAbsentHex   = "4153504c000100010000160466782d3106706c616e2d3100000000000000020100"
	goldenScopeSHA256 = "5caaeb3229f3a3a0f198c032f9254fddc84d56c83586ec0048da6ff582be192a"
	goldenQuerySHA256 = "10a322e2323804cf6d67e1887d2cec65b2f0fe9dbfd16d6725c98fcf6d97384d"
	goldenCleanSHA256 = "a254d09334f27747d506c1db285b53ed1b5b7410906d527421ab4cd564ff9552"
)

func fixtureHex(t *testing.T, literal string) []byte {
	t.Helper()
	result, err := hex.DecodeString(literal)
	requireNoError(t, err)
	return result
}

func goldenScope() PhysicalScopeKey {
	return PhysicalScopeKey{RealmID: "realm-a", ConflictDomainID: "rack-1", Path: []string{"cam", "01"}}
}

func goldenQuery() EffectQueryKey {
	return EffectQueryKey{
		Scope: goldenScope(), OwnerNamespace: "enc", OriginalOwnerID: "owner-1",
		OperationNamespace: "job", OriginalOperationID: "op-1", OriginalAttemptID: "a-1",
		OriginalResourceID: "listener-1", EffectClass: EffectNetwork, VerbID: "bind",
		Kind: OccurrenceAcquisition, SlotID: "acq-1",
	}
}

func goldenCleanup() EffectQueryKey {
	cleanup := goldenQuery()
	cleanup.EffectClass, cleanup.VerbID = EffectResourceCleanup, "close"
	cleanup.Kind, cleanup.SlotID = OccurrenceCleanup, "close-1"
	cleanup.OriginalAcquisitionID = "acq-1"
	return cleanup
}

func fixtureScopeFrame(t *testing.T, scope PhysicalScopeKey) []byte {
	t.Helper()
	frame, err := scope.Encode()
	requireNoError(t, err)
	return frame
}

func fixtureQueryFrame(t *testing.T, query EffectQueryKey) []byte {
	t.Helper()
	frame, err := query.Encode()
	requireNoError(t, err)
	return frame
}

func fixtureResizeASEK(frame []byte) []byte {
	binary.BigEndian.PutUint16(frame[12:14], uint16(len(frame)-14))
	return frame
}

// Build structurally sized synthetic frames independently of the validator,
// including ID and path counts that the production encoder must reject.
func fixtureRawScope(t *testing.T, realm string, path []string) []byte {
	t.Helper()
	frame := append([]byte{}, fixtureHex(t, goldenScopeHex)[:14]...)
	frame = append(append(frame, byte(len(realm))), realm...)
	frame = append(frame, 6, 'r', 'a', 'c', 'k', '-', '1')
	frame = append(frame, byte(len(path)))
	for _, id := range path {
		frame = append(append(frame, byte(len(id))), id...)
	}
	return fixtureResizeASEK(frame)
}

func fixtureScopeSide(scope PhysicalScopeKey) ScopeSide {
	return ScopeSide{Key: scope, Holder: "scope-holder", Incarnation: "inc-1", GateRevision: 10}
}

func fixtureCatalogCut() ScopeCatalogCut {
	return ScopeCatalogCut{Authority: "catalog-issuer", RealmID: "realm-a", Lineage: "catalog-l1", CutID: "cut-1", Revision: 10}
}

func fixtureScopeProof(left, right ScopeSide, relation PhysicalRelation) ScopeProof {
	return ScopeProof{
		Left: left, Right: right, Cut: fixtureCatalogCut(), Ref: "pair-evidence",
		Qualified: true, BothComplete: true, Relation: relation,
	}
}

func goldenPayloadProfile() PayloadProfile {
	return PayloadProfile{
		ID: "fx-1", Encoding: 1, Schema: 1, EffectClass: EffectNetwork, VerbID: "bind", Kind: OccurrenceAcquisition,
		Fields: []PayloadField{
			{Name: "plan-ref", Kind: PayloadID},
			{Name: "units", Kind: PayloadU64, Min: 1, Max: 65535},
			{Name: "enabled", Kind: PayloadBoolean},
			{Name: "variant-id", Kind: PayloadID, Optional: true},
		},
	}
}

func goldenPayloadValues() []PayloadValue {
	return []PayloadValue{
		{Present: true, ID: "plan-1"},
		{Present: true, U64: 2},
		{Present: true, Boolean: true},
		{Present: true, ID: "var-01"},
	}
}

func fixturePayloadEvidence(key EffectQueryKey, raw []byte, ref string) PayloadEvidence {
	sum := sha256.Sum256(raw)
	return PayloadEvidence{
		Ref: ref, Query: key, ProfileID: "fx-1", Encoding: 1, Schema: 1, CommitmentDomain: "sha256",
		Domain:    PayloadComparisonDomain{Authority: "result-authority", Ledger: "result-ledger", Lineage: "lineage-1"},
		Qualified: true, CanonicalBytes: raw, Digest: &sum, Attachment: PayloadAttachmentMatched,
	}
}

func identityFixtureCases() []fixtureCase {
	return []fixtureCase{
		{"IF-01", func(t *testing.T) {
			want := fixtureHex(t, goldenScopeHex)
			requireEqual(t, len(want), 37)
			requireBytes(t, fixtureScopeFrame(t, goldenScope()), want)
			decoded, err := DecodePhysicalScopeKey(want)
			requireNoError(t, err)
			requireFixtureValue(t, decoded, goldenScope())
		}},
		{"IF-02", func(t *testing.T) {
			want := fixtureHex(t, goldenQueryHex)
			requireEqual(t, len(want), 103)
			requireBytes(t, fixtureQueryFrame(t, goldenQuery()), want)
			requireEqual(t, binary.BigEndian.Uint16(want[14:16]), uint16(37))
			requireBytes(t, want[16:53], fixtureHex(t, goldenScopeHex))
			decoded, err := DecodeEffectQueryKey(want)
			requireNoError(t, err)
			requireFixtureValue(t, decoded, goldenQuery())
			requireEqual(t, decoded.OriginalAcquisitionID, "")
		}},
		{"IF-03", func(t *testing.T) {
			want := fixtureHex(t, goldenCleanupHex)
			requireEqual(t, len(want), 112)
			requireBytes(t, fixtureQueryFrame(t, goldenCleanup()), want)
			decoded, err := DecodeEffectQueryKey(want)
			requireNoError(t, err)
			requireFixtureValue(t, decoded, goldenCleanup())
			requireEqual(t, decoded.OriginalAcquisitionID, "acq-1")
			requireEqual(t, decoded.Equal(goldenQuery()), false)
			requireEqual(t, decoded.Scope.Equal(goldenScope()), true)
			requireEqual(t, SameOriginalOperation(decoded, goldenQuery()), true)
			t.Run("strict-parent-binding", fixtureStrictCleanupBinding)
		}},
		{"IF-04", func(t *testing.T) {
			// Both external caller aliases have already resolved to these canonical keys.
			for _, observation := range []struct {
				caller string
				trace  string
				bound  EffectQueryKey
			}{
				{"worker-main", "observation-1", goldenQuery()},
				{"manager-replay", "observation-2", goldenQuery()},
			} {
				t.Run(observation.caller+"/"+observation.trace, func(t *testing.T) {
					requireBytes(t, fixtureScopeFrame(t, observation.bound.Scope), fixtureHex(t, goldenScopeHex))
					requireBytes(t, fixtureQueryFrame(t, observation.bound), fixtureHex(t, goldenQueryHex))
				})
			}
		}},
		{"IF-05", func(t *testing.T) {
			first := goldenQuery()
			for _, variant := range []struct {
				name     string
				change   func(*EffectQueryKey)
				sameRoot bool
			}{
				{"different-owner", func(q *EffectQueryKey) { q.OriginalOwnerID = "owner-2" }, false},
				{"different-attempt", func(q *EffectQueryKey) { q.OriginalAttemptID = "a-2" }, true},
			} {
				t.Run(variant.name, func(t *testing.T) {
					other := goldenQuery()
					variant.change(&other)
					requireEqual(t, first.Scope.Equal(other.Scope), true)
					requireEqual(t, first.Equal(other), false)
					requireEqual(t, SameOriginalOperation(first, other), variant.sameRoot)
					requireEqual(t, CompareScopeOverlap(fixtureScopeSide(first.Scope), fixtureScopeSide(other.Scope), fixtureCatalogCut()).Relation, RelationOverlap)
				})
			}
		}},
		{"IF-06", fixtureChangedCurrentIdentity},
		{"IF-07", func(t *testing.T) {
			q := goldenQuery()
			left := fixturePayloadEvidence(q, fixtureHex(t, goldenPayloadHex), "registered")
			altered := fixtureHex(t, goldenPayloadHex)
			altered[30] = 3
			right := fixturePayloadEvidence(q, altered, "candidate")
			t.Run("different-full-frames", func(t *testing.T) {
				requireEqual(t, CompareQueryPayload(q, q, goldenPayloadProfile(), left, right).Outcome, PayloadConflict)
				requireBytes(t, fixtureQueryFrame(t, q), fixtureHex(t, goldenQueryHex))
			})
			t.Run("digest-only", func(t *testing.T) {
				right := left
				right.Ref, right.CanonicalBytes, right.Attachment = "digest-only", nil, 0
				got := CompareQueryPayload(q, q, goldenPayloadProfile(), left, right)
				requireEqual(t, got.Outcome, PayloadUnknown)
				requireEqual(t, got.Exact, PayloadExactUnknown)
			})
			t.Run("rejected-attachment", func(t *testing.T) {
				right.Digest = left.Digest
				right.Attachment = PayloadAttachmentMismatched
				got := CompareQueryPayload(q, q, goldenPayloadProfile(), left, right)
				requireEqual(t, got.Outcome, PayloadUnknown)
				requireEqual(t, got.Reason, ErrPayloadEvidenceRejected)
			})
			t.Run("same-digest-different-result-domain", func(t *testing.T) {
				candidate := left
				candidate.Ref = "readback-in-other-ledger"
				candidate.Domain.Ledger = "other-ledger"
				withoutBridge := CompareQueryPayload(q, q, goldenPayloadProfile(), left, candidate)
				requireEqual(t, withoutBridge.Outcome, PayloadUnknown)
				requireEqual(t, withoutBridge.Exact, PayloadExactUnknown)
				candidate.Bridge = &PayloadDomainBridge{
					EvidenceRef: candidate.Ref, ProfileID: "fx-1", ProofRef: "handover-proof",
					Query: q, Encoding: 1, Schema: 1, From: candidate.Domain, To: left.Domain, Qualified: true,
				}
				withBridge := CompareQueryPayload(q, q, goldenPayloadProfile(), left, candidate)
				requireEqual(t, withBridge.Outcome, PayloadSame)
				requireEqual(t, withBridge.Exact, PayloadExactEqual)
			})
			t.Run("missing-result-domain-stays-unresolved", func(t *testing.T) {
				candidate := left
				candidate.Ref = "missing-authority-domain"
				candidate.Domain = PayloadComparisonDomain{}
				got := CompareQueryPayload(q, q, goldenPayloadProfile(), left, candidate)
				requireEqual(t, got.Outcome, PayloadUnknown)
				requireEqual(t, got.Exact, PayloadExactUnknown)
			})
		}},
		{"IF-08", func(t *testing.T) {
			left, right := goldenQuery(), goldenQuery()
			right.OriginalResourceID = "listener-2"
			requireEqual(t, left.Equal(right), false)
			requireEqual(t, SameOriginalOperation(left, right), true)
		}},
		{"IF-09", func(t *testing.T) {
			left, right := fixtureScopeSide(goldenScope()), fixtureScopeSide(goldenScope())
			requireEqual(t, left.Key.Equal(right.Key), true)
			requireEqual(t, CompareScopeOverlap(left, right, fixtureCatalogCut()).Relation, RelationOverlap)
		}},
		{"IF-10", func(t *testing.T) {
			parent := goldenScope()
			parent.Path = []string{"cam"}
			a, b := fixtureScopeSide(parent), fixtureScopeSide(goldenScope())
			requireEqual(t, a.Key.Equal(b.Key), false)
			requireEqual(t, CompareScopeOverlap(a, b, fixtureCatalogCut()).Relation, RelationOverlap)
			requireEqual(t, CompareScopeOverlap(b, a, fixtureCatalogCut()).Relation, RelationOverlap)
		}},
		{"IF-11", func(t *testing.T) {
			t.Run("single-component-cam-vs-camera", func(t *testing.T) {
				left, right := goldenScope(), goldenScope()
				left.Path, right.Path = []string{"cam"}, []string{"camera"}
				requireEqual(t, left.Equal(right), false)
				for _, pair := range [][2]PhysicalScopeKey{{left, right}, {right, left}} {
					result := CompareScopeOverlap(fixtureScopeSide(pair[0]), fixtureScopeSide(pair[1]), fixtureCatalogCut())
					requireEqual(t, result.Relation, RelationUnknown)
				}
			})
			for _, variant := range []struct {
				name    string
				rewrite func(*PhysicalScopeKey)
			}{
				{"component-not-character-prefix", func(s *PhysicalScopeKey) { s.Path = []string{"camera"} }},
				{"different-realm", func(s *PhysicalScopeKey) { s.RealmID = "realm-b" }},
			} {
				t.Run(variant.name, func(t *testing.T) {
					scope := goldenScope()
					variant.rewrite(&scope)
					requireEqual(t, scope.Equal(goldenScope()), false)
					requireEqual(t, CompareScopeOverlap(fixtureScopeSide(goldenScope()), fixtureScopeSide(scope), fixtureCatalogCut()).Relation, RelationUnknown)
				})
			}
		}},
		{"IF-12", func(t *testing.T) {
			left, right := fixtureScopeSide(goldenScope()), fixtureScopeSide(goldenScope())
			right.Key.Path = []string{"cam", "02"}
			for _, variant := range []struct {
				name   string
				change func(*ScopeProof)
				want   PhysicalRelation
			}{
				{"current-complete", func(*ScopeProof) {}, RelationDisjoint},
				{"stale", func(p *ScopeProof) { p.Cut.Revision-- }, RelationUnknown},
				{"missing-side", func(p *ScopeProof) { p.BothComplete = false }, RelationUnknown},
				{"same-revision-different-lineage", func(p *ScopeProof) { p.Cut.Lineage = "catalog-other" }, RelationUnknown},
			} {
				t.Run(variant.name, func(t *testing.T) {
					p := fixtureScopeProof(left, right, RelationDisjoint)
					variant.change(&p)
					requireEqual(t, CompareScopeOverlap(left, right, fixtureCatalogCut(), p).Relation, variant.want)
				})
			}
		}},
		{"IF-13", fixtureOverlapContrasts},
		{"IF-14", func(t *testing.T) {
			left, right := goldenScope(), goldenScope()
			left.Path, right.Path = []string{"a", "bc"}, []string{"ab", "c"}
			requireEqual(t, bytes.Equal(fixtureScopeFrame(t, left), fixtureScopeFrame(t, right)), false)
			requireEqual(t, CompareScopeOverlap(fixtureScopeSide(left), fixtureScopeSide(right), fixtureCatalogCut()).Relation, RelationUnknown)
		}},
		{"IF-15", func(t *testing.T) {
			t.Run("unresolved-scope", func(t *testing.T) {
				requireEqual(t, CompareScopeOverlap(ScopeSide{}, fixtureScopeSide(goldenScope()), fixtureCatalogCut()).Relation, RelationUnknown)
			})
			t.Run("no-case-folding", func(t *testing.T) {
				_, err := DecodePhysicalScopeKey(fixtureRawScope(t, "realm-a", []string{"Cam"}))
				requireError(t, err, ErrInvalidEncoding)
			})
		}},
		{"IF-16", func(t *testing.T) {
			scope := goldenScope()
			scope.RealmID = "realm-b"
			first, second := fixtureHex(t, goldenScopeHex), fixtureScopeFrame(t, scope)
			requireBytes(t, first[:21], second[:21])
			requireEqual(t, first[21], byte('a'))
			requireEqual(t, second[21], byte('b'))
			order, err := CompareASEKFrames(first, second)
			requireNoError(t, err)
			requireEqual(t, order < 0, true)
			_, err = CompareASEKFrames(first, fixtureHex(t, goldenQueryHex))
			requireError(t, err, ErrKeyKindMismatch)
		}},
		{"IF-17", func(t *testing.T) {
			for _, variant := range []struct {
				name   string
				change func([]byte) []byte
			}{
				{"reserved-flags", func(frame []byte) []byte { frame[11] = 1; return frame }},
				{"unknown-kind", func(frame []byte) []byte { frame[4] = 3; return frame }},
				{"undefined-body-octet", func(frame []byte) []byte { return fixtureResizeASEK(append(frame, 0)) }},
			} {
				t.Run(variant.name, func(t *testing.T) {
					_, err := DecodePhysicalScopeKey(variant.change(fixtureHex(t, goldenScopeHex)))
					requireError(t, err, ErrInvalidEncoding)
				})
			}
		}},
		{"IF-18", func(t *testing.T) {
			for _, item := range []struct {
				name   string
				offset int
			}{
				{"contract", 6}, {"schema", 8}, {"encoding", 10},
			} {
				t.Run(item.name, func(t *testing.T) {
					frame := fixtureHex(t, goldenScopeHex)
					frame[item.offset] = 2
					_, err := DecodePhysicalScopeKey(frame)
					requireError(t, err, ErrUnsupportedVersion)
				})
			}
			t.Run("nested-scope", func(t *testing.T) {
				frame := fixtureHex(t, goldenQueryHex)
				frame[16+6] = 2
				_, err := DecodeEffectQueryKey(frame)
				requireError(t, err, ErrUnsupportedVersion)
			})
		}},
		{"IF-19", func(t *testing.T) {
			t.Run("reversed-scope-length", func(t *testing.T) {
				frame := fixtureHex(t, goldenScopeHex)
				frame[12], frame[13] = frame[13], frame[12]
				_, err := DecodePhysicalScopeKey(frame)
				requireError(t, err, ErrInvalidEncoding)
			})
			t.Run("reversed-nested-length", func(t *testing.T) {
				frame := fixtureHex(t, goldenQueryHex)
				frame[14], frame[15] = frame[15], frame[14]
				_, err := DecodeEffectQueryKey(frame)
				requireError(t, err, ErrInvalidEncoding)
			})
			t.Run("truncated", func(t *testing.T) {
				frame := fixtureHex(t, goldenScopeHex)
				_, err := DecodePhysicalScopeKey(frame[:len(frame)-1])
				requireError(t, err, ErrInvalidEncoding)
			})
		}},
		{"IF-20", func(t *testing.T) {
			for _, variant := range []struct {
				name  string
				count int
				valid bool
			}{
				{"empty-path", 0, false}, {"maximum-path", 16, true}, {"oversized-path", 17, false},
			} {
				t.Run(variant.name, func(t *testing.T) {
					path := make([]string, variant.count)
					for i := range path {
						path[i] = "a"
					}
					key, err := DecodePhysicalScopeKey(fixtureRawScope(t, "a", path))
					if variant.valid {
						requireNoError(t, err)
						requireFixtureValue(t, key.Path, path)
					} else {
						requireError(t, err, ErrInvalidEncoding)
					}
				})
			}
		}},
		{"IF-21", func(t *testing.T) {
			for _, variant := range []struct {
				name, id string
				valid    bool
			}{
				{"one-byte", "x", true}, {"64-bytes", strings.Repeat("x", 64), true},
				{"zero-bytes", "", false}, {"65-bytes", strings.Repeat("x", 65), false},
				{"trailing-hyphen", "x-", false},
			} {
				t.Run(variant.name, func(t *testing.T) {
					s, err := DecodePhysicalScopeKey(fixtureRawScope(t, variant.id, []string{"cam"}))
					if variant.valid {
						requireNoError(t, err)
						requireEqual(t, s.RealmID, variant.id)
					} else {
						requireError(t, err, ErrInvalidEncoding)
					}
				})
			}
		}},
		{"IF-22", func(t *testing.T) {
			for _, variant := range []struct {
				name, id string
			}{
				{"non-ascii", "\xc3\xa9"}, {"combining", "e\xcc\x81"},
				{"overlong", "\xc0\xaf"}, {"truncated-utf8", "\xc3"},
			} {
				t.Run(variant.name, func(t *testing.T) {
					_, err := DecodePhysicalScopeKey(fixtureRawScope(t, variant.id, []string{"cam"}))
					requireError(t, err, ErrInvalidEncoding)
				})
			}
		}},
		{"IF-23", func(t *testing.T) {
			t.Run("cleanup-with-no-parent", func(t *testing.T) {
				frame := fixtureHex(t, goldenCleanupHex)[:106]
				frame[105] = 0
				_, err := DecodeEffectQueryKey(fixtureResizeASEK(frame))
				requireError(t, err, ErrInvalidEncoding)
			})
			t.Run("acquisition-with-parent", func(t *testing.T) {
				frame := fixtureHex(t, goldenQueryHex)
				frame[102] = 1
				frame = append(append(frame, 5), "acq-1"...)
				_, err := DecodeEffectQueryKey(fixtureResizeASEK(frame))
				requireError(t, err, ErrInvalidEncoding)
			})
		}},
		{"IF-24", func(t *testing.T) {
			t.Run("unknown-presence-tag", func(t *testing.T) {
				frame := fixtureHex(t, goldenQueryHex)
				frame[102] = 2
				_, err := DecodeEffectQueryKey(frame)
				requireError(t, err, ErrInvalidEncoding)
			})
			t.Run("present-empty-parent", func(t *testing.T) {
				frame := fixtureHex(t, goldenCleanupHex)[:107]
				frame[106] = 0
				_, err := DecodeEffectQueryKey(fixtureResizeASEK(frame))
				requireError(t, err, ErrInvalidEncoding)
			})
			t.Run("missing-typed-cleanup-parent", func(t *testing.T) {
				q := goldenCleanup()
				q.OriginalAcquisitionID = ""
				_, err := q.Encode()
				requireError(t, err, ErrInvalidEncoding)
			})
		}},
		{"IF-25", func(t *testing.T) {
			for _, variant := range []struct {
				name   string
				offset int
				value  byte
			}{
				{"zero-effect-class", 89, 0}, {"unknown-effect-class", 89, 11},
				{"zero-kind", 95, 0}, {"unknown-kind", 95, 4},
			} {
				t.Run(variant.name, func(t *testing.T) {
					frame := fixtureHex(t, goldenQueryHex)
					frame[variant.offset] = variant.value
					_, err := DecodeEffectQueryKey(frame)
					requireError(t, err, ErrInvalidEncoding)
				})
			}
		}},
		{"IF-26", func(t *testing.T) {
			t.Run("scope-full-frame", func(t *testing.T) {
				raw := fixtureHex(t, goldenScopeHex)
				first, err := DecodePhysicalScopeKey(raw)
				requireNoError(t, err)
				reencoded := fixtureScopeFrame(t, first)
				requireBytes(t, reencoded, raw)
				second, err := DecodePhysicalScopeKey(bytes.Clone(reencoded))
				requireNoError(t, err)
				requireEqual(t, first.Equal(second), true)
				requireEqual(t, fmt.Sprintf("%x", sha256.Sum256(reencoded)), goldenScopeSHA256)
			})
			for _, fixture := range []struct{ name, raw, digest string }{
				{"acquisition-full-frame", goldenQueryHex, goldenQuerySHA256},
				{"cleanup-full-frame", goldenCleanupHex, goldenCleanSHA256},
			} {
				t.Run(fixture.name, func(t *testing.T) {
					raw := fixtureHex(t, fixture.raw)
					first, err := DecodeEffectQueryKey(raw)
					requireNoError(t, err)
					reencoded := fixtureQueryFrame(t, first)
					requireBytes(t, reencoded, raw)
					second, err := DecodeEffectQueryKey(bytes.Clone(reencoded))
					requireNoError(t, err)
					requireEqual(t, first.Equal(second), true)
					requireEqual(t, fmt.Sprintf("%x", sha256.Sum256(reencoded)), fixture.digest)
				})
			}
		}},
		{"IF-27", fixtureRestoreKeepsIdentity},
		{"IF-28", func(t *testing.T) {
			_, err := DecodePhysicalScopeKey(fixtureHex(t, goldenQueryHex))
			requireError(t, err, ErrKeyKindMismatch)
			_, err = DecodeEffectQueryKey(fixtureHex(t, goldenScopeHex))
			requireError(t, err, ErrKeyKindMismatch)
		}},
		{"C1-07", func(t *testing.T) {
			profile := goldenPayloadProfile()
			want := fixtureHex(t, goldenPayloadHex)
			got, err := EncodePayload(profile, goldenPayloadValues())
			requireNoError(t, err)
			requireBytes(t, got, want)
			decoded, err := DecodePayload(profile, want)
			requireNoError(t, err)
			requireFixtureValue(t, decoded, goldenPayloadValues())
			query := goldenQuery()
			comparison := CompareQueryPayload(query, query, profile,
				fixturePayloadEvidence(query, got, "registration"), fixturePayloadEvidence(query, want, "different-caller-replay"))
			requireEqual(t, comparison.Outcome, PayloadSame)
			requireEqual(t, comparison.Exact, PayloadExactEqual)
		}},
		{"C1-08", func(t *testing.T) {
			query := goldenQuery()
			first := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "registered-frame")
			second := fixtureHex(t, goldenPayloadHex)
			second[30] = 3
			candidate := fixturePayloadEvidence(query, second, "incoming-frame")
			comparison := CompareQueryPayload(query, query, goldenPayloadProfile(), first, candidate)
			requireEqual(t, comparison.Outcome, PayloadConflict)
			requireEqual(t, comparison.Exact, PayloadExactDifferent)
			requireBytes(t, first.CanonicalBytes, fixtureHex(t, goldenPayloadHex))
		}},
		{"C1-09", func(t *testing.T) {
			query := goldenQuery()
			left := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "registered-frame")
			bad := fixtureHex(t, goldenPayloadHex)
			bad[31] = 2
			right := fixturePayloadEvidence(query, bad, "noncanonical-frame")
			got := CompareQueryPayload(query, query, goldenPayloadProfile(), left, right)
			requireEqual(t, got.Outcome, PayloadUnknown)
			requireEqual(t, got.Reason, ErrPayloadNoncanonical)
			requireBytes(t, left.CanonicalBytes, fixtureHex(t, goldenPayloadHex))
		}},
		{"C1-20", func(t *testing.T) {
			query := goldenQuery()
			left := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "ledger-entry-1")
			t.Run("same-commitment-missing-bytes", func(t *testing.T) {
				right := left
				right.Ref, right.CanonicalBytes, right.Attachment = "ledger-digest-only", nil, 0
				got := CompareQueryPayload(query, query, goldenPayloadProfile(), left, right)
				requireEqual(t, got.Outcome, PayloadUnknown)
				requireEqual(t, got.Commitment, PayloadCommitmentMatch)
				requireEqual(t, got.Exact, PayloadExactUnknown)
			})
			t.Run("separate-qualified-commitment-conflict", func(t *testing.T) {
				bytes2 := fixtureHex(t, goldenPayloadHex)
				bytes2[30] = 3
				right := fixturePayloadEvidence(query, bytes2, "ledger-entry-2")
				left.CanonicalBytes, left.Attachment = nil, 0
				right.CanonicalBytes, right.Attachment = nil, 0
				got := CompareQueryPayload(query, query, goldenPayloadProfile(), left, right)
				requireEqual(t, got.Outcome, PayloadConflict)
				requireEqual(t, got.Commitment, PayloadCommitmentConflict)
			})
			t.Run("equal-digest-different-full-bytes", func(t *testing.T) {
				left := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "registered-frame")
				different := fixtureHex(t, goldenPayloadHex)
				different[30] = 3
				right := fixturePayloadEvidence(query, different, "different-frame")
				// The comparison consumes trusted digest evidence. Inject equal
				// supplied commitments without constructing a hash collision.
				right.Digest = left.Digest
				compared := CompareQueryPayload(query, query, goldenPayloadProfile(), left, right)
				requireEqual(t, compared.Exact, PayloadExactDifferent)
				requireEqual(t, compared.Commitment, PayloadCommitmentMatch)
				requireEqual(t, compared.Outcome, PayloadConflict)
			})
			for _, test := range []struct {
				name, profileID string
				qualified       bool
				want            PayloadOutcome
				commitment      PayloadCommitment
			}{
				{"qualified-alternate-profile-digest-only", "fx-2", true, PayloadConflict, PayloadCommitmentConflict},
				{"same-profile-separate-commitment-domains", "fx-1", true, PayloadUnknown, PayloadCommitmentUnknown},
				{"unqualified-alternate-profile", "fx-2", false, PayloadUnknown, PayloadCommitmentUnknown},
			} {
				t.Run(test.name, func(t *testing.T) {
					left := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "registered-digest")
					rightFrame := fixtureHex(t, goldenAbsentHex)
					copy(rightFrame[12:16], test.profileID)
					right := fixturePayloadEvidence(query, rightFrame, "received-digest")
					left.CanonicalBytes, left.Attachment = nil, PayloadAttachmentUnchecked
					right.CanonicalBytes, right.Attachment = nil, PayloadAttachmentUnchecked
					right.ProfileID, right.CommitmentDomain, right.Qualified = test.profileID, "other-commitment", test.qualified
					got := CompareQueryPayload(query, query, goldenPayloadProfile(), left, right)
					requireEqual(t, got.Outcome, test.want)
					requireEqual(t, got.Exact, PayloadExactUnknown)
					requireEqual(t, got.Commitment, test.commitment)
				})
			}
		}},
		{"C1-21", func(t *testing.T) {
			q1, q2 := goldenQuery(), goldenQuery()
			q2.OriginalResourceID = "listener-2"
			raw := fixtureHex(t, goldenPayloadHex)
			first, second := fixturePayloadEvidence(q1, raw, "first"), fixturePayloadEvidence(q2, raw, "second")
			requireEqual(t, CompareQueryPayload(q1, q2, goldenPayloadProfile(), first, second).Outcome, PayloadDistinct)
			requireEqual(t, CompareScopeOverlap(fixtureScopeSide(q1.Scope), fixtureScopeSide(q2.Scope), fixtureCatalogCut()).Relation, RelationOverlap)
			q2.VerbID = "INVALID"
			requireEqual(t, CompareQueryPayload(q1, q2, goldenPayloadProfile(), first, second).Outcome, PayloadInvalid)
		}},
		{"C1-22", fixtureASPLBounds},
		{"C1-27", fixtureOverlapContrasts},
		{"C1-28", func(t *testing.T) {
			left, second, third := fixtureScopeSide(goldenScope()), fixtureScopeSide(goldenScope()), fixtureScopeSide(goldenScope())
			second.Key.Path, third.Key.Path = []string{"cam", "02"}, []string{"cam", "03"}
			proof := fixtureScopeProof(left, second, RelationDisjoint)
			requireEqual(t, CompareScopeOverlap(left, second, fixtureCatalogCut(), proof).Relation, RelationDisjoint)
			requireEqual(t, CompareScopeOverlap(left, third, fixtureCatalogCut(), proof).Relation, RelationUnknown)
		}},
		{"C1-29", func(t *testing.T) {
			for _, adjustDeclaration := range []bool{false, true} {
				name := "length-unchanged"
				if adjustDeclaration {
					name = "declared-but-undefined-octet"
				}
				t.Run(name, func(t *testing.T) {
					frame := append(fixtureHex(t, goldenScopeHex), 0)
					if adjustDeclaration {
						fixtureResizeASEK(frame)
					}
					_, err := DecodePhysicalScopeKey(frame)
					requireError(t, err, ErrInvalidEncoding)
				})
			}
		}},
	}
}

func fixtureOverlapContrasts(t *testing.T) {
	left, right := fixtureScopeSide(goldenScope()), fixtureScopeSide(goldenScope())
	right.Key.ConflictDomainID = "rack-2"
	t.Run("qualified-overlap", func(t *testing.T) {
		p := fixtureScopeProof(left, right, RelationOverlap)
		got := CompareScopeOverlap(left, right, fixtureCatalogCut(), p)
		requireEqual(t, got.Relation, RelationOverlap)
		requireEqual(t, got.Conflict, false)
	})
	t.Run("contradictory-current-proof", func(t *testing.T) {
		positive := fixtureScopeProof(left, right, RelationOverlap)
		positive.Ref = "actual-overlap"
		negative := fixtureScopeProof(right, left, RelationDisjoint)
		negative.Ref = "reported-disjoint"
		got := CompareScopeOverlap(left, right, fixtureCatalogCut(), positive, negative)
		requireEqual(t, got.Relation, RelationUnknown)
		requireEqual(t, got.Conflict, true)
		requireFixtureValue(t, got.EvidenceRefs, []string{"actual-overlap", "reported-disjoint"})
		requireFixtureValue(t, CompareScopeOverlap(left, right, fixtureCatalogCut(), negative, positive), got)
	})
	t.Run("structural-overlap-retains-conflict", func(t *testing.T) {
		parent := fixtureScopeSide(goldenScope())
		parent.Key.Path = []string{"cam"}
		p := fixtureScopeProof(left, parent, RelationDisjoint)
		got := CompareScopeOverlap(left, parent, fixtureCatalogCut(), p)
		requireEqual(t, got.Relation, RelationOverlap)
		requireEqual(t, got.Conflict, true)
		requireFixtureValue(t, got.EvidenceRefs, []string{"pair-evidence"})
	})
}

func fixtureASPLBounds(t *testing.T) {
	profile, query := goldenPayloadProfile(), goldenQuery()
	registered := fixturePayloadEvidence(query, fixtureHex(t, goldenPayloadHex), "registered")
	for _, item := range []struct {
		name   string
		change func([]byte) []byte
		err    IdentityError
	}{
		{"extra-octet", func(b []byte) []byte { return append(b, 0) }, ErrPayloadNoncanonical},
		{"invalid-presence", func(b []byte) []byte { b[32] = 2; return b }, ErrPayloadNoncanonical},
		{"empty-plan-id", func(b []byte) []byte { b[16] = 0; return b }, ErrPayloadNoncanonical},
		{"unknown-schema", func(b []byte) []byte { b[7] = 2; return b }, ErrPayloadVersionUnsupported},
	} {
		t.Run(item.name, func(t *testing.T) {
			bad := item.change(fixtureHex(t, goldenPayloadHex))
			_, err := DecodePayload(profile, bad)
			requireError(t, err, item.err)
			compared := CompareQueryPayload(query, query, profile, registered, fixturePayloadEvidence(query, bad, "candidate"))
			requireEqual(t, compared.Outcome, PayloadUnknown)
			requireEqual(t, compared.Reason, item.err)
		})
	}
	t.Run("optional-absent", func(t *testing.T) {
		values := goldenPayloadValues()
		values[3] = PayloadValue{}
		encoded, err := EncodePayload(profile, values)
		requireNoError(t, err)
		requireBytes(t, encoded, fixtureHex(t, goldenAbsentHex))
		decoded, err := DecodePayload(profile, encoded)
		requireNoError(t, err)
		requireFixtureValue(t, decoded, values)
		compared := CompareQueryPayload(query, query, profile, registered, fixturePayloadEvidence(query, encoded, "absent"))
		requireEqual(t, compared.Exact, PayloadExactDifferent)
		requireEqual(t, compared.Outcome, PayloadConflict)
	})
	t.Run("optional-present-empty", func(t *testing.T) {
		values := goldenPayloadValues()
		values[3] = PayloadValue{Present: true}
		_, err := EncodePayload(profile, values)
		requireError(t, err, ErrPayloadNoncanonical)
		raw := fixtureHex(t, goldenAbsentHex)
		raw[32] = 1
		raw = append(raw, 0)
		binary.BigEndian.PutUint16(raw[9:11], 23)
		_, err = DecodePayload(profile, raw)
		requireError(t, err, ErrPayloadNoncanonical)
		compared := CompareQueryPayload(query, query, profile, registered, fixturePayloadEvidence(query, raw, "candidate"))
		requireEqual(t, compared.Outcome, PayloadUnknown)
	})
	for _, edge := range []struct {
		name            string
		lastFieldLength int
		valid           bool
		absentOptional  bool
	}{
		{"maximum-body-valid", 1011, true, false},
		{"maximum-body-exceeded", 1012, false, false},
		{"maximum-body-with-absent-optional", 1010, true, true},
		{"absent-optional-exceeds-maximum-body", 1011, false, true},
	} {
		t.Run(edge.name, func(t *testing.T) {
			profile := goldenPayloadProfile()
			profile.ID = "fx-b"
			profile.Fields = []PayloadField{
				{Name: "bytes-a", Kind: PayloadOctets}, {Name: "bytes-b", Kind: PayloadOctets},
				{Name: "bytes-c", Kind: PayloadOctets}, {Name: "bytes-d", Kind: PayloadOctets},
			}
			values := []PayloadValue{
				{Present: true, Octets: bytes.Repeat([]byte{'a'}, 1024)},
				{Present: true, Octets: bytes.Repeat([]byte{'b'}, 1024)},
				{Present: true, Octets: bytes.Repeat([]byte{'c'}, 1024)},
				{Present: true, Octets: bytes.Repeat([]byte{'d'}, edge.lastFieldLength)},
			}
			bodyLength := 5 + 8 + 3*1024 + edge.lastFieldLength
			if edge.absentOptional {
				profile.Fields = append(profile.Fields, PayloadField{Name: "optional", Kind: PayloadBoolean, Optional: true})
				values = append(values, PayloadValue{})
				bodyLength++
			}
			encoded, err := EncodePayload(profile, values)
			// Make the submitted decoder frame independently of the encoder.
			raw := []byte("ASPL\x00\x01\x00\x01\x00")
			raw = binary.BigEndian.AppendUint16(raw, uint16(bodyLength))
			raw = append(raw, "\x04fx-b"...)
			for _, v := range values[:4] {
				raw = binary.BigEndian.AppendUint16(raw, uint16(len(v.Octets)))
				raw = append(raw, v.Octets...)
			}
			if edge.absentOptional {
				raw = append(raw, 0)
			}
			requireEqual(t, len(raw)-11, bodyLength)
			decoded, decodeErr := DecodePayload(profile, raw)
			if edge.valid {
				requireNoError(t, err)
				requireNoError(t, decodeErr)
				requireBytes(t, encoded, raw)
				requireFixtureValue(t, decoded, values)
			} else {
				requireError(t, err, ErrPayloadNoncanonical)
				requireError(t, decodeErr, ErrPayloadNoncanonical)
				values[3].Octets = values[3].Octets[:edge.lastFieldLength-1]
				valid, validErr := EncodePayload(profile, values)
				requireNoError(t, validErr)
				left := fixturePayloadEvidence(query, valid, "registered-max")
				right := fixturePayloadEvidence(query, raw, "candidate-oversize")
				left.ProfileID, right.ProfileID = "fx-b", "fx-b"
				requireEqual(t, CompareQueryPayload(query, query, profile, left, right).Outcome, PayloadUnknown)
			}
		})
	}
}

// Result fixture adapters supply synthetic facts to the non-I/O comparator.
func rqFixtureRef(id string) EvidenceRef {
	return EvidenceRef{Authority: "result-authority", Lineage: "ledger-main", ID: id, Revision: 7}
}

func rqFixtureQualified(id string) Qualification {
	return Qualification{Applicability: EvidenceCurrent, ProofRef: id}
}

func rqFixtureDomain() OrderDomain {
	return OrderDomain{Kind: OrderSequence, Authority: "effect-order", ID: "start-ledger", Epoch: 7}
}

func rqFixtureInput(observation ObservationState) ResultQueryInput {
	binding := ResultBinding{
		Key: goldenQuery(), Payload: rqFixturePayload(), AcquisitionID: "acq-1", Boundary: "actual-effect",
		Resource: ResourceInstance{ID: "listener-1", Lineage: "resource-ledger", Generation: 3},
	}
	cut := &TargetCut{
		Binding: binding, ID: "cut-100", Revision: 7, WriterEpoch: 7, AdmissionEpoch: 2, RevocationEpoch: 6,
		Domain: rqFixtureDomain(), Position: ExactOrder(100),
	}
	in := ResultQueryInput{
		Version: 1, Binding: binding, Profile: goldenPayloadProfile(), Cut: cut,
		InquiryID: "read-1", Challenge: "challenge-1",
		ReadApplicability: AuthorityValid, EffectAuthority: AuthorityValid,
		Freshness: FreshnessCurrent, Retention: RetentionRetained,
	}
	if observation != ObservationUnknown {
		in.Lookup = &LookupEvidence{
			Version: 1,
			Binding: binding, Ref: rqFixtureRef("lookup"), Qualification: rqFixtureQualified("lookup-proof"),
			Observation: observation, InquiryID: in.InquiryID, Challenge: in.Challenge, Cut: cut,
		}
	}
	return in
}

func rqFixturePayload() []byte {
	return []byte{
		0x41, 0x53, 0x50, 0x4c, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x1d,
		0x04, 0x66, 0x78, 0x2d, 0x31, 0x06, 0x70, 0x6c, 0x61, 0x6e, 0x2d, 0x31,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02,
		0x01, 0x01, 0x06, 0x76, 0x61, 0x72, 0x2d, 0x30, 0x31,
	}
}

func rqFixtureFact(in ResultQueryInput, id string, kind EvidenceKind) EffectEvidence {
	return EffectEvidence{
		Ref: rqFixtureRef(id), Binding: in.Binding, Qualification: rqFixtureQualified("proof-" + id),
		Kind: kind, StatementID: id,
	}
}

func rqFixtureStart(in ResultQueryInput, id string, at uint64) EffectEvidence {
	fact := rqFixtureFact(in, id, EvidenceStart)
	fact.Ordering = OrderingAssertion{Domain: rqFixtureDomain(), Bounds: ExactOrder(at)}
	return fact
}

func rqFixtureEntailingTerminal(in ResultQueryInput, id string, upper uint64) EffectEvidence {
	fact := rqFixtureFact(in, id, EvidenceSucceeded)
	fact.StartRelation = StartEntailed
	fact.Ordering = OrderingAssertion{Domain: rqFixtureDomain(), Bounds: OrderBounds{HasUpper: true, Upper: upper}}
	return fact
}

func rqFixtureSameOccurrence(fact EffectEvidence, id string) EffectEvidence {
	fact.Occurrence = OccurrenceBinding{
		Authority: "effect-order", ID: id, ProofRef: "link-" + fact.Ref.ID, Evidence: fact.Ref,
	}
	return fact
}

func rqFixturePreStart(in ResultQueryInput, at uint64) EffectEvidence {
	fact := rqFixtureFact(in, "prestart", EvidencePreStartFailure)
	fact.Negative = &PreStartAssertion{
		Binding: in.Binding, Domain: rqFixtureDomain(),
		Coverage: OrderBounds{HasLower: true, Lower: 1, HasUpper: true, Upper: at},
		ProofRef: "prestart-coverage", Complete: true, Final: true,
	}
	return fact
}

func rqFixtureNoStart(in ResultQueryInput) NoStartProof {
	return NoStartProof{
		Ref: rqFixtureRef("no-start"), Cut: *in.Cut, Qualification: rqFixtureQualified("no-start-proof"),
		Obligations: NoStartObligations{
			Holders: true, OldWriterFenced: true, ExactScope: true, Complete: true,
			RestoreExternal: true, Fresh: true, Durable: true,
		},
	}
}

func rqFixtureN0Input(observation ObservationState) ResultQueryInput {
	in := rqFixtureInput(observation)
	in.NoStart = []NoStartProof{rqFixtureNoStart(in)}
	return in
}

func rqFixtureClosed(in ResultQueryInput) *ClosedEvidence {
	return &ClosedEvidence{Binding: in.Binding, Cut: *in.Cut, Qualification: rqFixtureQualified("closed-proof")}
}

func rqFixtureView(t *testing.T, out ResultQueryResult, observation ObservationState, operation OperationState) {
	t.Helper()
	requireEqual(t, out.Observation, observation)
	requireEqual(t, out.Operation, operation)
}

func rqFixtureDecision(t *testing.T, out ResultQueryResult, comparison ComparisonStatus, observation ObservationState, operation OperationState, admission AdmissionState) {
	t.Helper()
	rqFixtureView(t, out, observation, operation)
	requireEqual(t, out.Comparison, comparison)
	requireEqual(t, out.Admission, admission)
}

func rqFixtureHistory(t *testing.T, out ResultQueryResult, evidence EvidenceRef, operation OperationState) {
	t.Helper()
	for _, item := range out.History {
		if item.Ref == evidence && item.Operation == operation {
			return
		}
	}
	t.Errorf("history lacks %v / %v: %+v", evidence, operation, out.History)
}

func rqFixtureN0History(t *testing.T, out ResultQueryResult, evidence EvidenceRef) {
	t.Helper()
	for _, ref := range out.NoStartHistory {
		if ref == evidence {
			return
		}
	}
	t.Errorf("NoStart history lacks %v: %+v", evidence, out.NoStartHistory)
}

func rqFixtureActiveN0(t *testing.T, out ResultQueryResult, evidence EvidenceRef) {
	t.Helper()
	if out.ActiveNoStart == nil {
		t.Fatalf("active NoStart proof absent; expected %+v", evidence)
	}
	requireEqual(t, *out.ActiveNoStart, evidence)
	rqFixtureN0History(t, out, evidence)
}

func rqFixtureReport(t *testing.T, out ResultQueryResult, evidence EvidenceRef, disposition EvidenceDisposition) CandidateReport {
	t.Helper()
	for _, report := range out.CandidateReports {
		if report.Ref == evidence && report.Disposition == disposition {
			return report
		}
	}
	t.Fatalf("candidate reports lack %v / %v: %+v", evidence, disposition, out.CandidateReports)
	return CandidateReport{}
}

func rqFixtureEquivalent(t *testing.T, got, want ResultQueryResult) {
	t.Helper()
	requireFixtureValue(t, got, want)
}

func resultFixtureCases() []fixtureCase {
	cases := []fixtureCase{
		{"RQ-01", func(t *testing.T) {
			in := rqFixtureInput(ObservationNotFound)
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationNotFound, OperationUndetermined)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			requireEqual(t, got.ReadApplicability, AuthorityValid)
			requireEqual(t, rqFixtureReport(t, got, in.Lookup.Ref, CandidateAccepted).Reason, ReasonAcceptedEvidence)
		}},
		{"RQ-02", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationNotFound)
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationNotFound, OperationNotStarted)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
		}},
		{"RQ-03", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureFact(in, "durable-acceptance", EvidencePending)}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationPresent, OperationPending)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			requireEqual(t, got.ReadApplicability, AuthorityValid)
		}},
		{"RQ-04", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureStart(in, "actual-start", 101)}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationPresent, OperationStarted)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
		}},
		{"RQ-05", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureFact(in, "outcome-terminal", EvidenceSucceeded)}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationPresent, OperationSucceeded)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationSucceeded)
		}},
		{"RQ-06", func(t *testing.T) {
			t.Run("failure-only", func(t *testing.T) {
				in := rqFixtureInput(ObservationPresent)
				in.Evidence = []EffectEvidence{rqFixtureFact(in, "failed", EvidenceFailed)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationPresent, OperationFailed)
				requireEqual(t, got.EffectAuthority, AuthorityValid)
				requireEqual(t, len(got.NoStartHistory), 0)
			})
			t.Run("prestart-and-independent-cut", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationPresent, OperationFailed)
				rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationFailed)
				rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
			})
		}},
		{"RQ-07", func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			in.EffectAuthority, in.ReadApplicability = AuthorityUnverified, AuthorityUnverified
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.EffectAuthority, AuthorityUnverified)
			requireEqual(t, got.ReadApplicability, AuthorityUnverified)
		}},
		{"RQ-08", func(t *testing.T) {
			for _, tc := range []struct {
				name         string
				read, effect AuthorityState
			}{
				{"read-expired", AuthorityExpired, AuthorityValid},
				{"effect-expired", AuthorityValid, AuthorityExpired},
				{"both-expired", AuthorityExpired, AuthorityExpired},
			} {
				t.Run(tc.name, func(t *testing.T) {
					in := rqFixtureInput(ObservationPresent)
					in.ReadApplicability, in.EffectAuthority = tc.read, tc.effect
					outcome := rqFixtureFact(in, "retained-success", EvidenceSucceeded)
					outcome.Qualification.Applicability = EvidenceHistorical
					in.Evidence = []EffectEvidence{outcome}
					got := EvaluateResultQuery(in)
					requireEqual(t, got.ReadApplicability, tc.read)
					requireEqual(t, got.EffectAuthority, tc.effect)
					requireEqual(t, got.Retention, RetentionRetained)
					rqFixtureHistory(t, got, outcome.Ref, OperationSucceeded)
					if tc.read == AuthorityExpired {
						requireEqual(t, got.Observation, ObservationUnknown)
					} else {
						requireEqual(t, got.Observation, ObservationPresent)
					}
				})
			}
		}},
		{"RQ-09", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.EffectAuthority = AuthorityRevoked
			start := rqFixtureStart(in, "started-before-revocation", 99)
			start.Qualification.Applicability = EvidenceHistorical
			in.Evidence = []EffectEvidence{start}
			got := EvaluateResultQuery(in)
			requireEqual(t, got.ReadApplicability, AuthorityValid)
			requireEqual(t, got.EffectAuthority, AuthorityRevoked)
			rqFixtureHistory(t, got, start.Ref, OperationStarted)
		}},
		{"RQ-10", func(t *testing.T) {
			in := rqFixtureInput(ObservationNotFound)
			in.Lookup.Ref = rqFixtureRef("primary-result-miss")
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationNotFound, OperationUndetermined)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			requireEqual(t, len(got.NoStartHistory), 0)
			requireEqual(t, rqFixtureReport(t, got, in.Lookup.Ref, CandidateAccepted).Reason, ReasonAcceptedEvidence)
			for _, test := range []struct {
				name        string
				change      func(*LookupEvidence)
				disposition EvidenceDisposition
				reason      ResultReason
			}{
				{"lookup-version-missing", func(reply *LookupEvidence) { reply.Version = 0 }, CandidateRejected, ReasonRejectedEvidence},
				{"lookup-version-unsupported", func(reply *LookupEvidence) { reply.Version = 2 }, CandidateRejected, ReasonRejectedEvidence},
				{"lookup-cut-missing", func(reply *LookupEvidence) { reply.Cut = nil }, CandidateRejected, ReasonRejectedEvidence},
				{"lookup-cut-not-current", func(reply *LookupEvidence) {
					other := *reply.Cut
					other.Revision++
					reply.Cut = &other
				}, CandidateUnverified, ReasonUnverified},
			} {
				t.Run(test.name, func(t *testing.T) {
					probe := in
					reply := *in.Lookup
					test.change(&reply)
					probe.Lookup = &reply
					assessed := EvaluateResultQuery(probe)
					rqFixtureView(t, assessed, ObservationUnknown, OperationUndetermined)
					requireEqual(t, assessed.EffectAuthority, AuthorityValid)
					requireEqual(t, assessed.ReadApplicability, AuthorityValid)
					requireEqual(t, rqFixtureReport(t, assessed, reply.Ref, test.disposition).Reason, test.reason)
				})
			}
		}},
		{"RQ-11", func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			in.Binding.Boundary = "owner-registration"
			in.Cut.Binding = in.Binding
			in.EffectAuthority, in.ReadApplicability = AuthorityUnverified, AuthorityUnverified
			t.Run("register-response-lost", func(t *testing.T) {
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
				requireEqual(t, got.EffectAuthority, AuthorityUnverified)
			})
			t.Run("durable-registration-recovered", func(t *testing.T) {
				in.ReadApplicability = AuthorityValid
				in.Lookup = &LookupEvidence{
					Version: 1,
					Binding: in.Binding, Ref: rqFixtureRef("registration-readback"), Qualification: rqFixtureQualified("read-proof"),
					Observation: ObservationPresent, InquiryID: in.InquiryID, Challenge: in.Challenge, Cut: in.Cut,
				}
				in.Evidence = []EffectEvidence{rqFixtureFact(in, "durable-registration", EvidencePending)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationPresent, OperationPending)
				requireEqual(t, got.EffectAuthority, AuthorityUnverified)
			})
		}},
		{"RQ-12", func(t *testing.T) {
			intent := rqFixtureInput(ObservationPresent)
			intent.Binding.Boundary = "intent-store"
			intent.Cut.Binding, intent.Lookup.Binding = intent.Binding, intent.Binding
			rqFixtureView(t, EvaluateResultQuery(intent), ObservationPresent, OperationUndetermined)

			actual := rqFixtureInput(ObservationUnknown)
			actual.Lookup = intent.Lookup
			rqFixtureView(t, EvaluateResultQuery(actual), ObservationUnknown, OperationUndetermined)
		}},
		{"RQ-13", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureFact(in, "accepted-claim-held", EvidencePending)}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationPresent, OperationPending)
			requireEqual(t, got.EffectAuthority, AuthorityValid)
			in.NoStart = []NoStartProof{rqFixtureNoStart(in)}
			got = EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationPresent, OperationNotStarted)
			rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationPending)
			rqFixtureN0History(t, got, in.NoStart[0].Ref)
			target := fixtureStateEffect(in.Binding.Key, "cut-q1")
			retry := AssessRetry(RetryInput{
				Original: target, Requested: target, Status: got.Comparison, Operation: got.Operation,
				Attempt: AttemptConsumed, NoStartRef: in.NoStart[0].Ref.ID, ConsumptionRef: "consumed-claim",
			})
			requireEqual(t, retry.Eligible, false)
		}},
		{"RQ-14", func(t *testing.T) {
			t.Run("result-unavailable", func(t *testing.T) {
				in := rqFixtureInput(ObservationUnknown)
				in.Evidence = []EffectEvidence{rqFixtureStart(in, "durable-actual-start", 99)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationUnknown, OperationStarted)
				rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationStarted)
			})
			t.Run("authoritative-result-miss", func(t *testing.T) {
				in := rqFixtureInput(ObservationNotFound)
				in.Evidence = []EffectEvidence{rqFixtureStart(in, "physical-start-before-save", 99)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationNotFound, OperationStarted)
				rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationStarted)
			})
			t.Run("no-actual-start-proof", func(t *testing.T) {
				rqFixtureView(t, EvaluateResultQuery(rqFixtureInput(ObservationUnknown)), ObservationUnknown, OperationUndetermined)
			})
		}},
		{"RQ-15", func(t *testing.T) {
			in := rqFixtureInput(ObservationNotFound)
			in.Lookup.Qualification.Applicability = EvidenceUnverified
			in.Lookup.Ref.Lineage = "restored-ledger"
			rqFixtureView(t, EvaluateResultQuery(in), ObservationUnknown, OperationUndetermined)
			old := rqFixtureStart(in, "before-snapshot", 99)
			old.Qualification.Applicability = EvidenceHistorical
			in.Evidence = []EffectEvidence{old}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			rqFixtureHistory(t, got, old.Ref, OperationStarted)
		}},
		{"RQ-16", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Retention = RetentionExpired
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.Retention, RetentionExpired)
			requireEqual(t, got.ReadApplicability, AuthorityValid)
			old := rqFixtureFact(in, "independent-history", EvidenceSucceeded)
			old.Qualification.Applicability = EvidenceHistorical
			in.Evidence = []EffectEvidence{old}
			got = EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			rqFixtureHistory(t, got, old.Ref, OperationSucceeded)
		}},
		{"RQ-17", func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			old := rqFixtureStart(in, "previously-admitted-fact", 99)
			old.Qualification.Applicability = EvidenceHistorical
			late := rqFixtureFact(in, "late-old-writer", EvidenceSucceeded)
			late.Ref.Lineage = "superseded-ledger"
			late.Ref.Revision = 999
			for _, tc := range []struct {
				name     string
				supplied EvidenceApplicability
				want     EvidenceDisposition
			}{
				{"positively-excluded", EvidenceRejected, CandidateRejected},
				{"unverified", EvidenceUnverified, CandidateUnverified},
			} {
				t.Run(tc.name, func(t *testing.T) {
					late.Qualification.Applicability = tc.supplied
					in.Evidence = []EffectEvidence{late, old}
					got := EvaluateResultQuery(in)
					rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
					rqFixtureHistory(t, got, old.Ref, OperationStarted)
					rqFixtureReport(t, got, late.Ref, tc.want)
				})
			}
		}},
		{"RQ-18", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			past := rqFixtureFact(in, "current-success", EvidenceSucceeded)
			first := rqFixtureFact(in, "earlier-accepted", EvidencePending)
			first.Qualification.Applicability = EvidenceHistorical
			in.Evidence = []EffectEvidence{first, past}
			want := EvaluateResultQuery(in)
			rqFixtureView(t, want, ObservationPresent, OperationSucceeded)
			requireEqual(t, len(want.History), 2)
			in.Evidence = []EffectEvidence{past, first, past}
			rqFixtureEquivalent(t, EvaluateResultQuery(in), want)
		}},
		{"RQ-19", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			left := rqFixtureFact(in, "terminal-a", EvidenceSucceeded)
			right := rqFixtureFact(in, "terminal-b", EvidenceFailed)
			in.Evidence = []EffectEvidence{left, right}
			t.Run("held", func(t *testing.T) {
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
				rqFixtureHistory(t, got, left.Ref, OperationSucceeded)
				rqFixtureHistory(t, got, right.Ref, OperationFailed)
			})
			t.Run("preserve-independent-closed", func(t *testing.T) {
				in.Closed = rqFixtureClosed(in)
				rqFixtureDecision(t, EvaluateResultQuery(in), ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionClosed)
			})
		}},
		{"RQ-20", func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			left := rqFixtureFact(in, "ledger-a", EvidenceSucceeded)
			right := rqFixtureFact(in, "ledger-b", EvidenceSucceeded)
			left.Ref.Revision = 9
			right.Ref.Lineage, right.Ref.Revision = "ledger-other", 999
			left.Qualification.Applicability, right.Qualification.Applicability = EvidenceHistorical, EvidenceHistorical
			in.Evidence = []EffectEvidence{left, right}
			got := EvaluateResultQuery(in)
			rqFixtureDecision(t, got, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
			rqFixtureHistory(t, got, left.Ref, OperationSucceeded)
			rqFixtureHistory(t, got, right.Ref, OperationSucceeded)
		}},
		{"RQ-21", func(t *testing.T) {
			in := rqFixtureInput(ObservationNotFound)
			in.Evidence = []EffectEvidence{rqFixtureFact(in, "terminal-before-miss", EvidenceSucceeded)}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationNotFound, OperationSucceeded)
			rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationSucceeded)
		}},
		{"RQ-22", func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				missing func(*NoStartObligations)
			}{
				{"holders", func(o *NoStartObligations) { o.Holders = false }},
				{"old-writer-fence", func(o *NoStartObligations) { o.OldWriterFenced = false }},
				{"exact-scope", func(o *NoStartObligations) { o.ExactScope = false }},
				{"completeness", func(o *NoStartObligations) { o.Complete = false }},
				{"restore-external", func(o *NoStartObligations) { o.RestoreExternal = false }},
				{"freshness", func(o *NoStartObligations) { o.Fresh = false }},
				{"durable-readback", func(o *NoStartObligations) { o.Durable = false }},
			} {
				t.Run(tc.name, func(t *testing.T) {
					in := rqFixtureN0Input(ObservationNotFound)
					tc.missing(&in.NoStart[0].Obligations)
					got := EvaluateResultQuery(in)
					rqFixtureView(t, got, ObservationNotFound, OperationUndetermined)
					requireEqual(t, got.Admission, AdmissionHeld)
					requireEqual(t, got.ActiveNoStart == nil, true)
				})
			}
		}},
		{"RQ-23", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationUnknown)
			old := rqFixtureFact(in, "past-pending", EvidencePending)
			old.Qualification.Applicability = EvidenceHistorical
			at := uint64(1000)
			in.NoStart[0].ExpiresAt = &at
			in.Now, in.Evidence = &at, []EffectEvidence{old}
			got := EvaluateResultQuery(in)
			requireEqual(t, got.Operation, OperationUndetermined)
			rqFixtureHistory(t, got, old.Ref, OperationPending)
			rqFixtureN0History(t, got, in.NoStart[0].Ref)
			requireEqual(t, got.ActiveNoStart == nil, true)
		}},
		{"RQ-24", func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			for _, tc := range []struct {
				id, boundary string
				keyChanged   bool
			}{
				{"cp-dispatch-ack", "cp-dispatch", false},
				{"worker-local-stop", "worker-local-stop", false},
				{"different-key", in.Binding.Boundary, true},
			} {
				t.Run(tc.id, func(t *testing.T) {
					fact := rqFixtureFact(in, tc.id, EvidenceSucceeded)
					fact.Binding.Boundary = tc.boundary
					if tc.keyChanged {
						fact.Binding.Key = rqAnotherAttempt(in.Binding.Key)
					}
					in.Evidence = []EffectEvidence{fact}
					rqFixtureView(t, EvaluateResultQuery(in), ObservationUnknown, OperationUndetermined)
				})
			}
		}},
		{"RQ-25", func(t *testing.T) {
			t.Run("wrong-binding-independent-authority", func(t *testing.T) {
				in := rqFixtureInput(ObservationUnknown)
				in.EffectAuthority, in.ReadApplicability = AuthorityValid, AuthorityValid
				fact := rqFixtureFact(in, "wrong-result-binding", EvidenceSucceeded)
				fact.Binding.Boundary = "other-effect-point"
				in.Evidence = []EffectEvidence{fact}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
				requireEqual(t, rqFixtureReport(t, got, fact.Ref, CandidateRejected).Reason, ReasonWrongBinding)
				requireEqual(t, got.EffectAuthority, AuthorityValid)
				requireEqual(t, got.ReadApplicability, AuthorityValid)
				requireEqual(t, got.Admission, AdmissionHeld)
			})
			in := rqFixtureInput(ObservationUnknown)
			in.EffectAuthority = AuthorityMismatch
			fact := rqFixtureFact(in, "wrong-route", EvidenceSucceeded)
			fact.Binding.Boundary = "other-effect-point"
			in.Evidence = []EffectEvidence{fact}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.EffectAuthority, AuthorityMismatch)
			rqFixtureReport(t, got, fact.Ref, CandidateRejected)

			in.EffectAuthority = AuthorityUnverified
			fact.Qualification.Applicability = EvidenceUnverified
			in.Evidence = []EffectEvidence{fact}
			got = EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.EffectAuthority, AuthorityUnverified)
		}},
		{"RQ-26", func(t *testing.T) {
			for _, tc := range []struct {
				name         string
				lower, upper uint64
				comparison   ComparisonStatus
				obs          ObservationState
				op           OperationState
			}{
				{"before", 99, 99, ComparisonConflict, ObservationUnknown, OperationUndetermined},
				{"at", 100, 100, ComparisonConflict, ObservationUnknown, OperationUndetermined},
				{"after", 101, 101, ComparisonCoherent, ObservationPresent, OperationStarted},
				{"straddles", 99, 101, ComparisonUnknown, ObservationUnknown, OperationUndetermined},
			} {
				t.Run(tc.name, func(t *testing.T) {
					in := rqFixtureN0Input(ObservationPresent)
					start := rqFixtureStart(in, "started", tc.lower)
					start.Ordering.Bounds.Upper = tc.upper
					in.Evidence = []EffectEvidence{start}
					got := EvaluateResultQuery(in)
					rqFixtureDecision(t, got, tc.comparison, tc.obs, tc.op, AdmissionHeld)
					rqFixtureHistory(t, got, start.Ref, OperationStarted)
					rqFixtureN0History(t, got, in.NoStart[0].Ref)
					in.Closed = rqFixtureClosed(in)
					rqFixtureDecision(t, EvaluateResultQuery(in), tc.comparison, tc.obs, tc.op, AdmissionClosed)
				})
			}
			t.Run("different-incarnation-proof", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				in.NoStart[0].Cut.Binding.Resource.Generation++
				in.Evidence = []EffectEvidence{rqFixtureStart(in, "started", 99)}
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationStarted, AdmissionHeld)
				rqFixtureReport(t, got, in.NoStart[0].Ref, CandidateRejected)
				requireEqual(t, got.ActiveNoStart == nil, true)
			})
		}},
		{"RQ-27", func(t *testing.T) {
			t.Run("version", func(t *testing.T) {
				in := rqFixtureInput(ObservationPresent)
				in.Version = 2
				requireEqual(t, EvaluateResultQuery(in).Comparison, ComparisonInvalid)
			})
			t.Run("required-binding", func(t *testing.T) {
				in := rqFixtureInput(ObservationPresent)
				in.Binding.Boundary = ""
				requireEqual(t, EvaluateResultQuery(in).Comparison, ComparisonInvalid)
			})
		}},
		{"RQ-28", func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.ReadApplicability = AuthorityRevoked
			old := rqFixtureFact(in, "retained-success", EvidenceSucceeded)
			old.Qualification.Applicability = EvidenceHistorical
			in.Evidence = []EffectEvidence{old}
			got := EvaluateResultQuery(in)
			requireEqual(t, got.Observation, ObservationUnknown)
			requireEqual(t, got.ReadApplicability, AuthorityRevoked)
			rqFixtureHistory(t, got, old.Ref, OperationSucceeded)
			t.Run("qualified-current-read-retains-independent-history", func(t *testing.T) {
				target := fixtureStateEffect(in.Binding.Key, in.Cut.ID)
				read := fixtureStateRead(target, ActionResultRead)
				assessed := AssessRead(read)
				requireStateRead(t, assessed, AuthorityValid, QueryAllowReadOnly, true)
				in.ReadApplicability = assessed.Authority
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationPresent, OperationUndetermined)
				requireEqual(t, got.EffectAuthority, AuthorityValid)
				requireEqual(t, got.Admission, AdmissionHeld)
				rqFixtureHistory(t, got, old.Ref, OperationSucceeded)
			})
		}},
	}
	return append(cases, resultTimingFixtureCases()...)
}

func rqSameStarts(at, upper uint64) ResultQueryInput {
	in := rqFixtureN0Input(ObservationPresent)
	in.Evidence = []EffectEvidence{
		rqFixtureSameOccurrence(rqFixtureStart(in, "direct-start", at), "physical-a"),
		rqFixtureSameOccurrence(rqFixtureEntailingTerminal(in, "terminal", upper), "physical-a"),
	}
	return in
}

func rqBridge(start EffectEvidence, bounds OrderBounds) *OrderingBridge {
	return &OrderingBridge{Evidence: start.Ref, Source: start.Ordering.Domain,
		Target: rqFixtureDomain(), Bounds: bounds, ProofRef: "verified-order-bridge"}
}

func rqCheckA02(t *testing.T, in ResultQueryInput, status ComparisonStatus, obs ObservationState, op OperationState, admission AdmissionState) {
	t.Helper()
	got := EvaluateResultQuery(in)
	rqFixtureDecision(t, got, status, obs, op, admission)
	rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationFailed)
	rqFixtureHistory(t, got, in.Evidence[1].Ref, OperationStarted)
	requireEqual(t, got.ActiveNoStart == nil, true)
	if status == ComparisonUnknown {
		requireEqual(t, got.Reason, ReasonPreStartUnknown)
	}
	if status == ComparisonConflict {
		requireEqual(t, got.Reason, ReasonPreStartConflict)

		target := fixtureStateEffect(in.Binding.Key, in.Cut.ID)
		retry := RetryInput{
			Original: target, Requested: target, Status: ComparisonCoherent,
			Operation: OperationNotStarted, Attempt: AttemptUnconsumed,
			NoStartRef: "independent-retry-no-start", ConsumptionRef: "unused-slot",
			PolicyRef: "retry-policy", FenceRef: "verified-fence", SamePointRef: "same-point",
			Authorization: fixtureStateAuthority(RoleExecution, target, ActionStart, ""),
			Admission:     fixtureStateAdmission(target),
		}
		requireEqual(t, AssessRetry(retry).Eligible, true)
		conflict := retry
		conflict.Status, conflict.Operation = got.Comparison, got.Operation
		requireEqual(t, AssessRetry(conflict), RetryAssessment{Reason: StateReasonRetryMissing})
		retry.Attempt = AttemptConsumed
		requireEqual(t, AssessRetry(retry), RetryAssessment{Reason: StateReasonRetryConsumed})
	}
}

func resultTimingFixtureCases() []fixtureCase {
	return []fixtureCase{
		{"C1-01", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureStart(in, "started-before-cut", 99)}
			got := EvaluateResultQuery(in)
			rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
			rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationStarted)
			rqFixtureN0History(t, got, in.NoStart[0].Ref)
		}},
		{"C1-02", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureStart(in, "started-at-cut", 100)}
			in.Closed = rqFixtureClosed(in)
			got := EvaluateResultQuery(in)
			rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionClosed)
			rqFixtureN0History(t, got, in.NoStart[0].Ref)
		}},
		{"C1-03", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationPresent)
			in.Evidence = []EffectEvidence{rqFixtureStart(in, "started-after-cut", 101)}
			got := EvaluateResultQuery(in)
			rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationStarted, AdmissionHeld)
			rqFixtureN0History(t, got, in.NoStart[0].Ref)
			requireEqual(t, got.ActiveNoStart == nil, true)
		}},
		{"C1-04", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationPresent)
			start := rqFixtureStart(in, "started-other-domain", 101)
			start.Ordering.Domain.ID = "previous-writer-sequence"
			in.Evidence = []EffectEvidence{start}
			got := EvaluateResultQuery(in)
			rqFixtureDecision(t, got, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
			rqFixtureHistory(t, got, start.Ref, OperationStarted)
		}},
		{"C1-05", rqPreStartCases},
		{"C1-06", func(t *testing.T) {
			t.Run("terminal-only-proven-before", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				in.Evidence = []EffectEvidence{rqFixtureEntailingTerminal(in, "terminal", 99)}
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
				rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationSucceeded)
				rqFixtureN0History(t, got, in.NoStart[0].Ref)
			})
		}},
		{"C1-16", func(t *testing.T) {
			t.Run("failure-does-not-locate-start", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				failed := rqFixtureFact(in, "possible-start", EvidenceFailed)
				failed.StartRelation = StartPossible
				in.Evidence = []EffectEvidence{failed}
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
				rqFixtureHistory(t, got, failed.Ref, OperationFailed)
			})
			t.Run("terminal-only-unordered", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				in.Evidence = []EffectEvidence{rqFixtureEntailingTerminal(in, "terminal", 110)}
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
				rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationSucceeded)
				rqFixtureN0History(t, got, in.NoStart[0].Ref)
			})
		}},
		{"C1-17", func(t *testing.T) {
			for _, variant := range []string{"other-origin", "unqualified-issuer"} {
				t.Run(variant, func(t *testing.T) {
					in := rqFixtureN0Input(ObservationNotFound)
					fact := rqFixtureFact(in, "invalid-candidate", EvidenceSucceeded)
					if variant == "other-origin" {
						fact.Binding.Key = rqAnotherAttempt(in.Binding.Key)
					} else {
						fact.Qualification.Applicability = EvidenceRejected
					}
					in.Evidence = []EffectEvidence{fact}
					got := EvaluateResultQuery(in)
					rqFixtureView(t, got, ObservationNotFound, OperationNotStarted)
					rqFixtureReport(t, got, fact.Ref, CandidateRejected)
					rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
				})
			}
		}},
		{"C1-18", func(t *testing.T) {
			in := rqFixtureN0Input(ObservationUnknown)
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationNotStarted)
			rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
			in.NoStart[0].Obligations.Durable = false
			got = EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.ActiveNoStart, nil)
		}},
		{"C1-19", rqAggregationCases},
		{"C1-35", func(t *testing.T) {
			t.Run("local-api-error", func(t *testing.T) {
				in := rqFixtureInput(ObservationUnknown)
				local := rqFixtureFact(in, "process-api-error", EvidenceFailed)
				local.Binding.Boundary = "process-api"
				in.Evidence = []EffectEvidence{local}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
				rqFixtureReport(t, got, local.Ref, CandidateRejected)
			})
			t.Run("real-prestart-and-no-start-proof", func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98)}
				got := EvaluateResultQuery(in)
				rqFixtureView(t, got, ObservationPresent, OperationFailed)
				rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
			})
		}},
	}
}

func rqPreStartCases(t *testing.T) {
	t.Run("no-n0-failed", func(t *testing.T) {
		in := rqFixtureInput(ObservationPresent)
		in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98)}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationFailed, AdmissionHeld)
		requireEqual(t, got.Reason, ReasonPreStartTerminal)
		requireEqual(t, got.ActiveNoStart == nil, true)
	})
	t.Run("independent-n0-compatible", func(t *testing.T) {
		in := rqFixtureN0Input(ObservationPresent)
		in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98)}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationFailed, AdmissionHeld)
		rqFixtureActiveN0(t, got, in.NoStart[0].Ref)
	})
	for _, tc := range []struct {
		name string
		at   uint64
	}{
		{"same-attempt-contradiction", 97}, {"same-attempt-inclusive-edge", 98},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			in.Closed = rqFixtureClosed(in)
			in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98), rqFixtureStart(in, "start", tc.at)}
			rqCheckA02(t, in, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionClosed)
		})
	}
	t.Run("incomparable", func(t *testing.T) {
		in := rqFixtureInput(ObservationPresent)
		start := rqFixtureStart(in, "other-sequence", 97)
		start.Ordering.Domain.ID = "writer-sequence-2"
		in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98), start}
		rqCheckA02(t, in, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
	})
	t.Run("separate-attempt", func(t *testing.T) {
		in := rqFixtureInput(ObservationPresent)
		start := rqFixtureStart(in, "start-other-attempt", 97)
		start.Binding.Key = rqAnotherAttempt(in.Binding.Key)
		in.Evidence = []EffectEvidence{rqFixturePreStart(in, 98), start}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationFailed, AdmissionHeld)
		rqFixtureReport(t, got, start.Ref, CandidateRejected)
	})
	t.Run("ordinary-failure", func(t *testing.T) {
		in := rqFixtureInput(ObservationPresent)
		ordinary := rqFixtureFact(in, "ordinary-failure", EvidenceFailed)
		in.Evidence = []EffectEvidence{ordinary, rqFixtureStart(in, "start", 97)}
		rqCheckA02(t, in, ComparisonCoherent, ObservationPresent, OperationFailed, AdmissionHeld)
		requireEqual(t, EvaluateResultQuery(in).Reason, ReasonTerminalFailure)
	})
	t.Run("later-start-fenced", func(t *testing.T) {
		in := rqFixtureInput(ObservationPresent)
		failed := rqFixturePreStart(in, 98)
		fence := OrderBounds{HasLower: true, Lower: 98, HasUpper: true, Upper: 100}
		failed.Negative.FenceThrough = &fence
		failed.Negative.FenceQualification = rqFixtureQualified("fence-proof")
		in.Evidence = []EffectEvidence{failed, rqFixtureStart(in, "later-start", 100)}
		rqCheckA02(t, in, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		got := EvaluateResultQuery(in)
		var fences []PreStartFence
		for _, fact := range got.History {
			if fact.Ref == failed.Ref {
				fences = fact.PreStartFences
			}
		}
		requireFixtureValue(t, fences, []PreStartFence{{Bounds: fence, Qualification: rqFixtureQualified("fence-proof")}})
	})
	for _, test := range []struct {
		name     string
		fenceEnd uint64
		want     ComparisonStatus
	}{
		{"range-fully-covered-across-failure-and-fence", 100, ComparisonConflict},
		{"range-partly-outside-failure-and-fence", 99, ComparisonUnknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := rqFixtureInput(ObservationPresent)
			failed := rqFixturePreStart(in, 98)
			fence := OrderBounds{HasLower: true, Lower: 98, HasUpper: true, Upper: test.fenceEnd}
			failed.Negative.FenceThrough = &fence
			failed.Negative.FenceQualification = rqFixtureQualified("contiguous-fence")
			start := rqFixtureStart(in, "start-range", 97)
			start.Ordering.Bounds = OrderBounds{HasLower: true, Lower: 97, HasUpper: true, Upper: 100}
			in.Evidence = []EffectEvidence{failed, start}
			rqCheckA02(t, in, test.want, ObservationUnknown, OperationUndetermined, AdmissionHeld)
			got := EvaluateResultQuery(in)
			for _, fact := range got.History {
				if fact.Ref == failed.Ref {
					requireFixtureValue(t, fact.PreStartProofRefs, []string{"prestart-coverage"})
					requireFixtureValue(t, fact.PreStartFences, []PreStartFence{{Bounds: fence, Qualification: rqFixtureQualified("contiguous-fence")}})
				}
			}
		})
	}
	t.Run("later-start-outside-qualified-fence", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			hasFence bool
		}{{"no-fence", false}, {"end-before-start", true}} {
			t.Run(tc.name, func(t *testing.T) {
				in := rqFixtureInput(ObservationPresent)
				failed := rqFixturePreStart(in, 98)
				if tc.hasFence {
					fence := OrderBounds{HasLower: true, Lower: 98, HasUpper: true, Upper: 99}
					failed.Negative.FenceThrough = &fence
					failed.Negative.FenceQualification = rqFixtureQualified("short-fence-proof")
				}
				in.Evidence = []EffectEvidence{failed, rqFixtureStart(in, "later-start", 100)}
				rqCheckA02(t, in, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
			})
		}
	})
}

func rqAggregationCases(t *testing.T) {
	t.Run("bridge-variants", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			hasMapping bool
			bounds     OrderBounds
			want       ComparisonStatus
		}{
			{"before", true, OrderBounds{HasLower: true, Lower: 97, HasUpper: true, Upper: 99}, ComparisonConflict},
			{"missing", false, OrderBounds{}, ComparisonUnknown},
			{"crossing", true, OrderBounds{HasLower: true, Lower: 99, HasUpper: true, Upper: 101}, ComparisonUnknown},
		} {
			t.Run(tc.name, func(t *testing.T) {
				in := rqFixtureN0Input(ObservationPresent)
				start := rqFixtureStart(in, "previous-writer", 301)
				start.Ordering.Domain.ID, start.Ordering.Domain.Epoch = "old-sequence", 6
				if tc.hasMapping {
					start.Ordering.Bridge = rqBridge(start, tc.bounds)
				}
				in.Evidence = []EffectEvidence{start}
				got := EvaluateResultQuery(in)
				rqFixtureDecision(t, got, tc.want, ObservationUnknown, OperationUndetermined, AdmissionHeld)
				rqFixtureHistory(t, got, start.Ref, OperationStarted)
			})
		}
	})
	t.Run("same-after", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonCoherent, ObservationPresent, OperationSucceeded, AdmissionHeld)
		requireEqual(t, len(got.StartCandidates), 1)
		candidate := got.StartCandidates[0]
		requireEqual(t, candidate.OccurrenceAuthority, "effect-order")
		requireEqual(t, candidate.OccurrenceID, "physical-a")
		requireEqual(t, candidate.Proven, true)
		requireEqual(t, candidate.Contradictory, false)
		requireFixtureValue(t, candidate.Bounds, []DomainBounds{{
			Domain: rqFixtureDomain(),
			Bounds: OrderBounds{HasLower: true, Lower: 101, HasUpper: true, Upper: 101},
		}})
		requireFixtureValue(t, candidate.Evidence, []EvidenceRef{in.Evidence[0].Ref, in.Evidence[1].Ref})
		requireFixtureValue(t, candidate.OccurrenceProofs, []OccurrenceBinding{in.Evidence[0].Occurrence, in.Evidence[1].Occurrence})
		rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationStarted)
		rqFixtureHistory(t, got, in.Evidence[1].Ref, OperationSucceeded)
		rqFixtureN0History(t, got, in.NoStart[0].Ref)
		requireEqual(t, got.ActiveNoStart == nil, true)
	})
	t.Run("same-at", func(t *testing.T) {
		in := rqSameStarts(100, 110)
		in.Closed = rqFixtureClosed(in)
		rqFixtureDecision(t, EvaluateResultQuery(in), ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionClosed)
	})
	t.Run("same-before", func(t *testing.T) {
		rqFixtureDecision(t, EvaluateResultQuery(rqSameStarts(99, 110)), ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
	})
	t.Run("unlinked-candidate", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		in.Evidence[1].Occurrence = OccurrenceBinding{}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		rqFixtureHistory(t, got, in.Evidence[0].Ref, OperationStarted)
		rqFixtureHistory(t, got, in.Evidence[1].Ref, OperationSucceeded)
	})
	t.Run("contradictory-bounds", func(t *testing.T) {
		in := rqSameStarts(101, 99)
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		requireEqual(t, got.Reason, ReasonOccurrenceConflict)
	})
	t.Run("unbridged", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		in.Evidence[0].Ordering.Domain.ID = "unmapped-sequence"
		rqFixtureDecision(t, EvaluateResultQuery(in), ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
	})
	t.Run("exact-duplicate", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		want := EvaluateResultQuery(in)
		in.Evidence = append(in.Evidence, in.Evidence...)
		in.NoStart = append(in.NoStart, in.NoStart...)
		rqFixtureEquivalent(t, EvaluateResultQuery(in), want)
	})
	t.Run("same-no-start-ref-different-cuts", func(t *testing.T) {
		in := rqFixtureN0Input(ObservationPresent)
		current := in.NoStart[0]
		competing := current
		competing.Cut.ID = "cut-competing"
		competing.Qualification = rqFixtureQualified("competing-no-start-proof")
		in.NoStart = []NoStartProof{competing, current}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		requireEqual(t, got.Reason, ReasonConflictingProofs)
		requireEqual(t, got.ActiveNoStart == nil, true)
		rqFixtureN0History(t, got, current.Ref)
		requireFixtureValue(t, got.NoStartStatements, []NoStartHistoryEntry{
			{Ref: current.Ref, Cut: current.Cut, Current: true, Qualifications: []Qualification{current.Qualification}},
			{Ref: competing.Ref, Cut: competing.Cut, Qualifications: []Qualification{competing.Qualification}},
		})
		in.NoStart = []NoStartProof{current, competing, current}
		rqFixtureEquivalent(t, EvaluateResultQuery(in), got)
	})
	t.Run("reordered", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		want := EvaluateResultQuery(in)
		in.Evidence[0], in.Evidence[1] = in.Evidence[1], in.Evidence[0]
		rqFixtureEquivalent(t, EvaluateResultQuery(in), want)
	})
	t.Run("conflicting-ref", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		other := in.Evidence[0]
		other.Ordering.Bounds.Upper = 103
		in.Evidence = append(in.Evidence, other)
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		var bounds []OrderBounds
		for _, fact := range got.History {
			if fact.Ref == other.Ref {
				bounds = append(bounds, fact.Ordering.Bounds)
			}
		}
		requireFixtureValue(t, bounds, []OrderBounds{
			{HasLower: true, Lower: 101, HasUpper: true, Upper: 101},
			{HasLower: true, Lower: 101, HasUpper: true, Upper: 103},
		})
	})
	t.Run("confirmed-conflict-over-unknown", func(t *testing.T) {
		in := rqSameStarts(99, 110)
		disconnected := rqFixtureStart(in, "unmapped", 102)
		disconnected.Ordering.Domain.ID = "separate-sequence"
		in.Evidence = append(in.Evidence, disconnected)
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		rqFixtureHistory(t, got, disconnected.Ref, OperationStarted)
	})
	t.Run("duplicate-ref-one-verified-bridge", func(t *testing.T) {
		in := rqSameStarts(301, 110)
		raw := in.Evidence[0]
		raw.Ordering.Domain.ID = "old-sequence"
		withMapping := raw
		withMapping.Ordering.Bridge = rqBridge(raw, ExactOrder(101))
		terminal := in.Evidence[1]
		in.Evidence = []EffectEvidence{raw, terminal}
		without := EvaluateResultQuery(in)
		rqFixtureDecision(t, without, ComparisonUnknown, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		rqFixtureHistory(t, without, raw.Ref, OperationStarted)
		rqFixtureHistory(t, without, terminal.Ref, OperationSucceeded)
		in.Evidence = []EffectEvidence{raw, terminal, withMapping}
		want := EvaluateResultQuery(in)
		rqFixtureDecision(t, want, ComparisonCoherent, ObservationPresent, OperationSucceeded, AdmissionHeld)
		requireEqual(t, len(want.StartCandidates), 1)
		requireFixtureValue(t, want.StartCandidates[0].Bounds, []DomainBounds{
			{Domain: raw.Ordering.Domain, Bounds: OrderBounds{HasLower: true, Lower: 301, HasUpper: true, Upper: 301}},
			{Domain: rqFixtureDomain(), Bounds: OrderBounds{HasLower: true, Lower: 101, HasUpper: true, Upper: 101}},
		})
		requireFixtureValue(t, want.StartCandidates[0].MappingProofs, []OrderingBridge{*withMapping.Ordering.Bridge})
		in.Evidence = []EffectEvidence{withMapping, raw, terminal, withMapping}
		rqFixtureEquivalent(t, EvaluateResultQuery(in), want)
	})
	t.Run("duplicate-ref-inconsistent-bridges", func(t *testing.T) {
		in := rqSameStarts(301, 110)
		raw := in.Evidence[0]
		raw.Ordering.Domain.ID = "old-sequence"
		first, second := raw, raw
		first.Ordering.Bridge, second.Ordering.Bridge = rqBridge(raw, ExactOrder(101)), rqBridge(raw, ExactOrder(102))
		second.Ordering.Bridge.ProofRef = "another-verified-bridge"
		terminal := in.Evidence[1]
		in.Evidence = []EffectEvidence{raw, first, second, terminal}
		want := EvaluateResultQuery(in)
		rqFixtureDecision(t, want, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		requireEqual(t, want.Reason, ReasonOccurrenceConflict)
		requireEqual(t, len(want.StartCandidates), 1)
		requireEqual(t, len(want.StartCandidates[0].MappingProofs), 2)
		in.Evidence = []EffectEvidence{second, terminal, first, raw}
		rqFixtureEquivalent(t, EvaluateResultQuery(in), want)
	})
	t.Run("duplicate-ref-inconsistent-occurrence-proofs", func(t *testing.T) {
		in := rqSameStarts(101, 110)
		start := in.Evidence[0]
		competing := rqFixtureSameOccurrence(start, "physical-b")
		competing.Occurrence.ProofRef = "other-occurrence-proof"
		in.Evidence = []EffectEvidence{start, competing}
		got := EvaluateResultQuery(in)
		rqFixtureDecision(t, got, ComparisonConflict, ObservationUnknown, OperationUndetermined, AdmissionHeld)
		requireEqual(t, got.Reason, ReasonOccurrenceConflict)
		requireEqual(t, len(got.StartCandidates), 1)
		summary := got.StartCandidates[0]
		requireEqual(t, summary.OccurrenceAuthority, "")
		requireEqual(t, summary.OccurrenceID, "")
		requireEqual(t, summary.Contradictory, true)
		requireFixtureValue(t, summary.OccurrenceProofs, []OccurrenceBinding{start.Occurrence, competing.Occurrence})
		in.Evidence = []EffectEvidence{competing, start, start}
		rqFixtureEquivalent(t, EvaluateResultQuery(in), got)
	})
}

func rqAnotherAttempt(original EffectQueryKey) EffectQueryKey {
	original.OriginalAttemptID = "a-2"
	return original
}

// cleanupBindingFixture joins the frozen acquisition and cleanup with a supplied current resource proof.
func cleanupBindingFixture() CleanupBindingInput {
	parent := goldenQuery()
	cleanup := goldenCleanup()
	resource := ResourceInstance{ID: parent.OriginalResourceID, Lineage: "lease-1", Generation: 7}
	return CleanupBindingInput{
		Cleanup: cleanup, ExpectedParent: &parent, SuppliedParent: &parent,
		ExpectedProof:    cleanupFixtureQualification(EvidenceCurrent, "parent-registry"),
		SuppliedProof:    cleanupFixtureQualification(EvidenceCurrent, "parent-receipt"),
		ExpectedResource: resource, CurrentResource: resource,
		AllowedVerb: cleanup.VerbID,
	}
}

func cleanupFixtureQualification(applicability EvidenceApplicability, ref string) Qualification {
	return Qualification{Applicability: applicability, ProofRef: ref}
}

func cleanupQualifiedFixture() CleanupAssessmentInput {
	binding := cleanupBindingFixture()
	return CleanupAssessmentInput{
		Binding: binding, AcquisitionOutcome: OperationUndetermined,
		Request: CleanupInitial, Lifecycle: CleanupNotStarted, Consumption: CleanupUnconsumed,
		OwnProof: cleanupFixtureQualification(EvidenceCurrent, "cleanup-slot"),
		Registration: &CleanupRegistration{
			Key: binding.Cleanup, Proof: cleanupFixtureQualification(EvidenceCurrent, "authoritative-cleanup-registration"),
			Continuity: CleanupFirstRegistered,
		},
		RecoveryKey: &binding.Cleanup, RecoveryAuthority: AuthorityValid,
		Closed: true, ClosedPolicyAllows: true, DeadlineEnforced: true, PriorFenced: true,
		SingleConsume: true, EffectAllowsInitial: true, EffectAllowsRetry: true,
		FirstNotSubmitted: true, Payload: PayloadSame, CleanupPayload: rqFixturePayload(),
	}
}

// The independent NoStart proof covers the Cleanup itself, not the acquisition.
func cleanupRetryFixture() CleanupAssessmentInput {
	input := cleanupQualifiedFixture()
	input.Request = CleanupRetry
	input.Registration.Continuity = CleanupSameRegistered
	input.FirstNotSubmitted = false
	binding := ResultBinding{
		Key: input.Binding.Cleanup, Payload: input.CleanupPayload,
		AcquisitionID: input.Binding.Cleanup.OriginalAcquisitionID,
		Boundary:      "cleanup-point", Resource: input.Binding.CurrentResource,
	}
	n0Input := rqFixtureInput(ObservationUnknown)
	n0Input.Binding = binding
	n0Input.Cut.Binding = binding
	proof := rqFixtureNoStart(n0Input)
	cut := *n0Input.Cut
	input.RetryNoStart = &proof
	input.ExpectedRetryCut = &cut
	return input
}

func cleanupAllowFixtureRead(in *CleanupAssessmentInput) {
	in.ReadKey = &in.Binding.Cleanup
	in.ReadApplicability = AuthorityValid
}

func fixtureStrictCleanupBinding(t *testing.T) {
	t.Helper()
	tests := []struct {
		name   string
		change func(*CleanupBindingInput)
		want   CleanupBindingStatus
	}{
		{"exact-complete-parent", func(_ *CleanupBindingInput) {}, CleanupBindingMatch},
		{"same-slot-different-origin", func(in *CleanupBindingInput) {
			decoy := *in.SuppliedParent
			decoy.OriginalOperationID = "op-2"
			in.SuppliedParent = &decoy
		}, CleanupBindingMismatch},
		{"same-slot-different-resource", func(in *CleanupBindingInput) {
			decoy := *in.SuppliedParent
			decoy.OriginalResourceID = "socket-2"
			in.SuppliedParent = &decoy
		}, CleanupBindingMismatch},
		{"well-formed-wrong-parent-kind", func(in *CleanupBindingInput) {
			wrong := *in.SuppliedParent
			wrong.Kind = OccurrenceOrdinary
			in.SuppliedParent = &wrong
		}, CleanupBindingMismatch},
		{"invalid-parent-frame", func(in *CleanupBindingInput) {
			bad := EffectQueryKey{}
			in.SuppliedParent = &bad
		}, CleanupBindingInvalid},
		{"missing-expected-parent", func(in *CleanupBindingInput) {
			in.ExpectedParent = nil
		}, CleanupBindingUnknown},
		{"missing-presented-parent", func(in *CleanupBindingInput) {
			in.SuppliedParent = nil
		}, CleanupBindingUnknown},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := cleanupBindingFixture()
			test.change(&input)
			requireEqual(t, CompareCleanupBinding(input), test.want)
		})
	}
	t.Run("match-does-not-create-recovery-authority", func(t *testing.T) {
		input := cleanupQualifiedFixture()
		input.RecoveryKey = nil
		input.RecoveryAuthority = AuthorityUnverified
		result := AssessCleanup(input)
		requireEqual(t, result.Binding, CleanupBindingMatch)
		requireEqual(t, result.Recovery, RecoveryNone)
		requireEqual(t, result.Reason, CleanupReasonAuthority)
		requireEqual(t, result.RetryEligible, false)
		requireEqual(t, result.Admission, AdmissionClosed)
	})
}

func fixtureChangedCurrentIdentity(t *testing.T) {
	t.Helper()
	original := goldenQuery()
	before, err := original.Encode()
	requireNoError(t, err)
	changes := []struct {
		name   string
		change func(*AuthorityHead)
	}{
		{"current-holder", func(h *AuthorityHead) { h.Issuer = "replacement-issuer" }},
		{"current-writer-epoch", func(h *AuthorityHead) { h.Epoch++ }},
		{"current-assignment-policy", func(h *AuthorityHead) { h.PolicyRevision++ }},
	}
	for _, scenario := range changes {
		t.Run(scenario.name, func(t *testing.T) {
			target := fixtureStateEffect(original, "cut-qc")
			read := fixtureStateRead(target, ActionResultRead)
			execution := fixtureStateAuthority(RoleExecution, target, ActionStart, "")
			requireStateRead(t, AssessRead(read), AuthorityValid, QueryAllowReadOnly, true)
			requireEqual(t, AssessAuthority(execution), AuthorityValid)
			scenario.change(&read.Authority.Head)
			requireStateRead(t, AssessRead(read), AuthorityMismatch, QueryDeny, false)
			requireEqual(t, AssessAuthority(execution), AuthorityValid)
			read.Authority.Grant.Ref = "current-reissued-grant"
			read.Authority.Grant.VerifiedRef = "current-reissued-grant-verified"
			read.Authority.Grant.Issuer = read.Authority.Head.Issuer
			read.Authority.Grant.Epoch = read.Authority.Head.Epoch
			read.Authority.Grant.PolicyRevision = read.Authority.Head.PolicyRevision
			read.Release.Authority = read.Authority
			requireStateRead(t, AssessRead(read), AuthorityValid, QueryAllowReadOnly, true)
			presentReadToExecution := read.Authority
			presentReadToExecution.Expected = execution.Expected
			requireEqual(t, AssessAuthority(presentReadToExecution), AuthorityMismatch)
			requireEqual(t, AssessAuthority(execution), AuthorityValid)
			encoded, err := original.Encode()
			requireNoError(t, err)
			requireBytes(t, encoded, before)
		})
	}
	current := cleanupBindingFixture()
	current.CurrentResource.Generation++
	requireEqual(t, CompareCleanupBinding(current), CleanupBindingMismatch)
	after, err := original.Encode()
	requireNoError(t, err)
	requireBytes(t, after, before)
}

func cleanupFixtureCases() []fixtureCase {
	return []fixtureCase{
		{"C1-10", func(t *testing.T) {
			in := cleanupQualifiedFixture()
			in.Closed = false
			parent := *in.Binding.SuppliedParent
			parent.SlotID = "acq-2"
			in.Binding.SuppliedParent = &parent
			out := AssessCleanup(in)
			requireEqual(t, out.Binding, CleanupBindingMismatch)
			requireEqual(t, out.Reason, CleanupReasonBindingMismatch)
			requireEqual(t, out.Recovery, RecoveryNone)
			requireEqual(t, out.RetryEligible, false)
			requireEqual(t, out.Admission, AdmissionHeld)
		}},
		{"C1-11", func(t *testing.T) {
			in := cleanupQualifiedFixture()
			in.Closed = false
			in.Binding.CurrentResource.Generation++
			out := AssessCleanup(in)
			requireEqual(t, out.Binding, CleanupBindingMismatch)
			requireEqual(t, out.Reason, CleanupReasonBindingMismatch)
			requireEqual(t, out.Recovery, RecoveryNone)
			requireEqual(t, out.RetryEligible, false)
			requireEqual(t, out.Admission, AdmissionHeld)
		}},
		{"C1-15", func(t *testing.T) {
			t.Run("query-grant-only", func(t *testing.T) {
				input := cleanupQualifiedFixture()
				input.RecoveryKey = nil
				input.RecoveryAuthority = AuthorityUnverified
				cleanupAllowFixtureRead(&input)
				read := AssessRead(fixtureStateRead(fixtureStateEffect(input.Binding.Cleanup, "cut-qc"), ActionResultRead))
				requireEqual(t, read.Decision, QueryAllowReadOnly)
				requireEqual(t, read.Disclosure, true)
				out := AssessCleanup(input)
				requireEqual(t, out.Recovery, RecoveryQueryOnly)
				requireEqual(t, out.Reason, CleanupReasonAuthority)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionClosed)
			})
			t.Run("first-parent-unknown", func(t *testing.T) {
				input := cleanupQualifiedFixture()
				query := fixtureStateRead(fixtureStateEffect(input.Binding.Cleanup, "cut-qc"), ActionResultRead)
				query.Authority.Grant = AuthorityGrant{}
				read := AssessRead(query)
				requireEqual(t, read.Decision, QueryDeny)
				requireEqual(t, read.Disclosure, false)
				out := AssessCleanup(input)
				requireEqual(t, out.Binding, CleanupBindingMatch)
				requireEqual(t, out.AcquisitionOutcome, OperationUndetermined)
				requireEqual(t, out.Recovery, RecoveryCleanupEligible)
				requireEqual(t, out.Reason, CleanupReasonInitialEligible)
				requireEqual(t, out.Admission, AdmissionClosed)
				requireEqual(t, out.OutcomeAvailable, false)
				requireEqual(t, out.RetryEligible, false)
			})
		}},
		{"C1-23", func(t *testing.T) {
			fixtureStrictCleanupBinding(t)
			t.Run("parent-binding-missing", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Closed = false
				in.Binding.ExpectedParent = nil
				got := AssessCleanup(in)
				requireEqual(t, got.Binding, CleanupBindingUnknown)
				requireEqual(t, got.Reason, CleanupReasonBindingUnknown)
				requireEqual(t, got.Recovery, RecoveryNone)
				requireEqual(t, got.Admission, AdmissionHeld)
				requireEqual(t, got.RetryEligible, false)
			})
			t.Run("wrong-acquisition-binding", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				other := *in.Binding.SuppliedParent
				other.OriginalOperationID, other.SlotID = "op-2", "acq-2"
				requireEqual(t, other.Valid(), true)
				in.Binding.SuppliedParent = &other
				got := AssessCleanup(in)
				requireEqual(t, got.Binding, CleanupBindingMismatch)
				requireEqual(t, got.Reason, CleanupReasonBindingMismatch)
				requireEqual(t, got.Recovery, RecoveryNone)
				requireEqual(t, got.Admission, AdmissionClosed)
				requireEqual(t, got.RetryEligible, false)
			})
		}},
		{"C1-24", func(t *testing.T) {
			t.Run("old-writer-history-only", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Closed = false
				in.Registration.Continuity = CleanupSameRegistered
				in.Lifecycle, in.Terminal = CleanupTerminal, OperationSucceeded
				in.OwnProof = cleanupFixtureQualification(EvidenceHistorical, "old-writer-terminal")
				in.PriorFenced = false
				out := AssessCleanup(in)
				requireEqual(t, out.HistoryOperation, OperationSucceeded)
				requireEqual(t, out.Operation, OperationUndetermined)
				requireEqual(t, out.Reason, CleanupReasonHistoricalTerminal)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionHeld)
			})
			for _, fixture := range []struct {
				name          string
				closed        bool
				wantAdmission AdmissionState
			}{
				{"current-lineage-with-resource-and-tail-proof", false, AdmissionHeld},
				{"same-qc-proven-terminal", true, AdmissionClosed},
			} {
				t.Run(fixture.name, func(t *testing.T) {
					in := cleanupQualifiedFixture()
					in.Closed = fixture.closed
					in.AcquisitionOutcome = OperationSucceeded
					in.Registration.Continuity = CleanupSameRegistered
					in.Lifecycle, in.Terminal = CleanupTerminal, OperationSucceeded
					in.OwnProof = cleanupFixtureQualification(EvidenceCurrent, "same-terminal-current-readback")
					in.ResourceReleased, in.TailResolved = true, true
					cleanupAllowFixtureRead(&in)
					out := AssessCleanup(in)
					requireEqual(t, out.HistoryOperation, OperationSucceeded)
					requireEqual(t, out.Operation, OperationSucceeded)
					requireEqual(t, out.Recovery, RecoveryReconciled)
					requireEqual(t, out.Reason, CleanupReasonReconciled)
					requireEqual(t, out.OutcomeAvailable, true)
					requireEqual(t, out.RetryEligible, false)
					requireEqual(t, out.Admission, fixture.wantAdmission)
				})
			}
			t.Run("failed-terminal-is-not-cleanup-reconciled", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Lifecycle, in.Terminal = CleanupTerminal, OperationFailed
				in.Registration.Continuity = CleanupSameRegistered
				in.ResourceReleased, in.TailResolved = true, true
				cleanupAllowFixtureRead(&in)
				out := AssessCleanup(in)
				requireEqual(t, out.HistoryOperation, OperationFailed)
				requireEqual(t, out.Operation, OperationFailed)
				requireEqual(t, out.Recovery, RecoveryQueryOnly)
				requireEqual(t, out.Reason, CleanupReasonTerminal)
				requireEqual(t, out.OutcomeAvailable, true)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionClosed)
			})
			t.Run("qualified-cleanup-payload-conflict-retains-history", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Lifecycle, in.Terminal = CleanupTerminal, OperationSucceeded
				in.Registration.Continuity = CleanupSameRegistered
				in.OwnProof = cleanupFixtureQualification(EvidenceCurrent, "qualified-original-terminal")
				in.ResourceReleased, in.TailResolved = true, true
				in.Payload = PayloadConflict
				cleanupAllowFixtureRead(&in)
				out := AssessCleanup(in)
				requireEqual(t, out.Binding, CleanupBindingConflict)
				requireEqual(t, out.Reason, CleanupReasonPayloadConflict)
				requireEqual(t, out.HistoryOperation, OperationSucceeded)
				requireEqual(t, out.Operation, OperationUndetermined)
				requireEqual(t, out.Recovery, RecoveryQueryOnly)
				requireEqual(t, out.OutcomeAvailable, false)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionClosed)
			})
		}},
		{"C1-33", func(t *testing.T) {
			for _, slot := range []struct {
				name    string
				attempt AttemptUse
			}{{"acquisition-claim-consumed", AttemptConsumed}, {"acquisition-claim-unknown", AttemptUnknown}} {
				t.Run(slot.name, func(t *testing.T) {
					target := fixtureStateEffect(goldenQuery(), "cut-q1")
					out := AssessRetry(RetryInput{
						Original: target, Requested: target, Status: ComparisonCoherent,
						Operation: OperationNotStarted, Attempt: slot.attempt,
						NoStartRef: "qualified-acquisition-no-start", ConsumptionRef: "separate-attempt-state",
					})
					requireEqual(t, out.Eligible, false)
					requireEqual(t, out.Reason, StateReasonRetryConsumed)
				})
			}
			tests := []struct {
				name    string
				change  func(*CleanupAssessmentInput)
				recover RecoveryState
				reason  CleanupReason
				retry   bool
			}{
				{"same-qc-unknown-with-read", func(in *CleanupAssessmentInput) {
					in.Lifecycle, in.Consumption = CleanupLifecycleUnknown, CleanupConsumptionUnknown
					in.OwnProof = Qualification{}
					in.RetryNoStart = nil
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-unknown-parent-confirmed", func(in *CleanupAssessmentInput) {
					in.AcquisitionOutcome = OperationSucceeded
					in.Lifecycle, in.Consumption = CleanupLifecycleUnknown, CleanupConsumptionUnknown
					in.OwnProof = Qualification{}
					in.RetryNoStart = nil
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-unknown-no-read", func(in *CleanupAssessmentInput) {
					in.Lifecycle, in.Consumption = CleanupLifecycleUnknown, CleanupConsumptionUnknown
					in.OwnProof = Qualification{}
					in.RetryNoStart = nil
				}, RecoveryNone, CleanupReasonOwnUnknown, false},
				{"same-qc-consumed", func(in *CleanupAssessmentInput) {
					in.AcquisitionOutcome = OperationSucceeded
					in.Consumption = CleanupConsumed
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonConsumed, false},
				{"same-qc-consumption-unknown", func(in *CleanupAssessmentInput) {
					in.AcquisitionOutcome = OperationSucceeded
					in.Consumption = CleanupConsumptionUnknown
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-consumption-unknown-no-read", func(in *CleanupAssessmentInput) {
					in.AcquisitionOutcome = OperationSucceeded
					in.Consumption = CleanupConsumptionUnknown
					in.ReadKey, in.ReadApplicability = nil, AuthorityUnverified
				}, RecoveryNone, CleanupReasonOwnUnknown, false},
				{"same-qc-retry-qualified", func(_ *CleanupAssessmentInput) {}, RecoveryCleanupEligible, CleanupReasonRetryEligible, true},
				{"same-qc-retry-no-fence", func(in *CleanupAssessmentInput) {
					in.PriorFenced = false
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonFence, false},
				{"same-qc-retry-missing-n0", func(in *CleanupAssessmentInput) {
					in.RetryNoStart = nil
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-retry-missing-expected-cut", func(in *CleanupAssessmentInput) {
					in.ExpectedRetryCut = nil
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-retry-wrong-cut-boundary", func(in *CleanupAssessmentInput) {
					in.ExpectedRetryCut.Binding.Boundary = "wrong-cleanup-point"
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-retry-wrong-cut-epoch", func(in *CleanupAssessmentInput) {
					in.ExpectedRetryCut.WriterEpoch++
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonOwnUnknown, false},
				{"same-qc-retry-no-profile", func(in *CleanupAssessmentInput) {
					in.EffectAllowsRetry = false
					cleanupAllowFixtureRead(in)
				}, RecoveryQueryOnly, CleanupReasonPolicy, false},
			}
			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					in := cleanupRetryFixture()
					test.change(&in)
					out := AssessCleanup(in)
					requireEqual(t, out.Recovery, test.recover)
					requireEqual(t, out.Reason, test.reason)
					requireEqual(t, out.RetryEligible, test.retry)
					requireEqual(t, out.Admission, AdmissionClosed)
				})
			}
			t.Run("same-qc-unknown-parent-confirmed-no-read", func(t *testing.T) {
				in := cleanupRetryFixture()
				in.AcquisitionOutcome = OperationSucceeded
				in.Lifecycle, in.Consumption = CleanupLifecycleUnknown, CleanupConsumptionUnknown
				in.OwnProof = Qualification{}
				in.RetryNoStart = nil
				out := AssessCleanup(in)
				requireEqual(t, out.AcquisitionOutcome, OperationSucceeded)
				requireEqual(t, out.Operation, OperationUndetermined)
				requireEqual(t, out.Recovery, RecoveryNone)
				requireEqual(t, out.Reason, CleanupReasonOwnUnknown)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionClosed)
			})
			t.Run("generic-start-and-retry-cannot-admit-cleanup", func(t *testing.T) {
				strict := cleanupRetryFixture()
				requireEqual(t, AssessCleanup(strict).RetryEligible, true)
				original := fixtureStateEffect(goldenQuery(), "cut-q1")
				ordinary := RetryInput{
					Original: original, Requested: original, Status: ComparisonCoherent,
					Operation: OperationNotStarted, Attempt: AttemptUnconsumed,
					NoStartRef: "ordinary-no-start", ConsumptionRef: "unused-slot",
					PolicyRef: "retry-policy", FenceRef: "verified-fence", SamePointRef: "same-point",
					Authorization: fixtureStateAuthority(RoleExecution, original, ActionStart, ""),
					Admission:     fixtureStateAdmission(original),
				}
				requireEqual(t, AssessRetry(ordinary).Eligible, true)
				target := fixtureStateEffect(strict.Binding.Cleanup, "cut-q1")
				generic := ordinary
				generic.Original, generic.Requested = target, target
				generic.Admission = fixtureStateAdmission(target)
				generic.Authorization = fixtureStateAuthority(RoleExecution, target, ActionStart, "")
				requireEqual(t, AssessAuthority(generic.Authorization), AuthorityUnverified)
				requireStateGate(t, generic.Admission, AdmissionHeld)
				requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
				requireEqual(t, AssessRetry(generic), RetryAssessment{Reason: StateReasonRetryBinding})
				recovery := fixtureStateAuthority(RoleRecovery, target, ActionClose, "")
				requireEqual(t, AssessAuthority(recovery), AuthorityValid)
			})
		}},
		{"C1-36", func(t *testing.T) {
			t.Run("same-cleanup-authority-version-conflict", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Closed = false
				parent := *in.Binding.SuppliedParent
				original := CleanupParentAssertion{
					Ref:     EvidenceRef{Authority: "cleanup", Lineage: "l-1", ID: "claim-1", Revision: 9},
					Cleanup: in.Binding.Cleanup, Parent: parent, Resource: in.Binding.ExpectedResource,
					Qualification: cleanupFixtureQualification(EvidenceCurrent, "authenticated-1"),
				}
				conflict := original
				conflict.Ref.ID = "claim-2"
				conflict.Resource.Generation++
				conflict.Qualification.ProofRef = "authenticated-2"
				for _, assertions := range [][]CleanupParentAssertion{{original, conflict}, {conflict, original}} {
					in.Binding.Alternatives = assertions
					out := AssessCleanup(in)
					requireEqual(t, out.Binding, CleanupBindingConflict)
					requireEqual(t, out.Reason, CleanupReasonBindingConflict)
					requireFixtureValue(t, out.ConflictingRefs, []EvidenceRef{original.Ref, conflict.Ref})
					requireEqual(t, out.Recovery, RecoveryNone)
					requireEqual(t, out.RetryEligible, false)
					requireEqual(t, out.Admission, AdmissionHeld)
				}
			})
			t.Run("single-wrong-parent", func(t *testing.T) {
				in := cleanupQualifiedFixture()
				in.Closed = false
				wrong := *in.Binding.SuppliedParent
				wrong.OriginalAttemptID = "attempt-2"
				in.Binding.SuppliedParent = &wrong
				out := AssessCleanup(in)
				requireEqual(t, out.Binding, CleanupBindingMismatch)
				requireEqual(t, out.Recovery, RecoveryNone)
				requireEqual(t, out.RetryEligible, false)
				requireEqual(t, out.Admission, AdmissionHeld)
			})
		}},
	}
}

func stateFixtureCases() []fixtureCase {
	return []fixtureCase{
		{"UH-01", fixtureStateUH01},
		{"UH-02", fixtureStateUH02},
		{"UH-03", fixtureStateUH03},
		{"UH-04", fixtureStateUH04},
		{"UH-05", fixtureStateUH05},
		{"UH-06", fixtureStateUH06},
		{"UH-07", fixtureStateUH07},
		{"UH-08", fixtureStateUH08},
		{"UH-09", fixtureStateUH09},
		{"UH-10", fixtureStateUH10},
		{"UH-11", fixtureStateUH11},
		{"UH-12", fixtureStateUH12},
		{"UH-13", fixtureStateUH13},
		{"UH-14", fixtureStateUH14},
		{"UH-15", fixtureStateUH15},
		{"UH-16", fixtureStateUH16},
		{"UH-17", fixtureStateUH17},
		{"UH-18", fixtureStateUH18},
		{"UH-19", fixtureStateUH19},
		{"UH-20", fixtureStateUH20},
		{"UH-21", fixtureStateUH21},
		{"UH-22", fixtureStateUH22},
		{"UH-23", fixtureStateUH23},
		{"UH-24", fixtureStateUH24},
		{"UH-25", fixtureStateUH25},
		{"UH-26", fixtureStateUH26},
		{"C1-12", fixtureStateC112},
		{"C1-13", fixtureStateC113},
		{"C1-14", fixtureStateC114},
		{"C1-25", fixtureStateC125},
		{"C1-26", fixtureStateC126},
		{"C1-30", fixtureStateC130},
		{"C1-31", fixtureStateC131},
		{"C1-32", fixtureStateC132},
		{"C1-34", fixtureStateC134},
	}
}

func fixtureStateDifferentOrigin(target TargetSubject, operation, cut string) TargetSubject {
	target.Effect.OriginalOperationID = operation
	target.CutID = cut
	return target
}

func fixtureRestoreKeepsIdentity(t *testing.T) {
	key := goldenQuery()
	initial, err := key.Encode()
	requireNoError(t, err)
	matchingCopy, err := DecodeEffectQueryKey(initial)
	requireNoError(t, err)
	in := rqFixtureInput(ObservationUnknown)
	got := EvaluateResultQuery(in)
	rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
	requireEqual(t, got.Admission, AdmissionHeld)
	in.Closed = rqFixtureClosed(in)
	closed := EvaluateResultQuery(in)
	rqFixtureView(t, closed, ObservationUnknown, OperationUndetermined)
	requireEqual(t, closed.Admission, AdmissionClosed)
	final, err := matchingCopy.Encode()
	requireNoError(t, err)
	requireBytes(t, final, initial)
	first := fixtureStateEffect(key, "cut-q1")
	successor := fixtureStateDifferentOrigin(first, "op-successor", "cut-q2")
	requireEqual(t, key.Equal(successor.Effect), false)
	requireEqual(t, key.Scope.Equal(successor.Effect.Scope), true)
	requireStateGate(t, fixtureStateClosed(first), AdmissionClosed)
	proposed := fixtureStateAdmission(successor)
	requireStateGate(t, proposed, AdmissionOpen)
	hold := fixtureStateHold("restored-original-unresolved", successor, false)
	hold.Cause.Original = first.Effect
	proposed.Holds = []HoldEvidence{hold}
	requireEqual(t, AssessAdmission(proposed).Decision, AdmissionHeld)
	requireEqual(t, AssessAdmission(proposed).Reason, StateReasonHold)
}

func fixtureStateUH04(t *testing.T) {
	in := rqFixtureInput(ObservationPresent)
	failure := rqFixtureFact(in, "exact-failure", EvidenceFailed)
	known := fixtureStateQueryFacts(in, failure)
	rqFixtureView(t, known, ObservationPresent, OperationFailed)
	current := fixtureStateDifferentOrigin(fixtureStateEffect(goldenQuery(), "cut-q1"), "op-successor", "cut-q2")
	open := fixtureStateAdmission(current)
	hold := fixtureStateHold("hold-failure", current, false)
	hold.Cause.Original = goldenQuery()
	fixtureStateClearHold(&hold)
	open.Holds = []HoldEvidence{hold}
	requireStateGate(t, open, AdmissionOpen)
	open.Gates = nil
	open.Holds[0].Disposition, open.Holds[0].Clearance = HoldPending, nil
	requireStateGate(t, open, AdmissionHeld)
	rqFixtureHistory(t, known, failure.Ref, OperationFailed)
}

func fixtureStateUH06(t *testing.T) {
	previous := rqFixtureN0Input(ObservationPresent)
	known := EvaluateResultQuery(previous)
	rqFixtureView(t, known, ObservationPresent, OperationNotStarted)
	first := fixtureStateEffect(goldenQuery(), "cut-old")
	current := fixtureStateDifferentOrigin(first, "op-successor", "cut-current")
	requireEqual(t, current.Effect.Equal(first.Effect), false)
	open := fixtureStateAdmission(current)
	hold := fixtureStateHold("hold-resolved", current, false)
	hold.Cause.Original = first.Effect
	fixtureStateClearHold(&hold)
	open.Holds = []HoldEvidence{hold}
	open.Gates = append(open.Gates, fixtureStateGate(first, AdmissionClosed, "obsolete-close"))
	requireStateGate(t, open, AdmissionOpen)
	withoutDecision := open
	withoutDecision.Gates = []GateEvidence{fixtureStateGate(first, AdmissionClosed, "obsolete-close")}
	requireStateGate(t, withoutDecision, AdmissionHeld)
	open.Gates = append(open.Gates, fixtureStateGate(current, AdmissionClosed, "current-close"))
	requireStateGate(t, open, AdmissionClosed)
	rqFixtureN0History(t, known, rqFixtureNoStart(previous).Ref)
}

func fixtureStateUH15(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	for _, check := range []struct {
		name   string
		want   AuthorityState
		mutate func(*AuthorityInput)
	}{
		{"wrong-purpose", AuthorityMismatch, func(in *AuthorityInput) {
			in.Grant.Binding.Purpose = PurposeHistoricalInquiry
		}},
		{"revoked-and-expired", AuthorityRevoked, func(in *AuthorityInput) {
			in.Time.Min, in.Time.Max = 120, 120
			in.Head.RevokedGrantRefs = []string{in.Grant.Ref}
		}},
		{"expiry-only", AuthorityExpired, func(in *AuthorityInput) { in.Time.Min, in.Time.Max = 120, 120 }},
	} {
		t.Run(check.name, func(t *testing.T) {
			in := fixtureStateAuthority(RoleQuery, target, ActionResultRead, PurposeCurrentAssessment)
			check.mutate(&in)
			requireEqual(t, AssessAuthority(in), check.want)
			effect := fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment)
			requireEqual(t, AssessAuthority(effect), AuthorityValid)
			requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
		})
	}
}

func fixtureStateUH16(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	auth := fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment)
	requireEqual(t, AssessAuthority(auth), AuthorityValid)
	withoutOpen := fixtureStateAdmission(target)
	withoutOpen.Gates = nil
	requireStateGate(t, withoutOpen, AdmissionHeld)
	auth.Head.ReadBackRef = ""
	requireEqual(t, AssessAuthority(auth), AuthorityUnverified)
	requireStateGate(t, withoutOpen, AdmissionHeld)
}

func fixtureStateUH17(t *testing.T) {
	target := fixtureStateDifferentOrigin(fixtureStateEffect(goldenQuery(), "old"), "op-successor", "cut-current")
	in := fixtureStateAdmission(target)
	in.Holds = []HoldEvidence{
		fixtureStateHold("hold-resolved", target, true),
		fixtureStateHold("hold-still-active", target, false),
	}
	requireStateGate(t, in, AdmissionHeld)
	target = fixtureStateDifferentOrigin(target, "op-second-successor", "cut-current")
	second := fixtureStateAdmission(target)
	second.Holds = in.Holds
	requireStateGate(t, second, AdmissionHeld)

	t.Run("different-original-cannot-clear-hold", func(t *testing.T) {
		in := fixtureStateAdmission(target)
		hold := fixtureStateHold("same-old-hold", target, false)
		hold.Cause.Original = goldenQuery()
		fixtureStateClearHold(&hold)
		in.Holds = []HoldEvidence{hold}
		requireStateGate(t, in, AdmissionOpen)
		in.Holds[0].Clearance.Cause.Original = second.Binding.Target.Effect
		requireStateGate(t, in, AdmissionHeld)
	})
}

func fixtureStateUH18(t *testing.T) {
	target := fixtureStateDifferentOrigin(fixtureStateEffect(goldenQuery(), "old"), "op-successor", "cut-current")
	in := fixtureStateAdmission(target)
	in.Holds = []HoldEvidence{
		fixtureStateHold("hold-one", target, true),
		fixtureStateHold("hold-two", target, true),
	}
	requireStateGate(t, in, AdmissionOpen)
	state := State{Observation: ObservationPresent, Operation: OperationFailed, Authority: AuthorityValid, Admission: AdmissionOpen, Recovery: RecoveryNone}
	requireEqual(t, state.Valid(), true)
	requireEqual(t, state.AuthorizesMutation(), false)
}

func fixtureStateUH19(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	for _, variant := range []struct {
		name   string
		want   AdmissionState
		mutate func(*AdmissionInput)
	}{
		{"roster-revision-moved", AdmissionHeld, func(in *AdmissionInput) { in.Binding.Revision++ }},
		{"open-for-different-roster", AdmissionHeld, func(in *AdmissionInput) { in.Gates[0].RosterRef = "other-roster" }},
		{"unresolved-overlap", AdmissionHeld, func(in *AdmissionInput) {
			in.Holds = append(in.Holds, fixtureStateHold("omitted-overlap", target, false))
		}},
		{"not-current", AdmissionHeld, func(in *AdmissionInput) { in.Gates[0].ReadBackRef = "" }},
		{"independent-close", AdmissionClosed, func(in *AdmissionInput) {
			in.Gates = append(in.Gates, fixtureStateGate(target, AdmissionClosed, "closed-1"))
		}},
	} {
		t.Run(variant.name, func(t *testing.T) {
			in := fixtureStateAdmission(target)
			in.Holds = []HoldEvidence{fixtureStateHold("hold-one", target, true), fixtureStateHold("hold-two", target, true)}
			variant.mutate(&in)
			requireStateGate(t, in, variant.want)
		})
	}
}

func fixtureStateUH22(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	other := fixtureStateDifferentOrigin(target, "op-replacement", target.CutID)
	base := RetryInput{
		Original: target, Requested: target, Status: ComparisonUnknown,
		Operation: OperationUndetermined, Attempt: AttemptUnknown,
		Authorization: fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment),
		Admission:     fixtureStateClosed(target),
	}
	t.Run("new-operation-id", func(t *testing.T) {
		in := base
		in.Requested = other
		requireEqual(t, AssessRetry(in).Eligible, false)
	})
	t.Run("unconditional-retry", func(t *testing.T) { requireEqual(t, AssessRetry(base).Eligible, false) })
	t.Run("successor-without-independent-policy", func(t *testing.T) {
		requireStateGate(t, AdmissionInput{Binding: fixtureStateGate(other, AdmissionHeld, "held-q2").Binding}, AdmissionHeld)
	})
	t.Run("exact-read", func(t *testing.T) {
		requireStateRead(t, AssessRead(fixtureStateRead(target, ActionResultRead)), AuthorityValid, QueryAllowReadOnly, true)
	})
	fixtureStateCleanupReplacement(t)
}

func fixtureStateUH23(t *testing.T) {
	origin := fixtureStateEffect(goldenQuery(), "cut-q1")
	other := fixtureStateDifferentOrigin(origin, "other-op", "current-cut")
	other.Effect.Scope.Path = []string{"other", "02"}
	hold := fixtureStateHold("hold-old", origin, false)
	hold.CutID = other.CutID
	hold.ScopeView = fixtureScopeSide(hold.Scope)
	hold.ScopeView.Holder = "original-holder"
	withGate := fixtureStateAdmission(other)
	withGate.Holds = []HoldEvidence{hold}
	withGate.ScopeView = fixtureScopeSide(other.Effect.Scope)
	withGate.ScopeView.GateRevision = withGate.Binding.Revision
	withGate.ScopeCut = fixtureCatalogCut()
	withGate.ScopeCut.CutID = other.CutID
	proof := fixtureScopeProof(hold.ScopeView, withGate.ScopeView, RelationDisjoint)
	proof.Cut, proof.Ref = withGate.ScopeCut, "pair-disjoint"
	withGate.ScopeProofs = []ScopeProof{proof}

	withoutGate := withGate
	withoutGate.Gates = nil
	requireStateGate(t, withoutGate, AdmissionHeld)
	got := AssessAdmission(withGate)
	requireEqual(t, got.Decision, AdmissionOpen)
	requireStateHasRef(t, got.Refs, "pair-disjoint")
	for _, test := range []struct {
		name   string
		change func(*AdmissionInput)
	}{
		{"scope-proof-missing", func(in *AdmissionInput) { in.ScopeProofs = nil }},
		{"scope-proof-incomplete", func(in *AdmissionInput) { in.ScopeProofs[0].BothComplete = false }},
		{"scope-proof-stale-catalog-revision", func(in *AdmissionInput) { in.ScopeProofs[0].Cut.Revision-- }},
		{"scope-proof-wrong-holder", func(in *AdmissionInput) { in.ScopeProofs[0].Left.Holder = "unrelated-holder" }},
		{"scope-proof-wrong-incarnation", func(in *AdmissionInput) { in.ScopeProofs[0].Left.Incarnation = "old-incarnation" }},
		{"scope-proof-wrong-right-hand-key", func(in *AdmissionInput) { in.ScopeProofs[0].Right.Key.Path = []string{"another", "02"} }},
		{"scope-proof-prospective-view-from-old-gate", func(in *AdmissionInput) {
			in.ScopeView.GateRevision--
			in.ScopeProofs[0].Right.GateRevision--
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			probe := withGate
			probe.ScopeProofs = []ScopeProof{proof}
			test.change(&probe)
			got := AssessAdmission(probe)
			requireEqual(t, got.Decision, AdmissionHeld)
			requireEqual(t, got.Reason, StateReasonHold)
		})
	}
	t.Run("scope-proof-conflict-independent-of-arrival", func(t *testing.T) {
		overlap := proof
		overlap.Ref, overlap.Relation = "pair-overlap", RelationOverlap
		for _, claims := range [][]ScopeProof{{overlap, proof}, {proof, overlap}} {
			withGate.ScopeProofs = claims
			got := AssessAdmission(withGate)
			requireEqual(t, got.Decision, AdmissionHeld)
			requireEqual(t, got.Comparison, ComparisonConflict)
			requireStateHasRef(t, got.Refs, "pair-disjoint")
			requireStateHasRef(t, got.Refs, "pair-overlap")
		}
	})
}

func fixtureStateUH25(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := fixtureStateAdmission(target)
	in.Gates = nil
	in.RosterReadBackRef = ""
	requireStateGate(t, in, AdmissionHeld)
	requireEqual(t, AssessRetry(RetryInput{Original: target, Requested: target, Admission: in}).Eligible, false)
	in.Gates = []GateEvidence{fixtureStateGate(target, AdmissionClosed, "independently-closed")}
	requireStateGate(t, in, AdmissionClosed)
}

func fixtureStateEffect(key EffectQueryKey, cut string) TargetSubject {
	acquisition := key.SlotID
	if key.Kind == OccurrenceCleanup {
		acquisition = key.OriginalAcquisitionID
	}
	return TargetSubject{
		Kind: SubjectEffect, Effect: key, AcquisitionID: acquisition,
		Boundary: "resource-stop", PayloadRef: "payload-q1",
		Incarnation: 7, CutID: cut,
	}
}

func fixtureStateInventory(scope PhysicalScopeKey, cut string) TargetSubject {
	return TargetSubject{
		Kind: SubjectInventory, Scope: scope, OwnerNamespace: "auto",
		OwnerID: "owner-01", ProjectionID: "roster-01", CutID: cut,
	}
}

func fixtureStateAuthority(role AuthorityRole, target TargetSubject, action string, purpose ReadPurpose) AuthorityInput {
	if role != RoleQuery {
		purpose = ""
	}
	binding := GrantBinding{
		Role: role, Target: target, ReaderID: "caller-k1",
		SessionID: "session-1", Audience: "fixture", Action: action, Purpose: purpose,
	}
	return AuthorityInput{
		Expected: binding,
		Grant: AuthorityGrant{
			Binding: binding, Ref: "grant-1", VerifiedRef: "verified-grant-1",
			Issuer: "fixture-issuer", PolicyDigest: "policy-1", Clock: "time-1",
			PolicyRevision: 3, Epoch: 5, NotBefore: 80, NotAfter: 120,
		},
		Head: AuthorityHead{
			Issuer: "fixture-issuer", PolicyDigest: "policy-1", VerifiedRef: "verified-head",
			ReadBackRef: "current-head", OutsideRestoreRef: "outside-restore",
			PolicyRevision: 3, Epoch: 5,
		},
		Time: TrustedTime{Clock: "time-1", Ref: "verified-now", Min: 100, Max: 100},
	}
}

func fixtureStateRead(target TargetSubject, action string) ReadInput {
	authority := fixtureStateAuthority(RoleQuery, target, action, PurposeCurrentAssessment)
	return ReadInput{
		Request:   ReadRequest{Version: 1, Binding: authority.Expected, InquiryID: "query-1"},
		Authority: authority,
		Route:     ReadRoute{ReadOnlyRef: "read-route", AuditRef: "audit-1", QuotaRef: "quota-1"},
		ResultView: ResultReadView{
			Binding: authority.Expected, InquiryID: "query-1", WriterID: "fixture-result-writer",
			LedgerID: "fixture-result-ledger", Lineage: "read-lineage", VerifiedRef: "qualified-result-view",
			ReadBackRef: "positive-read", Revision: 11,
		},
		Release: &ReadRelease{
			Authority: authority, Binding: authority.Expected, InquiryID: "query-1",
			ReadBackRef: "positive-read", CoverageRef: "complete-coverage",
			OutsideRestoreRef: "outside-restore", Lineage: "read-lineage",
			PolicyDigest: "policy-1", RetentionRef: "retained",
			WriterID: "fixture-result-writer", LedgerID: "fixture-result-ledger",
			Revision: 11, Observation: ObservationPresent,
		},
	}
}

func fixtureStateGate(target TargetSubject, decision AdmissionState, ref string) GateEvidence {
	return GateEvidence{
		Binding: GateBinding{
			Version: 1, Target: target, Lineage: "gate-lineage", Revision: 18,
			WriterEpoch: 2, AdmissionEpoch: 3, RevocationEpoch: 4,
		},
		Decision: decision, Ref: ref, VerifiedRef: "verified-" + ref, ReadBackRef: "read-" + ref,
		RosterRef: "roster-1", RosterReadBackRef: "roster-read-1",
	}
}

func fixtureStateAdmission(target TargetSubject) AdmissionInput {
	gate := fixtureStateGate(target, AdmissionOpen, "open-1")
	return AdmissionInput{
		Binding:   gate.Binding,
		Gates:     []GateEvidence{gate},
		RosterRef: "roster-1", RosterReadBackRef: "roster-read-1", OldWorkFenceRef: "old-work-fence",
		Authorization: fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment),
	}
}

func fixtureStateClosed(target TargetSubject) AdmissionInput {
	closed := fixtureStateGate(target, AdmissionClosed, "closed-1")
	return AdmissionInput{Binding: closed.Binding, Gates: []GateEvidence{closed}}
}

func fixtureStateHold(id string, target TargetSubject, cleared bool) HoldEvidence {
	hold := HoldEvidence{
		ID: id, Scope: target.Effect.Scope, Lineage: "hold-lineage",
		Revision: 11, Ref: id + "-record", VerifiedRef: "verified-" + id,
		RosterRef: "roster-1", CutID: target.CutID,
		Cause:       HoldCause{Kind: HoldCauseOriginal, Original: target.Effect},
		Disposition: HoldPending,
	}
	if cleared {
		fixtureStateClearHold(&hold)
	}
	return hold
}

func fixtureStateClearHold(hold *HoldEvidence) {
	hold.Disposition = HoldCleared
	hold.Clearance = &HoldClearance{
		Ref: hold.ID + "-cleared", VerifiedRef: hold.ID + "-verified-clearance",
		HoldID: hold.ID, HoldLineage: hold.Lineage, HoldRevision: hold.Revision,
		HoldRecordRef: hold.Ref, RosterRef: hold.RosterRef, CutID: hold.CutID,
		Scope: hold.Scope, Cause: hold.Cause,
	}
}

func requireStateRead(t *testing.T, got ReadAssessment, authority AuthorityState, decision QueryDecision, disclosed bool) {
	t.Helper()
	requireEqual(t, got.Authority, authority)
	requireEqual(t, got.Decision, decision)
	requireEqual(t, got.Disclosure, disclosed)
	if !disclosed {
		requireEqual(t, got.Observation, ObservationUnknown)
	}
}

func requireStateGate(t *testing.T, input AdmissionInput, decision AdmissionState) {
	t.Helper()
	requireEqual(t, AssessAdmission(input).Decision, decision)
}

func fixtureStateC112(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	closed := fixtureStateClosed(target)
	read := fixtureStateRead(target, ActionResultRead)
	got := AssessRead(read)
	requireStateRead(t, got, AuthorityValid, QueryAllowReadOnly, true)
	requireEqual(t, got.Observation, ObservationPresent)
	requireStateGate(t, closed, AdmissionClosed)
	state := AssessState(StateInput{Original: target, Observation: ObservationPresent, Operation: OperationUndetermined, Admission: closed, Read: &read}).State
	requireEqual(t, state.Recovery, RecoveryQueryOnly)
	requireEqual(t, state.AuthorizesMutation(), false)
}

func fixtureStateC113(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := fixtureStateRead(target, ActionResultRead)
	in.Request.AdditionalActions = []string{"RETRY"}
	got := AssessRead(in)
	requireEqual(t, got.Comparison, ComparisonInvalid)
	requireEqual(t, got.Decision, QueryDeny)
	requireEqual(t, got.Disclosure, false)
	requireEqual(t, got.Observation, ObservationUnknown)
	requireEqual(t, AssessAuthority(in.Authority), AuthorityValid)
	requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
}

func fixtureStateC114(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := fixtureStateRead(target, ActionResultRead)
	in.Authority.Time.Min = in.Authority.Grant.NotAfter
	in.Authority.Time.Max = in.Authority.Grant.NotAfter
	requireStateRead(t, AssessRead(in), AuthorityExpired, QueryDeny, false)
	requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	fixtureStateRequireKnownSuccess(t, false)
}

func fixtureStateC125(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	makeRead := func() ReadInput { return fixtureStateRead(target, ActionResultRead) }
	t.Run("release-precedes-request-on-qualified-clock", func(t *testing.T) {
		in := makeRead()
		in.Authority.Time.Ref = "verified-request-time"
		in.Authority.Time.Min, in.Authority.Time.Max = 110, 110
		requireEqual(t, AssessAuthority(in.Authority), AuthorityValid)
		requireEqual(t, AssessAuthority(in.Release.Authority), AuthorityValid)
		got := AssessRead(in)
		requireStateRead(t, got, AuthorityUnverified, QueryDeny, false)
		requireEqual(t, got.Reason, StateReasonAuthority)
		requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	})
	cases := []struct {
		name   string
		mutate func(*ReadInput)
		want   AuthorityState
	}{
		{"restore-cache-without-current-head", func(in *ReadInput) { in.Authority.Head.OutsideRestoreRef = "" }, AuthorityUnverified},
		{"old-writer-epoch", func(in *ReadInput) { in.Authority.Head.Epoch++ }, AuthorityMismatch},
		{"exact-grant-revoked", func(in *ReadInput) { in.Authority.Head.RevokedGrantRefs = []string{in.Authority.Grant.Ref} }, AuthorityRevoked},
		{"release-revoked", func(in *ReadInput) { in.Release.Authority.Head.RevokedGrantRefs = []string{in.Authority.Grant.Ref} }, AuthorityRevoked},
		{"qualified-grant-no-quota", func(in *ReadInput) { in.Route.QuotaRef = "" }, AuthorityValid},
		{"qualified-grant-no-audit", func(in *ReadInput) { in.Route.AuditRef = "" }, AuthorityValid},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			in := makeRead()
			test.mutate(&in)
			got := AssessRead(in)
			requireStateRead(t, got, test.want, QueryDeny, false)
			if test.name == "qualified-grant-no-quota" || test.name == "qualified-grant-no-audit" {
				requireEqual(t, got.Reason, StateReasonReadRoute)
			}
			requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
		})
	}
	t.Run("inventory-continuation-cut-mismatch", func(t *testing.T) {
		scope := goldenQuery().Scope
		in := fixtureStateRead(fixtureStateInventory(scope, "cut-inventory-1"), ActionOwnerInventoryRead)
		requireStateRead(t, AssessRead(in), AuthorityValid, QueryAllowReadOnly, true)
		in.Release.Binding.Target.CutID = "cut-inventory-2"
		got := AssessRead(in)
		requireStateRead(t, got, AuthorityValid, QueryDeny, false)
		requireEqual(t, got.Reason, StateReasonReadBinding)
		requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	})
	t.Run("wrong-result-authority-same-cut", func(t *testing.T) {
		in := makeRead()
		requireStateRead(t, AssessRead(in), AuthorityValid, QueryAllowReadOnly, true)
		in.Release.Observation = ObservationNotFound
		in.Release.WriterID, in.Release.LedgerID = "wrong-writer", "wrong-ledger"
		got := AssessRead(in)
		requireStateRead(t, got, AuthorityValid, QueryDeny, false)
		requireEqual(t, got.Reason, StateReasonReadBack)
		requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	})
	t.Run("changed-immutable-grant-at-release", func(t *testing.T) {
		in := makeRead()
		in.Release.Authority.Grant.NotAfter++
		got := AssessRead(in)
		requireStateRead(t, got, AuthorityMismatch, QueryDeny, false)
		requireEqual(t, got.Comparison, ComparisonConflict)
		requireEqual(t, got.Reason, StateReasonConflict)
		requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	})
	t.Run("missing-current-present-coverage", func(t *testing.T) {
		in := makeRead()
		in.Release.CoverageRef = ""
		got := AssessRead(in)
		requireStateRead(t, got, AuthorityValid, QueryDeny, false)
		requireEqual(t, got.Reason, StateReasonReadBack)
		requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
	})
}

func fixtureStateC126(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	actions := []string{"CLEANUP", "RESOURCE_ACQUISITION", "STAMP_REFRESH", "ADMISSION_OPEN", "LEDGER_MUTATION", "NEW_OPERATION"}
	for _, action := range actions {
		t.Run(action, func(t *testing.T) {
			in := fixtureStateRead(target, ActionResultRead)
			in.Request.AdditionalActions = []string{action}
			got := AssessRead(in)
			requireEqual(t, got.Comparison, ComparisonInvalid)
			requireEqual(t, got.Decision, QueryDeny)
			requireEqual(t, got.Disclosure, false)
			requireEqual(t, got.Observation, ObservationUnknown)
			requireStateGate(t, fixtureStateClosed(target), AdmissionClosed)
		})
	}
}

func fixtureStateC130(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := fixtureStateAdmission(target)
	first := fixtureStateHold("hold-1", target, true)
	in.Holds = []HoldEvidence{first}
	single := AssessAdmission(in)
	requireEqual(t, single.Decision, AdmissionOpen)
	in.Holds = []HoldEvidence{first, first}
	duplicated := AssessAdmission(in)
	requireEqual(t, duplicated.Decision, single.Decision)
	requireEqual(t, duplicated.Comparison, single.Comparison)
	requireStateSameRefs(t, duplicated.Refs, single.Refs)

	opposing := first
	opposing.Ref = "opposing-hold-1"
	opposing.Disposition, opposing.Clearance = HoldPending, nil
	for _, closed := range []bool{false, true} {
		review := in
		review.Holds = []HoldEvidence{first, opposing}
		want := AdmissionHeld
		if closed {
			review.Gates = append(review.Gates, fixtureStateGate(target, AdmissionClosed, "closed-1"))
			want = AdmissionClosed
		}
		got := AssessAdmission(review)
		requireEqual(t, got.Decision, want)
		requireEqual(t, got.Comparison, ComparisonConflict)
		requireStateHasRef(t, got.Refs, first.Ref)
		requireStateHasRef(t, got.Refs, opposing.Ref)

		review.Holds[0], review.Holds[1] = review.Holds[1], review.Holds[0]
		reordered := AssessAdmission(review)
		requireEqual(t, reordered.Decision, got.Decision)
		requireEqual(t, reordered.Comparison, got.Comparison)
		requireStateSameRefs(t, reordered.Refs, got.Refs)
	}
}

func requireStateSameRefs(t *testing.T, got, want []string) {
	t.Helper()
	requireEqual(t, len(got), len(want))
	for i := range got {
		requireEqual(t, got[i], want[i])
	}
}

func requireStateHasRef(t *testing.T, refs []string, want string) {
	t.Helper()
	for _, ref := range refs {
		if ref == want {
			return
		}
	}
	t.Fatalf("missing reference %q in %q", want, refs)
}

func fixtureStateC131(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := fixtureStateAdmission(target)
	// One current point's positive record cannot substitute for the complete release roster.
	in.Gates[0].Ref = "point-a-active"
	in.RosterReadBackRef = ""
	requireStateGate(t, in, AdmissionHeld)
	in.Gates = append(in.Gates, fixtureStateGate(target, AdmissionClosed, "point-a-closed"))
	requireStateGate(t, in, AdmissionClosed)
}

func fixtureStateC132(t *testing.T) {
	fixtureStateUH06(t)
	first := fixtureStateEffect(goldenQuery(), "cut-old")
	prospective := fixtureStateDifferentOrigin(first, "op-successor", "cut-current")
	in := fixtureStateAdmission(prospective)
	in.Gates = append(in.Gates, fixtureStateGate(prospective, AdmissionClosed, "closed-current"))
	got := AssessAdmission(in)
	requireEqual(t, got.Decision, AdmissionClosed)
	requireEqual(t, got.Comparison, ComparisonConflict)
	requireStateHasRef(t, got.Refs, "closed-current")
	requireStateHasRef(t, got.Refs, "open-1")
	t.Run("current-open-claim-from-different-roster", func(t *testing.T) {
		in := fixtureStateAdmission(prospective)
		in.Gates[0].RosterRef, in.Gates[0].RosterReadBackRef = "competing-roster", "competing-roster-read"
		requireStateGate(t, in, AdmissionHeld)
		in.Gates = append(in.Gates, fixtureStateGate(prospective, AdmissionClosed, "closed-current"))
		got := AssessAdmission(in)
		requireEqual(t, got.Decision, AdmissionClosed)
		requireEqual(t, got.Comparison, ComparisonConflict)
		requireStateHasRef(t, got.Refs, "closed-current")
		requireStateHasRef(t, got.Refs, "open-1")
	})
}

func fixtureStateC134(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	closed := fixtureStateClosed(target)
	t.Run("read-expires-only", func(t *testing.T) {
		read := fixtureStateRead(target, ActionResultRead)
		read.Authority.Time = TrustedTime{Clock: "time-1", Ref: "verified-now", Min: 120, Max: 120}
		effect := fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment)
		effect.Time = read.Authority.Time
		effect.Grant.NotAfter = 130
		requireStateRead(t, AssessRead(read), AuthorityExpired, QueryDeny, false)
		requireEqual(t, AssessAuthority(effect), AuthorityValid)
		requireStateGate(t, closed, AdmissionClosed)
	})
	t.Run("effect-expires-only", func(t *testing.T) {
		read := fixtureStateRead(target, ActionResultRead)
		effect := fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment)
		effect.Grant.NotAfter = read.Authority.Time.Min
		requireStateRead(t, AssessRead(read), AuthorityValid, QueryAllowReadOnly, true)
		requireEqual(t, AssessAuthority(effect), AuthorityExpired)
		requireStateGate(t, closed, AdmissionClosed)
	})
	t.Run("no-start-freshness-expires-only", func(t *testing.T) {
		fixtureStateRequireNoStartExpired(t)
		requireStateRead(t, AssessRead(fixtureStateRead(target, ActionResultRead)), AuthorityValid, QueryAllowReadOnly, true)
		requireStateGate(t, closed, AdmissionClosed)
	})
	t.Run("retention-expires-only", func(t *testing.T) {
		fixtureStateRequireKnownSuccess(t, true)
		read := fixtureStateRead(target, ActionResultRead)
		authority := fixtureStateAuthority(RoleQuery, target, ActionResultRead, PurposeHistoricalInquiry)
		read.Authority, read.Request.Binding = authority, authority.Expected
		read.Release.Authority, read.Release.Binding = authority, authority.Expected
		read.ResultView.Binding = authority.Expected
		requireStateRead(t, AssessRead(read), AuthorityValid, QueryAllowReadOnly, true)
		read.Release.RetentionRef = ""
		got := AssessRead(read)
		requireStateRead(t, got, AuthorityValid, QueryDeny, false)
		requireEqual(t, got.Reason, StateReasonReadBack)
		requireStateGate(t, closed, AdmissionClosed)
	})
}

func fixtureStateQueryFacts(in ResultQueryInput, facts ...EffectEvidence) ResultQueryResult {
	in.Evidence = facts
	return EvaluateResultQuery(in)
}

func fixtureStateRequireKnownSuccess(t *testing.T, retentionExpired bool) {
	t.Helper()
	known := rqFixtureInput(ObservationPresent)
	success := rqFixtureFact(known, "known-success", EvidenceSucceeded)
	now := fixtureStateQueryFacts(known, success)
	rqFixtureView(t, now, ObservationPresent, OperationSucceeded)
	unavailable := rqFixtureInput(ObservationUnknown)
	wantEffect, wantRead := AuthorityValid, AuthorityValid
	if retentionExpired {
		unavailable.Retention = RetentionExpired
	} else {
		wantEffect, wantRead = AuthorityRevoked, AuthorityExpired
		unavailable.EffectAuthority, unavailable.ReadApplicability = wantEffect, wantRead
		unavailable.Closed = rqFixtureClosed(unavailable)
	}
	success.Qualification.Applicability = EvidenceHistorical
	got := fixtureStateQueryFacts(unavailable, success)
	requireEqual(t, got.Observation, ObservationUnknown)
	rqFixtureHistory(t, got, success.Ref, OperationSucceeded)
	requireEqual(t, got.ReadApplicability, wantRead)
	requireEqual(t, got.EffectAuthority, wantEffect)
	if !retentionExpired {
		requireEqual(t, got.Admission, AdmissionClosed)
	}
}

func fixtureStateRequireNoStartExpired(t *testing.T) {
	t.Helper()
	in := rqFixtureN0Input(ObservationNotFound)
	current := EvaluateResultQuery(in)
	rqFixtureView(t, current, ObservationNotFound, OperationNotStarted)
	rqFixtureActiveN0(t, current, in.NoStart[0].Ref)
	proof := in.NoStart[0]
	expiry := uint64(100)
	proof.ExpiresAt = &expiry
	in.NoStart = []NoStartProof{proof}
	in.Now = &expiry
	in.Freshness = FreshnessExpired
	got := EvaluateResultQuery(in)
	requireEqual(t, got.Operation, OperationUndetermined)
	requireEqual(t, got.ActiveNoStart, nil)
	requireEqual(t, got.EffectAuthority, AuthorityValid)
	requireEqual(t, got.ReadApplicability, AuthorityValid)
	rqFixtureN0History(t, got, proof.Ref)
}

func fixtureStateSnapshot(input ResultQueryResult, effect AuthorityInput, admission AdmissionInput, read *ReadInput) StateAssessment {
	original := admission.Binding.Target
	if read != nil {
		original = read.Request.Binding.Target
	}
	return AssessState(StateInput{
		Original: original, Observation: input.Observation, Operation: input.Operation,
		EffectAuthority: effect, Admission: admission, Read: read,
	})
}

func fixtureStateUH01(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	input := rqFixtureInput(ObservationUnknown)
	input.EffectAuthority, input.ReadApplicability = AuthorityUnverified, AuthorityUnverified
	observed := EvaluateResultQuery(input)
	rqFixtureView(t, observed, ObservationUnknown, OperationUndetermined)
	held := AdmissionInput{Binding: fixtureStateGate(target, AdmissionClosed, "potential-gate").Binding}
	held.Holds = []HoldEvidence{fixtureStateHold("hold-q1", target, false)}
	base := fixtureStateSnapshot(observed, AuthorityInput{}, held, nil).State
	requireFixtureValue(t, base, State{
		Observation: ObservationUnknown, Operation: OperationUndetermined, Authority: AuthorityUnverified,
		Admission: AdmissionHeld, Recovery: RecoveryNone,
	})
	read := fixtureStateRead(target, ActionResultRead)
	read.Release = nil
	query := fixtureStateSnapshot(observed, AuthorityInput{}, held, &read).State
	base.Recovery = RecoveryQueryOnly
	requireFixtureValue(t, query, base)
	requireEqual(t, query.AuthorizesMutation(), false)
}

func fixtureStateUH02(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	input := rqFixtureInput(ObservationUnknown)
	input.EffectAuthority, input.ReadApplicability = AuthorityUnverified, AuthorityUnverified
	observed := EvaluateResultQuery(input)
	closed := fixtureStateClosed(target)
	for _, variant := range []struct {
		name          string
		wantAuthority AuthorityState
		wantRecovery  RecoveryState
		edit          func(*ReadInput)
	}{
		{"no-authority", AuthorityUnverified, RecoveryNone, func(in *ReadInput) { in.Authority = AuthorityInput{} }},
		{"current-read-authority", AuthorityValid, RecoveryQueryOnly, func(*ReadInput) {}},
		{"exclusive-cut", AuthorityExpired, RecoveryNone, func(in *ReadInput) {
			in.Authority.Time.Min, in.Authority.Time.Max = 120, 120
		}},
	} {
		t.Run(variant.name, func(t *testing.T) {
			read := fixtureStateRead(target, ActionResultRead)
			read.Release = nil
			variant.edit(&read)
			requireEqual(t, AssessRead(read).Authority, variant.wantAuthority)
			got := fixtureStateSnapshot(observed, AuthorityInput{}, closed, &read).State
			requireFixtureValue(t, got, State{
				Observation: ObservationUnknown, Operation: OperationUndetermined, Authority: AuthorityUnverified,
				Admission: AdmissionClosed, Recovery: variant.wantRecovery,
			})
		})
	}
}

func fixtureStateUH03(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	in := rqFixtureInput(ObservationPresent)
	in.EffectAuthority = AuthorityRevoked
	start := rqFixtureStart(in, "historically-certified-start", 99)
	got := fixtureStateQueryFacts(in, start)
	rqFixtureView(t, got, ObservationPresent, OperationStarted)
	requireEqual(t, got.EffectAuthority, AuthorityRevoked)
	rqFixtureHistory(t, got, start.Ref, OperationStarted)
	effect := fixtureStateAuthority(RoleExecution, target, ActionStart, PurposeCurrentAssessment)
	effect.Head.RevokedGrantRefs = []string{effect.Grant.Ref}
	gate := fixtureStateAdmission(target)
	gate.Holds = []HoldEvidence{fixtureStateHold("unresolved-origin", target, false)}
	without := fixtureStateSnapshot(got, effect, gate, nil).State
	requireFixtureValue(t, without, State{
		Observation: ObservationPresent, Operation: OperationStarted, Authority: AuthorityRevoked,
		Admission: AdmissionHeld, Recovery: RecoveryNone,
	})
	read := fixtureStateRead(target, ActionResultRead)
	read.Release = nil
	with := fixtureStateSnapshot(got, effect, gate, &read).State
	without.Recovery = RecoveryQueryOnly
	requireFixtureValue(t, with, without)
	t.Run("same-revoked-grant-cannot-confer-open", func(t *testing.T) {
		admission := fixtureStateAdmission(target)
		requireStateGate(t, admission, AdmissionOpen)
		result := fixtureStateSnapshot(got, effect, admission, nil)
		requireEqual(t, result.State.Authority, AuthorityRevoked)
		requireEqual(t, result.State.Admission, AdmissionHeld)
		requireEqual(t, result.Comparison, ComparisonConflict)

		admission.Authorization.Grant.Ref = "independent-execution-grant"
		result = fixtureStateSnapshot(got, effect, admission, nil)
		requireEqual(t, result.State.Authority, AuthorityRevoked)
		requireEqual(t, result.State.Admission, AdmissionOpen)
		requireEqual(t, result.Comparison, ComparisonCoherent)
	})
}

func fixtureStateUH05(t *testing.T) {
	in := rqFixtureInput(ObservationNotFound)
	got := EvaluateResultQuery(in)
	rqFixtureView(t, got, ObservationNotFound, OperationUndetermined)
	requireEqual(t, got.ActiveNoStart, nil)
	requireEqual(t, got.Admission, AdmissionHeld)
}

func fixtureStateUH07(t *testing.T) {
	in := rqFixtureN0Input(ObservationNotFound)
	got := EvaluateResultQuery(in)
	rqFixtureView(t, got, ObservationNotFound, OperationNotStarted)
	target := fixtureStateDifferentOrigin(fixtureStateEffect(goldenQuery(), "cut-q1"), "op-next", "cut-q2")
	gate := fixtureStateAdmission(target)
	gate.Holds = []HoldEvidence{fixtureStateHold("other-hold-unresolved", target, false)}
	requireStateGate(t, gate, AdmissionHeld)
	if got.ActiveNoStart == nil {
		t.Fatal("the result has a separately qualified no-start proof")
	}
}

func fixtureStateUH08(t *testing.T) {
	in := rqFixtureN0Input(ObservationNotFound)
	old := rqFixtureFact(in, "historical-pending", EvidencePending)
	old.Qualification.Applicability = EvidenceHistorical
	in.Freshness = FreshnessExpired
	got := fixtureStateQueryFacts(in, old)
	requireEqual(t, got.Operation, OperationUndetermined)
	requireEqual(t, got.ActiveNoStart, nil)
	rqFixtureHistory(t, got, old.Ref, OperationPending)
	rqFixtureN0History(t, got, in.NoStart[0].Ref)
}

func fixtureStateUH09(t *testing.T) {
	for _, name := range []string{"retry-budget-exhausted", "lookup-timeout", "operator-signed-failure"} {
		t.Run(name, func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			switch name {
			case "retry-budget-exhausted":
				target := fixtureStateEffect(goldenQuery(), "cut-q1")
				retry := RetryInput{
					Original: target, Requested: target, Status: ComparisonUnknown, Operation: OperationUndetermined,
					Attempt: AttemptConsumed, ConsumptionRef: "budget-exhausted", Admission: fixtureStateClosed(target),
				}
				requireEqual(t, AssessRetry(retry).Eligible, false)
			case "lookup-timeout":
				in.Lookup = nil
			case "operator-signed-failure":
				failure := rqFixtureFact(in, "operator-assertion-only", EvidenceFailed)
				failure.Qualification = Qualification{Applicability: EvidenceUnverified, ProofRef: "operator-signature-only"}
				in.Evidence = []EffectEvidence{failure}
			}
			got := EvaluateResultQuery(in)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.Admission, AdmissionHeld)
		})
	}
}

func fixtureStateUH10(t *testing.T) {
	for _, check := range []struct {
		name          string
		qualification Qualification
	}{
		{"control-plane-ack-only", Qualification{Applicability: EvidenceUnverified, ProofRef: "cp-ack"}},
		{"external-resource-live-only", Qualification{Applicability: EvidenceRejected, ProofRef: "provider-observation"}},
		{"restore-stale-positive", Qualification{Applicability: EvidenceUnverified, ProofRef: "restore-local-only"}},
	} {
		t.Run(check.name, func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			proposed := rqFixtureFact(in, check.name, EvidenceSucceeded)
			proposed.Qualification = check.qualification
			got := fixtureStateQueryFacts(in, proposed)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.Admission, AdmissionHeld)
		})
	}
}

func fixtureStateUH11(t *testing.T) {
	t.Run("unverified-no-start", func(t *testing.T) {
		in := rqFixtureN0Input(ObservationUnknown)
		in.NoStart[0].Qualification.Applicability = EvidenceUnverified
		got := EvaluateResultQuery(in)
		rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
		requireEqual(t, got.ActiveNoStart, nil)
		requireEqual(t, got.Admission, AdmissionHeld)
	})
	t.Run("unauthenticated-miss", func(t *testing.T) {
		in := rqFixtureInput(ObservationNotFound)
		in.Lookup.Qualification.Applicability = EvidenceUnverified
		got := EvaluateResultQuery(in)
		rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
		requireEqual(t, got.ActiveNoStart, nil)
		requireEqual(t, got.Admission, AdmissionHeld)
	})
}

func fixtureStateUH12(t *testing.T) {
	in := rqFixtureInput(ObservationPresent)
	start := rqFixtureStart(in, "start-01", 99)
	terminal := rqFixtureFact(in, "terminal-01", EvidenceSucceeded)
	starting := fixtureStateQueryFacts(in, start)
	rqFixtureView(t, starting, ObservationPresent, OperationStarted)
	finished := fixtureStateQueryFacts(in, start, terminal)
	rqFixtureView(t, finished, ObservationPresent, OperationSucceeded)
	rqFixtureHistory(t, finished, start.Ref, OperationStarted)
	rqFixtureHistory(t, finished, terminal.Ref, OperationSucceeded)
	requireEqual(t, finished.Admission, AdmissionHeld)
	in.Lookup = nil
	unseen := fixtureStateQueryFacts(in, start, terminal)
	rqFixtureView(t, unseen, ObservationUnknown, OperationSucceeded)
	rqFixtureHistory(t, unseen, terminal.Ref, OperationSucceeded)
	requireEqual(t, unseen.Admission, AdmissionHeld)
}

func fixtureStateUH24(t *testing.T) {
	for _, check := range []struct {
		name     string
		observed ObservationState
		want     ObservationState
		stale    bool
	}{
		{"authenticated-miss", ObservationNotFound, ObservationNotFound, false},
		{"lookup-unavailable", ObservationUnknown, ObservationUnknown, false},
		{"old-miss", ObservationNotFound, ObservationUnknown, true},
	} {
		t.Run(check.name, func(t *testing.T) {
			in := rqFixtureInput(check.observed)
			if check.stale {
				in.Lookup.Qualification.Applicability = EvidenceHistorical
			}
			known := rqFixtureFact(in, "known-success", EvidenceSucceeded)
			known.Qualification.Applicability = EvidenceHistorical
			got := fixtureStateQueryFacts(in, known)
			requireEqual(t, got.Observation, check.want)
			rqFixtureHistory(t, got, known.Ref, OperationSucceeded)
			requireEqual(t, got.Admission, AdmissionHeld)
		})
	}
}

func fixtureStateUH13(t *testing.T) {
	for _, isClosed := range []bool{false, true} {
		wantAdmission := AdmissionHeld
		if isClosed {
			wantAdmission = AdmissionClosed
		}
		run := func(in ResultQueryInput) ResultQueryResult {
			if isClosed {
				in.Closed = rqFixtureClosed(in)
			}
			return EvaluateResultQuery(in)
		}
		in := rqFixtureN0Input(ObservationUnknown)
		start := rqFixtureStart(in, "start-later-other-domain", 101)
		start.Ref.Lineage, start.Ref.Revision = "other-lineage", 999
		start.Ordering.Domain.ID, start.Ordering.Bridge = "other-order", nil
		in.Evidence = []EffectEvidence{start}
		incomparable := run(in)
		requireEqual(t, incomparable.Comparison, ComparisonUnknown)
		rqFixtureView(t, incomparable, ObservationUnknown, OperationUndetermined)
		rqFixtureHistory(t, incomparable, start.Ref, OperationStarted)
		requireEqual(t, incomparable.Admission, wantAdmission)

		in = rqFixtureInput(ObservationUnknown)
		different := rqFixtureFact(in, "wrong-origin-failure", EvidenceFailed)
		different.Binding.Key.OriginalOperationID = "another-original"
		in.Evidence = []EffectEvidence{different}
		unrelated := run(in)
		requireEqual(t, unrelated.Comparison, ComparisonUnknown)
		rqFixtureView(t, unrelated, ObservationUnknown, OperationUndetermined)
		requireEqual(t, len(unrelated.History), 0)
		requireEqual(t, unrelated.Admission, wantAdmission)

		in = rqFixtureInput(ObservationPresent)
		failed := rqFixtureFact(in, "certified-failed", EvidenceFailed)
		succeeded := rqFixtureFact(in, "certified-succeeded", EvidenceSucceeded)
		in.Evidence = []EffectEvidence{failed, succeeded}
		conflict := run(in)
		requireEqual(t, conflict.Comparison, ComparisonConflict)
		rqFixtureView(t, conflict, ObservationUnknown, OperationUndetermined)
		rqFixtureHistory(t, conflict, failed.Ref, OperationFailed)
		rqFixtureHistory(t, conflict, succeeded.Ref, OperationSucceeded)
		requireEqual(t, conflict.Admission, wantAdmission)
	}
}

func fixtureStateUH14(t *testing.T) {
	target := fixtureStateEffect(goldenQuery(), "cut-q1")
	closed := fixtureStateClosed(target)
	for _, variant := range []struct {
		name   string
		mutate func(*ResultQueryInput)
	}{
		{"unknown-version", func(in *ResultQueryInput) { in.Version++ }},
		{"invalid-key", func(in *ResultQueryInput) { in.Binding.Key.OriginalOperationID = "Incorrect!" }},
		{"missing-binding", func(in *ResultQueryInput) { in.Binding.Boundary = "" }},
	} {
		t.Run(variant.name, func(t *testing.T) {
			in := rqFixtureInput(ObservationUnknown)
			variant.mutate(&in)
			got := EvaluateResultQuery(in)
			requireEqual(t, got.Comparison, ComparisonInvalid)
			rqFixtureView(t, got, ObservationUnknown, OperationUndetermined)
			requireEqual(t, got.ActiveNoStart, nil)
			requireStateGate(t, closed, AdmissionClosed)
		})
	}
	state := State{Observation: ObservationState("INVALID"), Operation: OperationFailed, Authority: AuthorityValid, Admission: AdmissionClosed, Recovery: RecoveryNone}
	requireEqual(t, state.Valid(), false)
	requireEqual(t, state.Equal(state), false)
	assessment := AssessState(StateInput{Original: target, Admission: closed, Observation: state.Observation, Operation: state.Operation})
	requireEqual(t, assessment.Comparison, ComparisonInvalid)
	requireEqual(t, assessment.State.Admission, AdmissionClosed)
	requireEqual(t, assessment.State.Operation, OperationUndetermined)
}

func fixtureStateUH20(t *testing.T) {
	effect := fixtureStateAuthority(RoleExecution, fixtureStateEffect(goldenQuery(), "cut-q1"), ActionStart, PurposeCurrentAssessment)
	effect.Head.RevokedGrantRefs = []string{effect.Grant.Ref}
	requireEqual(t, AssessAuthority(effect), AuthorityRevoked)
	for _, closed := range []bool{false, true} {
		in := cleanupQualifiedFixture()
		in.AcquisitionOutcome = OperationUndetermined
		in.Closed = closed
		got := AssessCleanup(in)
		wantAdmission := AdmissionHeld
		if closed {
			wantAdmission = AdmissionClosed
		}
		requireEqual(t, got.Recovery, RecoveryCleanupEligible)
		requireEqual(t, got.Reason, CleanupReasonInitialEligible)
		requireEqual(t, got.AcquisitionOutcome, OperationUndetermined)
		requireEqual(t, got.Admission, wantAdmission)
		requireEqual(t, got.RetryEligible, false)
	}
	t.Run("closed-policy-unproven", func(t *testing.T) {
		in := cleanupQualifiedFixture()
		in.AcquisitionOutcome = OperationUndetermined
		in.Closed = true
		in.ClosedPolicyAllows = false
		got := AssessCleanup(in)
		requireEqual(t, got.Recovery, RecoveryNone)
		requireEqual(t, got.Reason, CleanupReasonPolicy)
		requireEqual(t, got.Admission, AdmissionClosed)
		requireEqual(t, got.RetryEligible, false)
	})
}

func fixtureStateUH21(t *testing.T) {
	for _, check := range []struct {
		name   string
		mutate func(*CleanupAssessmentInput)
	}{
		{"different-origin", func(in *CleanupAssessmentInput) {
			other := *in.RecoveryKey
			other.OriginalOperationID = "op-other"
			in.RecoveryKey = &other
		}},
		{"wrong-verb", func(in *CleanupAssessmentInput) {
			other := *in.RecoveryKey
			other.VerbID = "release"
			in.RecoveryKey = &other
		}},
		{"wrong-holder", func(in *CleanupAssessmentInput) { in.RecoveryAuthority = AuthorityMismatch }},
		{"outer-deadline-unknown", func(in *CleanupAssessmentInput) { in.DeadlineEnforced = false }},
		{"grant-expired", func(in *CleanupAssessmentInput) { in.RecoveryAuthority = AuthorityExpired }},
	} {
		t.Run(check.name, func(t *testing.T) {
			in := cleanupQualifiedFixture()
			check.mutate(&in)
			in.Closed = true
			withoutRead := AssessCleanup(in)
			requireEqual(t, withoutRead.Recovery, RecoveryNone)
			requireEqual(t, withoutRead.RetryEligible, false)
			requireEqual(t, withoutRead.Admission, AdmissionClosed)
			cleanupAllowFixtureRead(&in)
			withRead := AssessCleanup(in)
			requireEqual(t, withRead.Recovery, RecoveryQueryOnly)
			requireEqual(t, withRead.RetryEligible, false)
			requireEqual(t, withRead.Admission, AdmissionClosed)
		})
	}
}

func fixtureStateCleanupReplacement(t *testing.T) {
	t.Helper()
	t.Run("replacement-with-unresolved-predecessor", func(t *testing.T) {
		in := cleanupQualifiedFixture()
		existing := in.Registration.Key
		existing.SlotID = "cleanup-prior"
		in.Registration.Continuity = CleanupPriorUnresolved
		in.Registration.Predecessor = &existing
		got := AssessCleanup(in)
		requireEqual(t, CompareCleanupBinding(in.Binding), CleanupBindingMatch)
		requireEqual(t, got.Binding, CleanupBindingMismatch)
		requireEqual(t, got.Reason, CleanupReasonReplacement)
		requireEqual(t, got.Recovery, RecoveryNone)
		requireEqual(t, got.Admission, AdmissionClosed)
		requireEqual(t, got.RetryEligible, false)
	})
	t.Run("replacement-with-unknown-continuity", func(t *testing.T) {
		in := cleanupQualifiedFixture()
		in.Registration.Continuity = CleanupContinuityUnknown
		got := AssessCleanup(in)
		requireEqual(t, CompareCleanupBinding(in.Binding), CleanupBindingMatch)
		requireEqual(t, got.RegistrationStatus, CleanupBindingUnknown)
		requireEqual(t, got.Reason, CleanupReasonContinuityUnknown)
		requireEqual(t, got.Recovery, RecoveryNone)
		requireEqual(t, got.Admission, AdmissionClosed)
		requireEqual(t, got.RetryEligible, false)

		origin := in.Binding.Cleanup
		origin.SlotID = "cleanup-prior"
		oldQuery := fixtureStateRead(fixtureStateEffect(origin, "cut-prior-cleanup"), ActionResultRead)
		read := AssessRead(oldQuery)
		requireEqual(t, read.Decision, QueryAllowReadOnly)
		requireEqual(t, read.Disclosure, true)
		in.ReadKey, in.ReadApplicability = &origin, read.Authority
		replacement := AssessCleanup(in)
		requireEqual(t, replacement.RegistrationStatus, CleanupBindingUnknown)
		requireEqual(t, replacement.Reason, CleanupReasonContinuityUnknown)
		requireEqual(t, replacement.Recovery, RecoveryNone)
		requireEqual(t, replacement.RetryEligible, false)
		requireEqual(t, replacement.Admission, AdmissionClosed)
	})
}

func fixtureStateUH26(t *testing.T) {
	in := cleanupQualifiedFixture()
	in.Lifecycle = CleanupTerminal
	in.Registration.Continuity = CleanupSameRegistered
	in.Terminal = OperationSucceeded
	in.ResourceReleased, in.TailResolved = true, true
	cleanupAllowFixtureRead(&in)
	got := AssessCleanup(in)
	requireEqual(t, got.Recovery, RecoveryReconciled)
	requireEqual(t, got.HistoryOperation, OperationSucceeded)
	requireEqual(t, got.OutcomeAvailable, true)
	requireEqual(t, got.RetryEligible, false)
	requireEqual(t, got.Admission, AdmissionClosed)
	succeeded := fixtureStateEffect(goldenQuery(), "cut-q1")
	successor := fixtureStateDifferentOrigin(succeeded, "op-next", "cut-q2")
	holdGate := fixtureStateAdmission(successor)
	holdGate.Gates = nil
	holdGate.Holds = []HoldEvidence{fixtureStateHold("unrelated-hold", successor, false)}
	requireStateGate(t, holdGate, AdmissionHeld)
}
