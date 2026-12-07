package effectcontract

import (
	"bytes"
	"slices"
	"sort"
)

// ComparisonStatus describes a comparison of supplied facts. It is not an authorization.
type ComparisonStatus string

const (
	ComparisonInvalid  ComparisonStatus = "INVALID"
	ComparisonUnknown  ComparisonStatus = "UNKNOWN"
	ComparisonConflict ComparisonStatus = "CONFLICT"
	ComparisonCoherent ComparisonStatus = "COHERENT"
)

// ResultReason identifies the decisive comparison or the disposition of one candidate.
type ResultReason string

const (
	ReasonInvalidRequest     ResultReason = "INVALID_REQUEST"
	ReasonWrongBinding       ResultReason = "WRONG_BINDING"
	ReasonUnverified         ResultReason = "UNVERIFIED_EVIDENCE"
	ReasonRejectedEvidence   ResultReason = "REJECTED_EVIDENCE"
	ReasonConflictingProofs  ResultReason = "CONFLICTING_PROOFS"
	ReasonPayloadConflict    ResultReason = "CONFLICTING_PAYLOAD"
	ReasonOccurrenceConflict ResultReason = "OCCURRENCE_CONSTRAINT_CONFLICT"
	ReasonBeforeOrAtCut      ResultReason = "START_BEFORE_OR_AT_CUT"
	ReasonAfterCut           ResultReason = "START_AFTER_CUT"
	ReasonPreStartConflict   ResultReason = "PRESTART_START_CONFLICT"
	ReasonPreStartUnknown    ResultReason = "PRESTART_COMPARISON_UNKNOWN"
	ReasonPreStartTerminal   ResultReason = "PRESTART_TERMINAL"
	ReasonTerminalFailure    ResultReason = "TERMINAL_FAILURE"
	ReasonIncomparable       ResultReason = "INCOMPARABLE_EVIDENCE"
	ReasonNoStart            ResultReason = "QUALIFIED_NO_START"
	ReasonCertifiedProgress  ResultReason = "CERTIFIED_PROGRESS"
	ReasonAcceptedEvidence   ResultReason = "ACCEPTED_EVIDENCE"
	ReasonNoCurrentResult    ResultReason = "NO_CURRENT_RESULT"
)

// ResourceInstance identifies one incarnation in a named resource lineage.
type ResourceInstance struct {
	ID, Lineage string
	Generation  uint64
}

func (r ResourceInstance) valid() bool {
	return validCanonicalID(r.ID) && validCanonicalID(r.Lineage) && r.Generation != 0
}

// ResultBinding is the exact original effect, not its current holder or caller.
// Payload, when supplied, is a complete canonical frame under the independently
// supplied profile. A missing payload cannot support current positive evidence.
type ResultBinding struct {
	Key                     EffectQueryKey
	Payload                 []byte
	AcquisitionID, Boundary string
	Resource                ResourceInstance
}

func (b ResultBinding) valid() bool {
	if !b.Key.Valid() || !b.Resource.valid() || !validCanonicalID(b.Boundary) {
		return false
	}
	switch b.Key.Kind {
	case OccurrenceAcquisition:
		return b.AcquisitionID == b.Key.SlotID
	case OccurrenceCleanup:
		return b.AcquisitionID == b.Key.OriginalAcquisitionID
	default:
		return b.AcquisitionID == "" || validCanonicalID(b.AcquisitionID)
	}
}

func (b ResultBinding) sameTarget(other ResultBinding) bool {
	return b.Key.Equal(other.Key) && b.Boundary == other.Boundary &&
		b.AcquisitionID == other.AcquisitionID && b.Resource == other.Resource
}

func (b ResultBinding) sameAs(other ResultBinding) bool {
	return b.sameTarget(other) && bytes.Equal(b.Payload, other.Payload)
}

func (b ResultBinding) payloadValid(profile PayloadProfile) bool {
	if !profile.ValidFor(b.Key) {
		return false
	}
	_, err := DecodePayload(profile, b.Payload)
	return err == nil
}

// OrderKind separates a monotonic sequence from a calibrated time domain.
type OrderKind string

const (
	OrderSequence    OrderKind = "SEQUENCE"
	OrderTrustedTime OrderKind = "TRUSTED_TIME"
)

// OrderDomain scopes coordinates to the stated ordering authority and epoch/era.
type OrderDomain struct {
	Kind          OrderKind
	Authority, ID string
	Epoch         uint64
}

func (d OrderDomain) valid() bool {
	return (d.Kind == OrderSequence || d.Kind == OrderTrustedTime) &&
		validCanonicalID(d.Authority) && validCanonicalID(d.ID) && d.Epoch != 0
}

// OrderBounds is a closed interval. An absent endpoint represents no proven bound.
type OrderBounds struct {
	HasLower, HasUpper bool
	Lower, Upper       uint64
}

// ExactOrder constructs a singleton coordinate without assigning it an ordering domain.
func ExactOrder(value uint64) OrderBounds {
	return OrderBounds{HasLower: true, HasUpper: true, Lower: value, Upper: value}
}

func (b OrderBounds) valid(domain OrderDomain) bool {
	if !domain.valid() || !b.HasLower && b.Lower != 0 || !b.HasUpper && b.Upper != 0 {
		return false
	}
	if domain.Kind == OrderSequence && (b.HasLower && b.Lower == 0 || b.HasUpper && b.Upper == 0) {
		return false
	}
	return !b.HasLower || !b.HasUpper || b.Lower <= b.Upper
}

func (b OrderBounds) present() bool {
	return b.HasLower || b.HasUpper
}

func (b OrderBounds) meet(other OrderBounds) (OrderBounds, bool) {
	if other.HasLower && (!b.HasLower || other.Lower > b.Lower) {
		b.Lower, b.HasLower = other.Lower, true
	}
	if other.HasUpper && (!b.HasUpper || other.Upper < b.Upper) {
		b.Upper, b.HasUpper = other.Upper, true
	}
	return b, !b.HasLower || !b.HasUpper || b.Lower <= b.Upper
}

// TargetCut is a scope-bound inclusive observation boundary.
type TargetCut struct {
	Binding                                                ResultBinding
	ID                                                     string
	Revision, WriterEpoch, AdmissionEpoch, RevocationEpoch uint64
	Domain                                                 OrderDomain
	Position                                               OrderBounds
}

// Valid checks the cut structure without evaluating its authority or freshness.
func (c TargetCut) Valid() bool {
	return c.Binding.valid() && validCanonicalID(c.ID) && c.Revision != 0 &&
		c.WriterEpoch != 0 && c.AdmissionEpoch != 0 && c.RevocationEpoch != 0 &&
		c.Position.HasLower && c.Position.HasUpper && c.Position.valid(c.Domain) &&
		(c.Domain.Kind != OrderSequence || c.Position.Lower == c.Position.Upper)
}

func (c TargetCut) sameAs(other TargetCut) bool {
	return c.Binding.sameAs(other.Binding) && c.ID == other.ID &&
		c.Revision == other.Revision && c.WriterEpoch == other.WriterEpoch &&
		c.AdmissionEpoch == other.AdmissionEpoch && c.RevocationEpoch == other.RevocationEpoch &&
		c.Domain == other.Domain && c.Position == other.Position
}

// EvidenceRef is an immutable reference within a named authority and lineage.
type EvidenceRef struct {
	Authority, Lineage, ID string
	Revision               uint64
}

func (r EvidenceRef) valid() bool {
	return validCanonicalID(r.Authority) && validCanonicalID(r.Lineage) &&
		validCanonicalID(r.ID) && r.Revision != 0
}

// EvidenceApplicability records the result of qualification supplied by the evidence verifier.
type EvidenceApplicability string

const (
	EvidenceUnverified EvidenceApplicability = "UNVERIFIED"
	EvidenceCurrent    EvidenceApplicability = "CURRENT"
	EvidenceHistorical EvidenceApplicability = "HISTORICAL"
	EvidenceRejected   EvidenceApplicability = "REJECTED"
)

// Qualification identifies the verifier's scoped proof. This package validates
// its binding and structure without authenticating the issuer or performing readback.
type Qualification struct {
	Applicability EvidenceApplicability
	ProofRef      string
}

func (q Qualification) accepted() bool {
	return (q.Applicability == EvidenceCurrent || q.Applicability == EvidenceHistorical) && validCanonicalID(q.ProofRef)
}

func (q Qualification) current() bool {
	return q.Applicability == EvidenceCurrent && q.accepted()
}

// OrderingBridge is a supplied authenticated mapping of one exact record.
type OrderingBridge struct {
	Evidence       EvidenceRef
	Source, Target OrderDomain
	Bounds         OrderBounds
	ProofRef       string
}

// OrderingAssertion distinguishes native bounds from an independently verified mapping.
type OrderingAssertion struct {
	Domain OrderDomain
	Bounds OrderBounds
	Bridge *OrderingBridge
}

func (o OrderingAssertion) wellFormed() bool {
	if o.Domain == (OrderDomain{}) {
		return o.Bounds == (OrderBounds{}) && o.Bridge == nil
	}
	return o.Bounds.valid(o.Domain)
}

func (o OrderingAssertion) verifiedProjection(ref EvidenceRef) (OrderDomain, OrderBounds, bool) {
	bridge := o.Bridge
	if bridge == nil || bridge.Evidence != ref || bridge.Source != o.Domain ||
		!validCanonicalID(bridge.ProofRef) || !bridge.Bounds.present() ||
		!bridge.Bounds.valid(bridge.Target) {
		return OrderDomain{}, OrderBounds{}, false
	}
	return bridge.Target, bridge.Bounds, true
}

// OccurrenceBinding supplies an authenticated link from this exact statement to
// a canonical physical occurrence scoped by its authority and original binding.
type OccurrenceBinding struct {
	Authority, ID, ProofRef string
	Evidence                EvidenceRef
}

func (o OccurrenceBinding) linked(ref EvidenceRef) bool {
	return o.Evidence == ref && validCanonicalID(o.Authority) &&
		validCanonicalID(o.ID) && validCanonicalID(o.ProofRef)
}

// EvidenceKind labels an externally qualified fact.
type EvidenceKind string

const (
	EvidencePending         EvidenceKind = "PENDING"
	EvidenceStart           EvidenceKind = "STARTED"
	EvidenceSucceeded       EvidenceKind = "SUCCEEDED"
	EvidenceFailed          EvidenceKind = "FAILED"
	EvidencePreStartFailure EvidenceKind = "PRESTART_FAILURE"
)

// StartRelation states what an authenticated terminal establishes about a physical start.
type StartRelation string

const (
	StartUnspecified StartRelation = ""
	StartEntailed    StartRelation = "ENTAILED"
	StartPossible    StartRelation = "POSSIBLE"
)

// PreStartAssertion is the positive negative-scope proof behind a final pre-start failure.
// Its proven coverage may have an unbounded beginning, but it has a finite closing bound.
type PreStartAssertion struct {
	Binding            ResultBinding
	Domain             OrderDomain
	Coverage           OrderBounds
	ProofRef           string
	Complete, Final    bool
	FenceThrough       *OrderBounds
	FenceQualification Qualification
}

func (p *PreStartAssertion) confirmedFor(binding ResultBinding) bool {
	return p != nil && p.Complete && p.Final && validCanonicalID(p.ProofRef) &&
		p.Binding.sameAs(binding) && p.Coverage.HasUpper && p.Coverage.valid(p.Domain)
}

// PreStartFence retains the qualified continuing fence in the negative assertion's order domain.
type PreStartFence struct {
	Bounds        OrderBounds
	Qualification Qualification
}

func (p *PreStartAssertion) confirmedFence() (PreStartFence, bool) {
	bounds := p.FenceThrough
	if bounds == nil || !p.FenceQualification.accepted() || !bounds.HasUpper ||
		!bounds.valid(p.Domain) || bounds.Upper < p.Coverage.Upper ||
		(bounds.HasLower && bounds.Lower > p.Coverage.Upper) {
		return PreStartFence{}, false
	}
	return PreStartFence{Bounds: *bounds, Qualification: p.FenceQualification}, true
}

// EffectEvidence transports a fact supplied by a scoped result authority.
type EffectEvidence struct {
	Ref           EvidenceRef
	Binding       ResultBinding
	Qualification Qualification
	Kind          EvidenceKind
	Ordering      OrderingAssertion
	Occurrence    OccurrenceBinding
	StartRelation StartRelation
	Negative      *PreStartAssertion
	// StatementID and LedgerCommitment identify immutable content, when issued.
	// They do not replace the direct structural comparison of the assertion.
	StatementID, LedgerCommitment string
}

func (e EffectEvidence) operation() OperationState {
	switch e.Kind {
	case EvidencePending:
		return OperationPending
	case EvidenceStart:
		return OperationStarted
	case EvidenceSucceeded:
		return OperationSucceeded
	case EvidenceFailed, EvidencePreStartFailure:
		return OperationFailed
	default:
		return OperationUndetermined
	}
}

func (e EffectEvidence) wellFormed() bool {
	if !e.Ref.valid() || !e.Binding.valid() || !e.Ordering.wellFormed() ||
		(e.StatementID != "" && !validCanonicalID(e.StatementID)) ||
		(e.LedgerCommitment != "" && !validCanonicalID(e.LedgerCommitment)) {
		return false
	}
	switch e.Kind {
	case EvidencePending, EvidenceStart:
		return e.Negative == nil && e.StartRelation == StartUnspecified
	case EvidenceSucceeded, EvidenceFailed:
		return e.Negative == nil && (e.StartRelation == StartUnspecified ||
			e.StartRelation == StartEntailed || e.StartRelation == StartPossible)
	case EvidencePreStartFailure:
		return e.StartRelation == StartUnspecified && e.Negative.confirmedFor(e.Binding)
	default:
		return false
	}
}

func (e EffectEvidence) canBeStart() bool {
	return e.Kind == EvidenceStart || e.Kind == EvidenceSucceeded || e.Kind == EvidenceFailed
}

func (e EffectEvidence) affirmsStart() bool {
	return e.Kind == EvidenceStart || e.StartRelation == StartEntailed
}

func (e EffectEvidence) inherentOrder() bool {
	return e.affirmsStart() && e.Ordering.Bounds.present()
}

// NoStartObligations describes separate externally verified predicates.
type NoStartObligations struct {
	Holders, OldWriterFenced, ExactScope, Complete, RestoreExternal, Fresh, Durable bool
}

func (o NoStartObligations) complete() bool {
	return o.Holders && o.OldWriterFenced && o.ExactScope && o.Complete &&
		o.RestoreExternal && o.Fresh && o.Durable
}

// NoStartProof asserts that the exact effect did not start through the inclusive cut.
type NoStartProof struct {
	Ref           EvidenceRef
	Cut           TargetCut
	Qualification Qualification
	Obligations   NoStartObligations
	ExpiresAt     *uint64
}

// LookupEvidence is scoped to the particular inspection and its expected cut.
type LookupEvidence struct {
	Version              uint16
	Binding              ResultBinding
	Ref                  EvidenceRef
	Qualification        Qualification
	Observation          ObservationState
	InquiryID, Challenge string
	Cut                  *TargetCut
}

// ClosedEvidence is independently evaluated admission information.
type ClosedEvidence struct {
	Binding       ResultBinding
	Cut           TargetCut
	Qualification Qualification
}

type FactFreshness string

const (
	FreshnessUnverified FactFreshness = "UNVERIFIED"
	FreshnessCurrent    FactFreshness = "CURRENT"
	FreshnessExpired    FactFreshness = "EXPIRED"
)

type RetentionState string

const (
	RetentionUnverified RetentionState = "UNVERIFIED"
	RetentionRetained   RetentionState = "RETAINED"
	RetentionExpired    RetentionState = "EXPIRED"
)

// ResultQueryInput distinguishes independently supplied eligibility from outcome evidence.
type ResultQueryInput struct {
	Version                            uint16
	Binding                            ResultBinding
	Profile                            PayloadProfile
	Cut                                *TargetCut
	Lookup                             *LookupEvidence
	Evidence                           []EffectEvidence
	NoStart                            []NoStartProof
	EffectAuthority, ReadApplicability AuthorityState
	Closed                             *ClosedEvidence
	Now                                *uint64
	Freshness                          FactFreshness
	Retention                          RetentionState
	InquiryID, Challenge               string
}

type EvidenceDisposition string

const (
	CandidateAccepted   EvidenceDisposition = "ACCEPTED"
	CandidateRejected   EvidenceDisposition = "REJECTED"
	CandidateUnverified EvidenceDisposition = "UNVERIFIED"
)

type CandidateReport struct {
	Ref         EvidenceRef
	Disposition EvidenceDisposition
	Reason      ResultReason
}

// ResultHistory retains an admitted fact and its immutable proof reference.
// It is comparison data, not permission to disclose result data.
type ResultHistory struct {
	Ref                           EvidenceRef
	Binding                       ResultBinding
	Kind                          EvidenceKind
	Operation                     OperationState
	Current                       bool
	Qualifications                []Qualification
	Ordering                      OrderingAssertion
	StatementID, LedgerCommitment string
	StartRelation                 StartRelation
	NegativeCoverage              OrderBounds
	NegativeDomain                OrderDomain
	PreStartProofRefs             []string
	PreStartFences                []PreStartFence
}

// NoStartHistoryEntry retains distinct immutable cut claims and their supplied
// qualifications. Current records cut applicability before comparison.
type NoStartHistoryEntry struct {
	Ref            EvidenceRef
	Cut            TargetCut
	Qualifications []Qualification
	Current        bool
	HasExpiry      bool
	ExpiresAt      uint64
}

// ResultQueryResult is a pure evaluation. In particular it never opens admission.
type ResultQueryResult struct {
	Comparison                         ComparisonStatus
	Reason                             ResultReason
	Observation                        ObservationState
	Operation                          OperationState
	EffectAuthority, ReadApplicability AuthorityState
	Admission                          AdmissionState
	Freshness                          FactFreshness
	Retention                          RetentionState
	ActiveNoStart                      *EvidenceRef
	StartCandidates                    []StartCandidateSummary
	History                            []ResultHistory
	NoStartHistory                     []EvidenceRef
	NoStartStatements                  []NoStartHistoryEntry
	CandidateReports                   []CandidateReport
}

// DomainBounds records one normalized, authenticated set of constraints.
type DomainBounds struct {
	Domain OrderDomain
	Bounds OrderBounds
}

// StartCandidateSummary records a located or unlocated occurrence without
// claiming that different, unlinked facts describe the same physical start.
type StartCandidateSummary struct {
	OccurrenceAuthority, OccurrenceID string
	Evidence                          []EvidenceRef
	Bounds                            []DomainBounds
	MappingProofs                     []OrderingBridge
	OccurrenceProofs                  []OccurrenceBinding
	Proven                            bool
	Contradictory                     bool
}

type comparisonFlags struct {
	conflict        ResultReason
	incomparable    bool
	preStartUnknown bool
}

func conflictPriority(reason ResultReason) int {
	switch reason {
	case ReasonPayloadConflict:
		return 1
	case ReasonOccurrenceConflict:
		return 2
	case ReasonPreStartConflict:
		return 3
	case ReasonBeforeOrAtCut:
		return 4
	default:
		return 5
	}
}

func (f *comparisonFlags) noteConflict(reason ResultReason) {
	if f.conflict == "" || conflictPriority(reason) < conflictPriority(f.conflict) {
		f.conflict = reason
	}
}

type occurrenceID struct {
	Authority, ID string
}

type scopedEvidenceID struct {
	Authority, Lineage, ID string
}

func scopedID(ref EvidenceRef) scopedEvidenceID {
	return scopedEvidenceID{ref.Authority, ref.Lineage, ref.ID}
}

type normalizedEffect struct {
	statement           EffectEvidence
	current             bool
	qualifications      []Qualification
	occurrence          occurrenceID
	occurrenceProofs    []OccurrenceBinding
	occurrencesConflict bool
	bounds              map[OrderDomain]OrderBounds
	mappingProofs       []OrderingBridge
	preStartProofRefs   []string
	preStartFences      []PreStartFence
	boundsConflict      bool
}

func (n *normalizedEffect) attach(e EffectEvidence) {
	n.current = n.current || e.Qualification.current()
	n.qualifications = append(n.qualifications, e.Qualification)
	if e.Occurrence.linked(e.Ref) {
		id := occurrenceID{e.Occurrence.Authority, e.Occurrence.ID}
		if n.occurrence != (occurrenceID{}) && n.occurrence != id {
			n.occurrencesConflict = true
		}
		n.occurrence = id
		n.occurrenceProofs = append(n.occurrenceProofs, e.Occurrence)
	}
	if e.Negative != nil {
		n.preStartProofRefs = append(n.preStartProofRefs, e.Negative.ProofRef)
		if fence, ok := e.Negative.confirmedFence(); ok {
			n.preStartFences = append(n.preStartFences, fence)
		}
	}
	// Mapping is appended even if this record's native statement is a duplicate.
	// A missing attachment contributes no constraints.
	if e.affirmsStart() {
		if e.Ordering.Bounds.present() {
			n.addConstraint(e.Ordering.Domain, e.Ordering.Bounds)
		}
		if domain, bounds, ok := e.Ordering.verifiedProjection(e.Ref); ok {
			n.addConstraint(domain, bounds)
			n.mappingProofs = append(n.mappingProofs, *e.Ordering.Bridge)
		}
	}
}

func (n *normalizedEffect) addConstraint(domain OrderDomain, bounds OrderBounds) {
	intersection, compatible := n.bounds[domain].meet(bounds)
	n.bounds[domain] = intersection
	n.boundsConflict = n.boundsConflict || !compatible
}

func compareOccurrence(a, b occurrenceID) int {
	if a.Authority != b.Authority {
		return compareResultString(a.Authority, b.Authority)
	}
	return compareResultString(a.ID, b.ID)
}

func sameNegativeStatement(a, b *PreStartAssertion) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Binding.sameAs(b.Binding) && a.Domain == b.Domain &&
		a.Coverage == b.Coverage && a.Complete == b.Complete && a.Final == b.Final
}

func sameStatement(a, b EffectEvidence) bool {
	return a.Ref.Revision == b.Ref.Revision && a.Kind == b.Kind && a.Binding.sameAs(b.Binding) &&
		a.StartRelation == b.StartRelation && a.StatementID == b.StatementID &&
		a.LedgerCommitment == b.LedgerCommitment && a.Ordering.Domain == b.Ordering.Domain &&
		a.Ordering.Bounds == b.Ordering.Bounds && sameNegativeStatement(a.Negative, b.Negative)
}

func compareBound(a, b OrderBounds) int {
	if a.HasLower != b.HasLower {
		if a.HasLower {
			return 1
		}
		return -1
	}
	if a.Lower != b.Lower {
		return compareResultUint(a.Lower, b.Lower)
	}
	if a.HasUpper != b.HasUpper {
		if a.HasUpper {
			return 1
		}
		return -1
	}
	return compareResultUint(a.Upper, b.Upper)
}

func compareResultUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareResultString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareDomain(a, b OrderDomain) int {
	if a.Authority != b.Authority {
		return compareResultString(a.Authority, b.Authority)
	}
	if a.ID != b.ID {
		return compareResultString(a.ID, b.ID)
	}
	if a.Kind != b.Kind {
		return compareResultString(string(a.Kind), string(b.Kind))
	}
	return compareResultUint(a.Epoch, b.Epoch)
}

func compareReference(a, b EvidenceRef) int {
	if a.Authority != b.Authority {
		return compareResultString(a.Authority, b.Authority)
	}
	if a.Lineage != b.Lineage {
		return compareResultString(a.Lineage, b.Lineage)
	}
	if a.ID != b.ID {
		return compareResultString(a.ID, b.ID)
	}
	return compareResultUint(a.Revision, b.Revision)
}

func compareHistory(a, b ResultHistory) int {
	if c := compareReference(a.Ref, b.Ref); c != 0 {
		return c
	}
	if c := bytes.Compare(a.Binding.Payload, b.Binding.Payload); c != 0 {
		return c
	}
	if a.Kind != b.Kind {
		return compareResultString(string(a.Kind), string(b.Kind))
	}
	if a.StatementID != b.StatementID {
		return compareResultString(a.StatementID, b.StatementID)
	}
	if a.LedgerCommitment != b.LedgerCommitment {
		return compareResultString(a.LedgerCommitment, b.LedgerCommitment)
	}
	if a.StartRelation != b.StartRelation {
		return compareResultString(string(a.StartRelation), string(b.StartRelation))
	}
	if c := compareDomain(a.Ordering.Domain, b.Ordering.Domain); c != 0 {
		return c
	}
	if c := compareBound(a.Ordering.Bounds, b.Ordering.Bounds); c != 0 {
		return c
	}
	if c := compareDomain(a.NegativeDomain, b.NegativeDomain); c != 0 {
		return c
	}
	if c := compareBound(a.NegativeCoverage, b.NegativeCoverage); c != 0 {
		return c
	}
	if a.Current != b.Current {
		if a.Current {
			return 1
		}
		return -1
	}
	return 0
}

func sameRevision(a, b EvidenceRef) bool {
	return a.Authority == b.Authority && a.Lineage == b.Lineage && a.Revision == b.Revision
}

func assessCandidate(q ResultQueryInput, binding ResultBinding, qualification Qualification) CandidateReport {
	switch {
	case qualification.Applicability == EvidenceRejected:
		return CandidateReport{Disposition: CandidateRejected, Reason: ReasonRejectedEvidence}
	case !qualification.accepted():
		return CandidateReport{Disposition: CandidateUnverified, Reason: ReasonUnverified}
	case !q.Binding.sameTarget(binding):
		return CandidateReport{Disposition: CandidateRejected, Reason: ReasonWrongBinding}
	case !binding.payloadValid(q.Profile):
		return CandidateReport{Disposition: CandidateUnverified, Reason: ReasonUnverified}
	case len(q.Binding.Payload) != 0 && !bytes.Equal(q.Binding.Payload, binding.Payload):
		return CandidateReport{Disposition: CandidateRejected, Reason: ReasonPayloadConflict}
	default:
		return CandidateReport{Disposition: CandidateAccepted, Reason: ReasonAcceptedEvidence}
	}
}

func collectEffects(q ResultQueryInput, out *ResultQueryResult, flags *comparisonFlags) ([]normalizedEffect, []EffectEvidence) {
	unique := make(map[scopedEvidenceID][]int)
	var normalized []normalizedEffect
	var negatives []EffectEvidence
	for _, e := range q.Evidence {
		report := CandidateReport{Ref: e.Ref, Disposition: CandidateRejected, Reason: ReasonRejectedEvidence}
		if e.wellFormed() {
			report = assessCandidate(q, e.Binding, e.Qualification)
			report.Ref = e.Ref
		}
		out.CandidateReports = append(out.CandidateReports, report)
		if report.Disposition != CandidateAccepted {
			if report.Reason == ReasonPayloadConflict {
				flags.noteConflict(ReasonPayloadConflict)
			}
			continue
		}

		id := scopedID(e.Ref)
		idx := -1
		for _, slot := range unique[id] {
			if sameStatement(normalized[slot].statement, e) {
				idx = slot
				break
			}
		}
		if idx < 0 {
			if len(unique[id]) != 0 {
				flags.noteConflict(ReasonConflictingProofs)
			}
			idx = len(normalized)
			normalized = append(normalized, normalizedEffect{
				statement: e, bounds: make(map[OrderDomain]OrderBounds),
			})
			unique[id] = append(unique[id], idx)
		}
		normalized[idx].attach(e)
		if e.Kind == EvidencePreStartFailure {
			// Each independently qualified additional fence remains available,
			// even if the underlying final failure is an immutable duplicate.
			negatives = append(negatives, e)
		}
	}
	for _, n := range normalized {
		if n.occurrencesConflict || n.boundsConflict {
			flags.noteConflict(ReasonOccurrenceConflict)
		}
		e := n.statement
		history := ResultHistory{
			Ref: e.Ref, Binding: copyResultBinding(e.Binding),
			Kind: e.Kind, Operation: e.operation(), Current: n.current,
			Qualifications: uniqueQualifications(n.qualifications),
			Ordering:       OrderingAssertion{Domain: e.Ordering.Domain, Bounds: e.Ordering.Bounds},
			StatementID:    e.StatementID, LedgerCommitment: e.LedgerCommitment, StartRelation: e.StartRelation,
		}
		if e.Negative != nil {
			history.NegativeCoverage = e.Negative.Coverage
			history.NegativeDomain = e.Negative.Domain
			slices.Sort(n.preStartProofRefs)
			history.PreStartProofRefs = slices.Compact(n.preStartProofRefs)
			history.PreStartFences = uniquePreStartFences(n.preStartFences)
		}
		out.History = append(out.History, history)
	}
	return normalized, negatives
}

type occurrenceCandidate struct {
	id               occurrenceID
	refs             []EvidenceRef
	bounds           map[OrderDomain]OrderBounds
	mappingProofs    []OrderingBridge
	occurrenceProofs []OccurrenceBinding
	proven, conflict bool
}

func gatherStarts(normalized []normalizedEffect, flags *comparisonFlags) []occurrenceCandidate {
	indices := make(map[occurrenceID]int)
	var candidates []occurrenceCandidate
	for _, effect := range normalized {
		if !effect.statement.canBeStart() {
			continue
		}
		occurrence := effect.occurrence
		if effect.occurrencesConflict {
			occurrence = occurrenceID{}
		}
		idx, found := indices[occurrence]
		if occurrence == (occurrenceID{}) || !found {
			idx = len(candidates)
			candidates = append(candidates, occurrenceCandidate{
				id: occurrence, bounds: make(map[OrderDomain]OrderBounds),
			})
			if occurrence != (occurrenceID{}) {
				indices[occurrence] = idx
			}
		}
		candidate := &candidates[idx]
		candidate.refs = append(candidate.refs, effect.statement.Ref)
		candidate.mappingProofs = append(candidate.mappingProofs, effect.mappingProofs...)
		candidate.occurrenceProofs = append(candidate.occurrenceProofs, effect.occurrenceProofs...)
		candidate.proven = candidate.proven || effect.statement.affirmsStart()
		candidate.conflict = candidate.conflict || effect.occurrencesConflict || effect.boundsConflict
		for domain, bounds := range effect.bounds {
			next, compatible := candidate.bounds[domain].meet(bounds)
			candidate.bounds[domain] = next
			candidate.conflict = candidate.conflict || !compatible
		}
		if candidate.conflict {
			flags.noteConflict(ReasonOccurrenceConflict)
		}
	}
	return candidates
}

func orderCandidate(a, b StartCandidateSummary) bool {
	if c := compareOccurrence(occurrenceID{a.OccurrenceAuthority, a.OccurrenceID}, occurrenceID{b.OccurrenceAuthority, b.OccurrenceID}); c != 0 {
		return c < 0
	}
	for i := 0; i < len(a.Evidence) && i < len(b.Evidence); i++ {
		if c := compareReference(a.Evidence[i], b.Evidence[i]); c != 0 {
			return c < 0
		}
	}
	if len(a.Evidence) != len(b.Evidence) {
		return len(a.Evidence) < len(b.Evidence)
	}
	for i := 0; i < len(a.Bounds) && i < len(b.Bounds); i++ {
		if c := compareDomain(a.Bounds[i].Domain, b.Bounds[i].Domain); c != 0 {
			return c < 0
		}
		if c := compareBound(a.Bounds[i].Bounds, b.Bounds[i].Bounds); c != 0 {
			return c < 0
		}
	}
	if len(a.Bounds) != len(b.Bounds) {
		return len(a.Bounds) < len(b.Bounds)
	}
	for i := 0; i < len(a.MappingProofs) && i < len(b.MappingProofs); i++ {
		if c := compareMappingProof(a.MappingProofs[i], b.MappingProofs[i]); c != 0 {
			return c < 0
		}
	}
	if len(a.MappingProofs) != len(b.MappingProofs) {
		return len(a.MappingProofs) < len(b.MappingProofs)
	}
	for i := 0; i < len(a.OccurrenceProofs) && i < len(b.OccurrenceProofs); i++ {
		if c := compareOccurrenceProof(a.OccurrenceProofs[i], b.OccurrenceProofs[i]); c != 0 {
			return c < 0
		}
	}
	if len(a.OccurrenceProofs) != len(b.OccurrenceProofs) {
		return len(a.OccurrenceProofs) < len(b.OccurrenceProofs)
	}
	if a.Proven != b.Proven {
		return !a.Proven
	}
	return !a.Contradictory && b.Contradictory
}

func recordStarts(candidates []occurrenceCandidate, out *ResultQueryResult) {
	for _, c := range candidates {
		summary := StartCandidateSummary{
			OccurrenceAuthority: c.id.Authority, OccurrenceID: c.id.ID,
			Evidence: uniqueRefs(c.refs), Proven: c.proven, Contradictory: c.conflict,
			MappingProofs:    uniqueMappingProofs(c.mappingProofs),
			OccurrenceProofs: uniqueOccurrenceProofs(c.occurrenceProofs),
		}
		for domain, bounds := range c.bounds {
			summary.Bounds = append(summary.Bounds, DomainBounds{Domain: domain, Bounds: bounds})
		}
		sort.Slice(summary.Bounds, func(i, j int) bool {
			return compareDomain(summary.Bounds[i].Domain, summary.Bounds[j].Domain) < 0
		})
		out.StartCandidates = append(out.StartCandidates, summary)
	}
	sort.Slice(out.StartCandidates, func(i, j int) bool {
		return orderCandidate(out.StartCandidates[i], out.StartCandidates[j])
	})
}

func compareMappingProof(a, b OrderingBridge) int {
	if c := compareReference(a.Evidence, b.Evidence); c != 0 {
		return c
	}
	if c := compareResultString(a.ProofRef, b.ProofRef); c != 0 {
		return c
	}
	if c := compareDomain(a.Source, b.Source); c != 0 {
		return c
	}
	if c := compareDomain(a.Target, b.Target); c != 0 {
		return c
	}
	return compareBound(a.Bounds, b.Bounds)
}

func uniqueMappingProofs(proofs []OrderingBridge) []OrderingBridge {
	sort.Slice(proofs, func(i, j int) bool { return compareMappingProof(proofs[i], proofs[j]) < 0 })
	n := 0
	for _, proof := range proofs {
		if n == 0 || proof != proofs[n-1] {
			proofs[n] = proof
			n++
		}
	}
	return proofs[:n]
}

func compareOccurrenceProof(a, b OccurrenceBinding) int {
	if c := compareReference(a.Evidence, b.Evidence); c != 0 {
		return c
	}
	if c := compareOccurrence(occurrenceID{a.Authority, a.ID}, occurrenceID{b.Authority, b.ID}); c != 0 {
		return c
	}
	return compareResultString(a.ProofRef, b.ProofRef)
}

func uniqueOccurrenceProofs(proofs []OccurrenceBinding) []OccurrenceBinding {
	slices.SortFunc(proofs, compareOccurrenceProof)
	return slices.Compact(proofs)
}

func compareQualification(a, b Qualification) int {
	if a.ProofRef != b.ProofRef {
		return compareResultString(a.ProofRef, b.ProofRef)
	}
	return compareResultString(string(a.Applicability), string(b.Applicability))
}

func uniqueQualifications(proofs []Qualification) []Qualification {
	slices.SortFunc(proofs, compareQualification)
	return slices.Compact(proofs)
}

func uniquePreStartFences(fences []PreStartFence) []PreStartFence {
	slices.SortFunc(fences, func(a, b PreStartFence) int {
		if c := compareQualification(a.Qualification, b.Qualification); c != 0 {
			return c
		}
		return compareBound(a.Bounds, b.Bounds)
	})
	return slices.Compact(fences)
}

type cutoffRelation uint8

const (
	cutUnrelated cutoffRelation = iota
	cutBeforeOrAt
	cutAfter
)

func compareCut(candidate occurrenceCandidate, domain OrderDomain, cut OrderBounds) cutoffRelation {
	start, ok := candidate.bounds[domain]
	if !ok || !candidate.proven || candidate.conflict {
		return cutUnrelated
	}
	if start.HasUpper && start.Upper <= cut.Lower {
		return cutBeforeOrAt
	}
	if start.HasLower && start.Lower > cut.Upper {
		return cutAfter
	}
	return cutUnrelated
}

func rangeContains(coverage, seen OrderBounds) bool {
	left := !coverage.HasLower || seen.HasLower && seen.Lower >= coverage.Lower
	right := !coverage.HasUpper || seen.HasUpper && seen.Upper <= coverage.Upper
	return left && right
}

func comparePreStart(negatives []EffectEvidence, candidates []occurrenceCandidate, flags *comparisonFlags) {
	for _, e := range negatives {
		p := e.Negative
		fence, fenced := p.confirmedFence()
		coverage := p.Coverage
		if fenced {
			// The confirmed fence overlaps the original negative coverage.
			coverage.Upper = fence.Bounds.Upper
			coverage.HasLower = coverage.HasLower && fence.Bounds.HasLower
			if coverage.HasLower {
				coverage.Lower = min(coverage.Lower, fence.Bounds.Lower)
			}
		}
		for _, c := range candidates {
			if !c.proven || c.conflict {
				continue
			}
			start, comparable := c.bounds[p.Domain]
			if comparable && rangeContains(coverage, start) {
				flags.noteConflict(ReasonPreStartConflict)
				continue
			}
			// A compatible later start cannot be inferred from ordinary delivery or from
			// a typed final failure without a comparable, applicable finality proof.
			flags.preStartUnknown = true
		}
	}
}

func proofCurrent(q ResultQueryInput, n NoStartProof) bool {
	if q.Cut == nil || !q.Cut.sameAs(n.Cut) || !n.Qualification.current() ||
		q.Freshness == FreshnessExpired || len(q.Binding.Payload) == 0 {
		return false
	}
	return n.ExpiresAt == nil || q.Now != nil && *q.Now < *n.ExpiresAt
}

func copyResultBinding(binding ResultBinding) ResultBinding {
	binding.Payload = bytes.Clone(binding.Payload)
	binding.Key.Scope.Path = slices.Clone(binding.Key.Scope.Path)
	return binding
}

func recordNoStart(n NoStartProof, current bool) NoStartHistoryEntry {
	cut := n.Cut
	cut.Binding = copyResultBinding(cut.Binding)
	entry := NoStartHistoryEntry{
		Ref: n.Ref, Cut: cut, Current: current, Qualifications: []Qualification{n.Qualification},
	}
	if n.ExpiresAt != nil {
		entry.HasExpiry, entry.ExpiresAt = true, *n.ExpiresAt
	}
	return entry
}

func compareNoStartStatement(a, b NoStartHistoryEntry) int {
	if c := compareReference(a.Ref, b.Ref); c != 0 {
		return c
	}
	// All admitted cuts already share the requested target. Canonical payload
	// may still differ if the request did not carry the original payload.
	if c := bytes.Compare(a.Cut.Binding.Payload, b.Cut.Binding.Payload); c != 0 {
		return c
	}
	if c := compareResultString(a.Cut.ID, b.Cut.ID); c != 0 {
		return c
	}
	left := [...]uint64{a.Cut.Revision, a.Cut.WriterEpoch, a.Cut.AdmissionEpoch, a.Cut.RevocationEpoch}
	right := [...]uint64{b.Cut.Revision, b.Cut.WriterEpoch, b.Cut.AdmissionEpoch, b.Cut.RevocationEpoch}
	for i, value := range left {
		if c := compareResultUint(value, right[i]); c != 0 {
			return c
		}
	}
	if c := compareDomain(a.Cut.Domain, b.Cut.Domain); c != 0 {
		return c
	}
	if c := compareBound(a.Cut.Position, b.Cut.Position); c != 0 {
		return c
	}
	if a.HasExpiry != b.HasExpiry {
		if a.HasExpiry {
			return 1
		}
		return -1
	}
	return compareResultUint(a.ExpiresAt, b.ExpiresAt)
}

func normalizeNoStartStatements(statements []NoStartHistoryEntry) []NoStartHistoryEntry {
	slices.SortFunc(statements, compareNoStartStatement)
	count := 0
	for _, entry := range statements {
		if count > 0 && compareNoStartStatement(statements[count-1], entry) == 0 {
			prior := &statements[count-1]
			prior.Qualifications = append(prior.Qualifications, entry.Qualifications...)
			prior.Current = prior.Current || entry.Current
			continue
		}
		statements[count] = entry
		count++
	}
	for i := range statements[:count] {
		statements[i].Qualifications = uniqueQualifications(statements[i].Qualifications)
	}
	return statements[:count]
}

func collectNoStart(q ResultQueryInput, candidates []occurrenceCandidate, out *ResultQueryResult, flags *comparisonFlags) (startedAfter bool) {
	seen := make(map[scopedEvidenceID]NoStartHistoryEntry)
	for _, n := range q.NoStart {
		report := CandidateReport{Ref: n.Ref, Disposition: CandidateRejected, Reason: ReasonRejectedEvidence}
		if n.Ref.valid() && n.Cut.Valid() {
			report = assessCandidate(q, n.Cut.Binding, n.Qualification)
			report.Ref = n.Ref
			if report.Disposition == CandidateAccepted && !n.Obligations.complete() {
				report.Disposition, report.Reason = CandidateUnverified, ReasonUnverified
			}
		}
		if report.Reason == ReasonPayloadConflict {
			flags.noteConflict(ReasonPayloadConflict)
		}
		out.CandidateReports = append(out.CandidateReports, report)
		if report.Disposition != CandidateAccepted {
			continue
		}
		id := scopedID(n.Ref)
		current := proofCurrent(q, n)
		entry := recordNoStart(n, current)
		if prior, ok := seen[id]; ok && compareNoStartStatement(prior, entry) != 0 {
			flags.noteConflict(ReasonConflictingProofs)
		}
		seen[id] = entry
		out.NoStartHistory = append(out.NoStartHistory, n.Ref)
		out.NoStartStatements = append(out.NoStartStatements, entry)
		noLaterStart := true
		for _, c := range candidates {
			switch compareCut(c, n.Cut.Domain, n.Cut.Position) {
			case cutBeforeOrAt:
				flags.noteConflict(ReasonBeforeOrAtCut)
				noLaterStart = false
			case cutAfter:
				startedAfter = startedAfter || current
				noLaterStart = false
			default:
				flags.incomparable = flags.incomparable || current
				noLaterStart = false
			}
		}
		if current && noLaterStart && (out.ActiveNoStart == nil || compareReference(n.Ref, *out.ActiveNoStart) < 0) {
			ref := n.Ref
			out.ActiveNoStart = &ref
		}
	}
	out.NoStartHistory = uniqueRefs(out.NoStartHistory)
	out.NoStartStatements = normalizeNoStartStatements(out.NoStartStatements)
	return startedAfter
}

func uniqueRefs(values []EvidenceRef) []EvidenceRef {
	sort.Slice(values, func(i, j int) bool { return compareReference(values[i], values[j]) < 0 })
	n := 0
	for _, v := range values {
		if n == 0 || v != values[n-1] {
			values[n] = v
			n++
		}
	}
	return values[:n]
}

func validResultAuthority(state AuthorityState) bool {
	switch state {
	case "", AuthorityUnverified, AuthorityValid, AuthorityExpired, AuthorityRevoked, AuthorityMismatch:
		return true
	default:
		return false
	}
}

func normalizedResultAuthority(state AuthorityState) AuthorityState {
	if state == "" {
		return AuthorityUnverified
	}
	return state
}

func validResultOperation(state OperationState) bool {
	switch state {
	case OperationUndetermined, OperationNotStarted, OperationPending, OperationStarted, OperationSucceeded, OperationFailed:
		return true
	default:
		return false
	}
}

func validResultQuery(q ResultQueryInput) bool {
	if q.Version != 1 || !q.Binding.valid() ||
		!validCanonicalID(q.InquiryID) || !validCanonicalID(q.Challenge) ||
		!validResultAuthority(q.EffectAuthority) || !validResultAuthority(q.ReadApplicability) {
		return false
	}
	if q.Freshness != "" && q.Freshness != FreshnessUnverified && q.Freshness != FreshnessCurrent &&
		q.Freshness != FreshnessExpired {
		return false
	}
	if q.Retention != "" && q.Retention != RetentionUnverified && q.Retention != RetentionRetained &&
		q.Retention != RetentionExpired {
		return false
	}
	if len(q.Binding.Payload) != 0 && !q.Binding.payloadValid(q.Profile) {
		return false
	}
	return q.Cut == nil || q.Cut.Valid() && q.Binding.sameAs(q.Cut.Binding)
}

func assessLookup(q ResultQueryInput, out *ResultQueryResult, flags *comparisonFlags) {
	if q.Lookup == nil {
		return
	}
	reply := q.Lookup
	report := CandidateReport{Ref: reply.Ref, Disposition: CandidateRejected, Reason: ReasonRejectedEvidence}
	if reply.Version == q.Version && reply.Ref.valid() && reply.Binding.valid() &&
		reply.Cut != nil && reply.Cut.Valid() && reply.Cut.Binding.sameAs(reply.Binding) &&
		(reply.Observation == ObservationPresent || reply.Observation == ObservationNotFound) &&
		reply.InquiryID == q.InquiryID && reply.Challenge == q.Challenge {
		report = assessCandidate(q, reply.Binding, reply.Qualification)
		report.Ref = reply.Ref
		if report.Disposition == CandidateAccepted &&
			(!reply.Qualification.current() || q.Retention == RetentionExpired ||
				len(q.Binding.Payload) == 0 || q.Cut == nil || !q.Cut.sameAs(*reply.Cut)) {
			report.Disposition, report.Reason = CandidateUnverified, ReasonUnverified
		}
	}
	out.CandidateReports = append(out.CandidateReports, report)
	if report.Reason == ReasonPayloadConflict {
		flags.noteConflict(ReasonPayloadConflict)
	}
	if report.Disposition == CandidateAccepted && q.ReadApplicability == AuthorityValid {
		out.Observation = reply.Observation
	}
}

func exactClosed(q ResultQueryInput) bool {
	c := q.Closed
	return c != nil && q.Cut != nil && c.Qualification.current() &&
		c.Binding.sameAs(q.Binding) && c.Cut.sameAs(*q.Cut)
}

func certifiedProgress(effects []normalizedEffect, flags *comparisonFlags) (OperationState, ResultReason) {
	current := OperationUndetermined
	var terminal *normalizedEffect
	historicalLineages := map[[2]string]bool{}
	preStartCurrent := false
	for i := range effects {
		n := &effects[i]
		op := n.statement.operation()
		if op == OperationSucceeded || op == OperationFailed {
			if terminal != nil && terminal.statement.operation() != op {
				flags.noteConflict(ReasonConflictingProofs)
			}
			terminal = n
		}
		if !n.current {
			historicalLineages[[2]string{n.statement.Ref.Authority, n.statement.Ref.Lineage}] = true
			continue
		}
		switch op {
		case OperationSucceeded, OperationFailed:
			current = op
			preStartCurrent = preStartCurrent || n.statement.Kind == EvidencePreStartFailure
		case OperationStarted:
			if current == OperationUndetermined || current == OperationPending {
				current = op
			}
		case OperationPending:
			if current == OperationUndetermined {
				current = op
			}
		}
	}
	if current == OperationUndetermined && len(historicalLineages) > 1 {
		flags.incomparable = true
	}
	// Revision only gives order on the same outcome ledger and lineage. A
	// pending snapshot from a different ledger is not allowed to regress a
	// certified terminal, nor is it by itself proof of a contradiction.
	for i := range effects {
		left := effects[i].statement
		for j := i + 1; j < len(effects); j++ {
			right := effects[j].statement
			if sameRevision(left.Ref, right.Ref) &&
				left.LedgerCommitment != "" && right.LedgerCommitment != "" &&
				left.LedgerCommitment != right.LedgerCommitment {
				flags.noteConflict(ReasonConflictingProofs)
			}
			if effects[i].current && effects[j].current &&
				(certifiedRegression(left, right) || certifiedRegression(right, left)) {
				flags.noteConflict(ReasonConflictingProofs)
			}
		}
	}
	if preStartCurrent && current == OperationFailed {
		return current, ReasonPreStartTerminal
	}
	if current == OperationFailed {
		return current, ReasonTerminalFailure
	}
	return current, ReasonCertifiedProgress
}

func certifiedRegression(earlier, later EffectEvidence) bool {
	terminal := earlier.Kind == EvidenceSucceeded || earlier.Kind == EvidenceFailed || earlier.Kind == EvidencePreStartFailure
	return terminal && later.Kind == EvidencePending &&
		earlier.Ref.Authority == later.Ref.Authority && earlier.Ref.Lineage == later.Ref.Lineage &&
		earlier.Ref.Revision < later.Ref.Revision
}

func orderResult(out *ResultQueryResult) {
	sort.Slice(out.History, func(i, j int) bool {
		return compareHistory(out.History[i], out.History[j]) < 0
	})
	sort.Slice(out.CandidateReports, func(i, j int) bool {
		a, b := out.CandidateReports[i], out.CandidateReports[j]
		if c := compareReference(a.Ref, b.Ref); c != 0 {
			return c < 0
		}
		if a.Disposition != b.Disposition {
			return a.Disposition < b.Disposition
		}
		return a.Reason < b.Reason
	})
	n := 0
	for _, report := range out.CandidateReports {
		if n == 0 || out.CandidateReports[n-1] != report {
			out.CandidateReports[n] = report
			n++
		}
	}
	out.CandidateReports = out.CandidateReports[:n]
}

// EvaluateResultQuery validates the supplied source and proof bindings,
// aggregates qualified start assertions, and projects an observation. The
// point-in-time evidence and independent proof qualifications are supplied
// by the caller. The evaluator neither performs a read nor permits an action.
func EvaluateResultQuery(q ResultQueryInput) ResultQueryResult {
	out := ResultQueryResult{
		Comparison: ComparisonInvalid, Reason: ReasonInvalidRequest,
		Observation: ObservationUnknown, Operation: OperationUndetermined,
		EffectAuthority: AuthorityUnverified, ReadApplicability: AuthorityUnverified,
		Admission: AdmissionHeld, Freshness: FreshnessUnverified, Retention: RetentionUnverified,
	}
	if !validResultQuery(q) {
		return out
	}
	out.Comparison, out.Reason = ComparisonUnknown, ReasonNoCurrentResult
	out.EffectAuthority = normalizedResultAuthority(q.EffectAuthority)
	out.ReadApplicability = normalizedResultAuthority(q.ReadApplicability)
	if q.Freshness != "" {
		out.Freshness = q.Freshness
	}
	if q.Retention != "" {
		out.Retention = q.Retention
	}
	if exactClosed(q) {
		out.Admission = AdmissionClosed
	}

	flags := comparisonFlags{}
	assessLookup(q, &out, &flags)
	effects, negatives := collectEffects(q, &out, &flags)
	candidates := gatherStarts(effects, &flags)
	recordStarts(candidates, &out)
	startAfter := collectNoStart(q, candidates, &out, &flags)
	comparePreStart(negatives, candidates, &flags)
	op, reason := certifiedProgress(effects, &flags)
	orderResult(&out)

	switch {
	case flags.conflict != "":
		out.Comparison, out.Reason = ComparisonConflict, flags.conflict
		out.Observation, out.ActiveNoStart = ObservationUnknown, nil
	case flags.preStartUnknown:
		out.Comparison, out.Reason = ComparisonUnknown, ReasonPreStartUnknown
		out.Observation, out.ActiveNoStart = ObservationUnknown, nil
	case flags.incomparable:
		out.Comparison, out.Reason = ComparisonUnknown, ReasonIncomparable
		out.Observation, out.ActiveNoStart = ObservationUnknown, nil
	case len(q.Binding.Payload) == 0:
		// Exact original history may have been admitted, but a current
		// positive result cannot be bound without the original payload.
		out.ActiveNoStart = nil
	case op != OperationUndetermined && op != OperationPending:
		out.Comparison, out.Operation, out.Reason = ComparisonCoherent, op, reason
		if startAfter {
			out.Reason = ReasonAfterCut
		}
	case out.ActiveNoStart != nil:
		out.Comparison, out.Operation, out.Reason = ComparisonCoherent, OperationNotStarted, ReasonNoStart
	case op == OperationPending:
		out.Comparison, out.Operation, out.Reason = ComparisonCoherent, op, reason
	case out.Observation != ObservationUnknown:
		// A certified lookup miss is coherent without becoming an outcome.
		out.Comparison = ComparisonCoherent
	}
	return out
}

// CleanupBindingStatus reports the relation between a requested cleanup and
// independently obtained parent and resource records.
type CleanupBindingStatus string

const (
	CleanupBindingMatch    CleanupBindingStatus = "MATCH"
	CleanupBindingMismatch CleanupBindingStatus = "MISMATCH"
	CleanupBindingUnknown  CleanupBindingStatus = "UNKNOWN"
	CleanupBindingInvalid  CleanupBindingStatus = "INVALID"
	CleanupBindingConflict CleanupBindingStatus = "CONFLICT"
)

// CleanupParentAssertion is a scoped qualified claim about the parent and
// resource incarnation of one exact cleanup.
type CleanupParentAssertion struct {
	Ref             EvidenceRef
	Cleanup, Parent EffectQueryKey
	Resource        ResourceInstance
	Qualification   Qualification
}

// CleanupBindingInput distinguishes the independently expected parent from the
// supplied evidence and present resource instance.
type CleanupBindingInput struct {
	Cleanup                           EffectQueryKey
	ExpectedParent, SuppliedParent    *EffectQueryKey
	ExpectedProof, SuppliedProof      Qualification
	ExpectedResource, CurrentResource ResourceInstance
	AllowedVerb                       string
	Alternatives                      []CleanupParentAssertion
}

func fitsCleanupParent(cleanup, parent EffectQueryKey) bool {
	return parent.Kind == OccurrenceAcquisition &&
		parent.SlotID == cleanup.OriginalAcquisitionID && parent.Scope.Equal(cleanup.Scope) &&
		parent.OwnerNamespace == cleanup.OwnerNamespace &&
		parent.OriginalOwnerID == cleanup.OriginalOwnerID &&
		parent.OperationNamespace == cleanup.OperationNamespace &&
		parent.OriginalOperationID == cleanup.OriginalOperationID &&
		parent.OriginalAttemptID == cleanup.OriginalAttemptID &&
		parent.OriginalResourceID == cleanup.OriginalResourceID
}

func qualifiedCleanupAlternatives(input CleanupBindingInput) []CleanupParentAssertion {
	var qualified []CleanupParentAssertion
	for _, alternate := range input.Alternatives {
		if !alternate.Ref.valid() || !alternate.Qualification.current() ||
			!alternate.Cleanup.Equal(input.Cleanup) || !alternate.Parent.Valid() ||
			alternate.Parent.Kind != OccurrenceAcquisition || !alternate.Resource.valid() {
			continue
		}
		qualified = append(qualified, alternate)
	}
	return qualified
}

func competingCleanupRefs(input CleanupBindingInput) []EvidenceRef {
	qualified := qualifiedCleanupAlternatives(input)
	var refs []EvidenceRef
	for i, left := range qualified {
		for _, right := range qualified[i+1:] {
			if sameRevision(left.Ref, right.Ref) &&
				(!left.Parent.Equal(right.Parent) || left.Resource != right.Resource) {
				refs = append(refs, left.Ref, right.Ref)
			}
		}
	}
	return uniqueRefs(refs)
}

// CompareCleanupBinding only compares supplied original identity evidence.
func CompareCleanupBinding(input CleanupBindingInput) CleanupBindingStatus {
	if !input.Cleanup.Valid() || input.Cleanup.Kind != OccurrenceCleanup ||
		input.ExpectedParent != nil && !input.ExpectedParent.Valid() ||
		input.SuppliedParent != nil && !input.SuppliedParent.Valid() ||
		input.AllowedVerb != "" && !validCanonicalID(input.AllowedVerb) {
		return CleanupBindingInvalid
	}
	if input.ExpectedParent == nil || input.SuppliedParent == nil ||
		!input.ExpectedProof.accepted() || !input.SuppliedProof.current() {
		return CleanupBindingUnknown
	}
	expected, supplied := *input.ExpectedParent, *input.SuppliedParent
	if !fitsCleanupParent(input.Cleanup, expected) {
		return CleanupBindingMismatch
	}
	if !input.ExpectedResource.valid() || !input.CurrentResource.valid() || input.AllowedVerb == "" {
		return CleanupBindingUnknown
	}
	// A positive incompatible attachment to the same cleanup is not the
	// same situation as an ordinary request carrying the wrong parent.
	if len(competingCleanupRefs(input)) != 0 {
		return CleanupBindingConflict
	}
	if !expected.Equal(supplied) || input.CurrentResource != input.ExpectedResource || input.AllowedVerb != input.Cleanup.VerbID {
		return CleanupBindingMismatch
	}
	for _, alternate := range qualifiedCleanupAlternatives(input) {
		if !alternate.Parent.Equal(expected) || alternate.Resource != input.ExpectedResource {
			// A qualified but incomparable head is insufficient to adopt the
			// current target; it is not a proven same-revision contradiction.
			return CleanupBindingUnknown
		}
	}
	return CleanupBindingMatch
}

type CleanupLifecycle string

const (
	CleanupLifecycleUnknown CleanupLifecycle = "UNKNOWN"
	CleanupNotStarted       CleanupLifecycle = "NOT_STARTED"
	CleanupStarted          CleanupLifecycle = "STARTED"
	CleanupTerminal         CleanupLifecycle = "TERMINAL"
)

type CleanupConsumption string

const (
	CleanupConsumptionUnknown CleanupConsumption = "UNKNOWN"
	CleanupUnconsumed         CleanupConsumption = "UNCONSUMED"
	CleanupConsumed           CleanupConsumption = "CONSUMED"
)

type CleanupRequestKind string

const (
	CleanupInitial CleanupRequestKind = "INITIAL"
	CleanupRetry   CleanupRequestKind = "RETRY"
)

type CleanupContinuity string

const (
	CleanupContinuityUnknown CleanupContinuity = "UNKNOWN"
	CleanupFirstRegistered   CleanupContinuity = "FIRST_REGISTERED"
	CleanupSameRegistered    CleanupContinuity = "SAME_REGISTERED"
	CleanupPriorUnresolved   CleanupContinuity = "PRIOR_UNRESOLVED"
)

// CleanupRegistration is an independent lookup of the intended cleanup. Its
// key cannot be inferred from the candidate's key or from the acquisition outcome.
type CleanupRegistration struct {
	Key         EffectQueryKey
	Proof       Qualification
	Continuity  CleanupContinuity
	Predecessor *EffectQueryKey
}

// CleanupAssessmentInput separates the original acquisition observation
// from the lifecycle, single-consumption proof and rights of the cleanup itself.
type CleanupAssessmentInput struct {
	Binding                                      CleanupBindingInput
	Registration                                 *CleanupRegistration
	AcquisitionOutcome                           OperationState
	Lifecycle                                    CleanupLifecycle
	Consumption                                  CleanupConsumption
	Request                                      CleanupRequestKind
	OwnProof                                     Qualification
	Terminal                                     OperationState
	ReadKey, RecoveryKey                         *EffectQueryKey
	ReadApplicability, RecoveryAuthority         AuthorityState
	Closed, ClosedPolicyAllows                   bool
	DeadlineEnforced, PriorFenced, SingleConsume bool
	EffectAllowsInitial, EffectAllowsRetry       bool
	ResourceReleased, TailResolved               bool
	Payload                                      PayloadOutcome
	FirstNotSubmitted                            bool
	RetryNoStart                                 *NoStartProof
	// ExpectedRetryCut comes from the independently qualified current comparison target.
	ExpectedRetryCut *TargetCut
	CleanupPayload   []byte
	Now              *uint64
}

type CleanupReason string

const (
	CleanupReasonInitialEligible    CleanupReason = "INITIAL_CANDIDATE"
	CleanupReasonRetryEligible      CleanupReason = "SAME_CLEANUP_RETRY_CANDIDATE"
	CleanupReasonBindingInvalid     CleanupReason = "INVALID_CLEANUP_BINDING"
	CleanupReasonBindingUnknown     CleanupReason = "UNKNOWN_CLEANUP_BINDING"
	CleanupReasonBindingMismatch    CleanupReason = "MISMATCHED_CLEANUP_BINDING"
	CleanupReasonBindingConflict    CleanupReason = "CONFLICTING_CLEANUP_BINDING"
	CleanupReasonPayloadConflict    CleanupReason = "CONFLICTING_CLEANUP_PAYLOAD"
	CleanupReasonAuthority          CleanupReason = "RECOVERY_AUTHORITY_UNAVAILABLE"
	CleanupReasonPolicy             CleanupReason = "CLEANUP_POLICY_DENIED"
	CleanupReasonFence              CleanupReason = "CLEANUP_FENCE_UNAVAILABLE"
	CleanupReasonOwnUnknown         CleanupReason = "CLEANUP_STATE_UNKNOWN"
	CleanupReasonConsumed           CleanupReason = "CLEANUP_ALREADY_STARTED_OR_CONSUMED"
	CleanupReasonHistoricalTerminal CleanupReason = "HISTORICAL_CLEANUP_TERMINAL"
	CleanupReasonTerminal           CleanupReason = "CLEANUP_TERMINAL"
	CleanupReasonReconciled         CleanupReason = "CLEANUP_RECONCILED"
	CleanupReasonContinuityUnknown  CleanupReason = "CLEANUP_CONTINUITY_UNKNOWN"
	CleanupReasonReplacement        CleanupReason = "CLEANUP_PREDECESSOR_UNRESOLVED"
)

// CleanupAssessment returns eligibility only. It cannot emit an execution permit.
type CleanupAssessment struct {
	Binding                         CleanupBindingStatus
	RegistrationStatus              CleanupBindingStatus
	Recovery                        RecoveryState
	Admission                       AdmissionState
	Operation, HistoryOperation     OperationState
	AcquisitionOutcome              OperationState
	Reason                          CleanupReason
	OutcomeAvailable, RetryEligible bool
	ConflictingRefs                 []EvidenceRef
}

func exactCleanupKey(p *EffectQueryKey, expected EffectQueryKey) bool {
	return p != nil && p.Kind == OccurrenceCleanup && p.Equal(expected)
}

func canReadCleanup(input CleanupAssessmentInput, key EffectQueryKey) bool {
	return input.ReadApplicability == AuthorityValid && exactCleanupKey(input.ReadKey, key)
}

func completeCleanupNoStart(input CleanupAssessmentInput) bool {
	proof := input.RetryNoStart
	expected := input.ExpectedRetryCut
	return proof != nil && proof.Ref.valid() && proof.Qualification.current() &&
		proof.Obligations.complete() && expected != nil && expected.Valid() && expected.sameAs(proof.Cut) &&
		proof.Cut.Binding.Key.Equal(input.Binding.Cleanup) &&
		proof.Cut.Binding.Resource == input.Binding.CurrentResource &&
		len(input.CleanupPayload) != 0 &&
		bytes.Equal(proof.Cut.Binding.Payload, input.CleanupPayload) &&
		(proof.ExpiresAt == nil || input.Now != nil && *input.Now < *proof.ExpiresAt)
}

func cleanupBindingReason(status CleanupBindingStatus) CleanupReason {
	switch status {
	case CleanupBindingMismatch:
		return CleanupReasonBindingMismatch
	case CleanupBindingConflict:
		return CleanupReasonBindingConflict
	case CleanupBindingUnknown:
		return CleanupReasonBindingUnknown
	default:
		return CleanupReasonBindingInvalid
	}
}

func assessCleanupRegistration(input CleanupAssessmentInput, out *CleanupAssessment) bool {
	reg := input.Registration
	if reg == nil || !reg.Key.Valid() || reg.Key.Kind != OccurrenceCleanup || !reg.Proof.current() {
		out.Reason = CleanupReasonContinuityUnknown
		return false
	}
	proposed := input.Binding.Cleanup
	if reg.Continuity == CleanupPriorUnresolved || !reg.Key.Equal(proposed) {
		known := reg.Key
		if reg.Continuity == CleanupPriorUnresolved && reg.Key.Equal(proposed) {
			if reg.Predecessor == nil || reg.Predecessor.Kind != OccurrenceCleanup ||
				!reg.Predecessor.Valid() || reg.Predecessor.Equal(proposed) {
				out.Recovery = RecoveryNone
				out.Reason = CleanupReasonContinuityUnknown
				return false
			}
			known = *reg.Predecessor
		}
		out.Binding = CleanupBindingMismatch
		out.RegistrationStatus = CleanupBindingMismatch
		out.Recovery = RecoveryNone
		if canReadCleanup(input, known) {
			out.Recovery = RecoveryQueryOnly
		}
		out.Reason = CleanupReasonReplacement
		return false
	}
	if reg.Continuity != CleanupFirstRegistered && reg.Continuity != CleanupSameRegistered {
		out.Reason = CleanupReasonContinuityUnknown
		return false
	}
	out.RegistrationStatus = CleanupBindingMatch
	return true
}

func reportCleanupTerminal(input CleanupAssessmentInput, out *CleanupAssessment) bool {
	if input.Lifecycle != CleanupTerminal {
		return false
	}
	if !input.OwnProof.accepted() || (input.Terminal != OperationSucceeded && input.Terminal != OperationFailed) {
		out.Reason = CleanupReasonOwnUnknown
		return true
	}
	out.HistoryOperation = input.Terminal
	if input.Payload != PayloadSame {
		out.Reason = CleanupReasonOwnUnknown
		return true
	}
	out.OutcomeAvailable = canReadCleanup(input, input.Binding.Cleanup)
	if !input.OwnProof.current() {
		out.Reason = CleanupReasonHistoricalTerminal
		return true
	}
	out.Operation = input.Terminal
	out.Reason = CleanupReasonTerminal
	if input.Terminal == OperationSucceeded && input.ResourceReleased && input.TailResolved && input.PriorFenced {
		out.Recovery, out.Reason = RecoveryReconciled, CleanupReasonReconciled
	}
	return true
}

// AssessCleanup preserves the original cleanup slot. Eligibility is possible
// only with an independently known registration plus positive unstarted and
// unconsumed proofs for that exact slot. Unknown acquisition outcome neither
// grants nor prevents this assessment.
func AssessCleanup(input CleanupAssessmentInput) CleanupAssessment {
	out := CleanupAssessment{
		Binding:            CompareCleanupBinding(input.Binding),
		RegistrationStatus: CleanupBindingUnknown,
		Recovery:           RecoveryNone, Admission: AdmissionHeld,
		Operation: OperationUndetermined, HistoryOperation: OperationUndetermined,
		AcquisitionOutcome: OperationUndetermined,
	}
	if input.Closed {
		out.Admission = AdmissionClosed
	}
	if validResultOperation(input.AcquisitionOutcome) {
		out.AcquisitionOutcome = input.AcquisitionOutcome
	}
	// Query permission is independently scoped to the key. It does not supply
	// parent, lifecycle, consumption or execution proof.
	if out.Binding != CleanupBindingInvalid && canReadCleanup(input, input.Binding.Cleanup) {
		out.Recovery = RecoveryQueryOnly
	}
	if out.Binding != CleanupBindingMatch {
		out.Reason = cleanupBindingReason(out.Binding)
		if out.Binding == CleanupBindingConflict {
			out.ConflictingRefs = competingCleanupRefs(input.Binding)
		}
		return out
	}
	if !assessCleanupRegistration(input, &out) {
		return out
	}
	if input.Payload == PayloadConflict {
		// Preserve a qualified original terminal as history without treating
		// the contradictory submission as a replay of it.
		reportCleanupTerminal(input, &out)
		out.Binding, out.Reason = CleanupBindingConflict, CleanupReasonPayloadConflict
		return out
	}
	if reportCleanupTerminal(input, &out) {
		return out
	}
	if input.OwnProof.current() && (input.Lifecycle == CleanupStarted || input.Consumption == CleanupConsumed) {
		if input.Lifecycle == CleanupStarted {
			out.Operation = OperationStarted
		}
		out.Reason = CleanupReasonConsumed
		return out
	}
	if !input.OwnProof.current() || input.Lifecycle != CleanupNotStarted || input.Consumption != CleanupUnconsumed {
		out.Reason = CleanupReasonOwnUnknown
		return out
	}
	if input.RecoveryAuthority != AuthorityValid || !exactCleanupKey(input.RecoveryKey, input.Binding.Cleanup) {
		out.Reason = CleanupReasonAuthority
		return out
	}
	if input.Closed && !input.ClosedPolicyAllows || input.Payload != PayloadSame ||
		!validResultOperation(input.AcquisitionOutcome) {
		out.Reason = CleanupReasonPolicy
		return out
	}
	if !input.DeadlineEnforced || !input.PriorFenced || !input.SingleConsume {
		out.Reason = CleanupReasonFence
		return out
	}
	switch input.Request {
	case CleanupInitial:
		if input.Registration.Continuity != CleanupFirstRegistered || !input.EffectAllowsInitial || !input.FirstNotSubmitted {
			out.Reason = CleanupReasonPolicy
			return out
		}
		out.Recovery, out.Reason = RecoveryCleanupEligible, CleanupReasonInitialEligible
	case CleanupRetry:
		if input.Registration.Continuity != CleanupSameRegistered || !input.EffectAllowsRetry {
			out.Reason = CleanupReasonPolicy
			return out
		}
		if !completeCleanupNoStart(input) {
			out.Reason = CleanupReasonOwnUnknown
			return out
		}
		out.Recovery, out.Reason, out.RetryEligible = RecoveryCleanupEligible, CleanupReasonRetryEligible, true
	default:
		out.Reason = CleanupReasonPolicy
	}
	return out
}
