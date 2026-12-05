package effectcontract

import "slices"

// ObservationState describes a qualified lookup, independently of the operation.
type ObservationState string

const (
	ObservationUnknown  ObservationState = "UNKNOWN"
	ObservationPresent  ObservationState = "PRESENT_CONFIRMED"
	ObservationNotFound ObservationState = "NOT_FOUND"
)

// OperationState describes the evidence-backed progress of the original operation.
type OperationState string

const (
	OperationUndetermined OperationState = "UNDETERMINED"
	OperationNotStarted   OperationState = "NOT_STARTED"
	OperationPending      OperationState = "PENDING"
	OperationStarted      OperationState = "STARTED"
	OperationSucceeded    OperationState = "SUCCEEDED"
	OperationFailed       OperationState = "FAILED"
)

// AuthorityState is applicability for one exact purpose at the supplied comparison point.
type AuthorityState string

const (
	AuthorityUnverified AuthorityState = "UNVERIFIED"
	AuthorityValid      AuthorityState = "VALID"
	AuthorityExpired    AuthorityState = "EXPIRED"
	AuthorityRevoked    AuthorityState = "REVOKED"
	AuthorityMismatch   AuthorityState = "MISMATCH"
)

// AdmissionState is the decision about a prospective use of a scope.
type AdmissionState string

const (
	AdmissionHeld   AdmissionState = "HELD"
	AdmissionClosed AdmissionState = "CLOSED"
	AdmissionOpen   AdmissionState = "OPEN"
)

// RecoveryState is the assessed handling of the original effect or cleanup.
type RecoveryState string

const (
	RecoveryNone            RecoveryState = "NONE"
	RecoveryQueryOnly       RecoveryState = "QUERY_ONLY"
	RecoveryCleanupEligible RecoveryState = "CLEANUP_ELIGIBLE"
	RecoveryReconciled      RecoveryState = "RECONCILED"
)

// State is the five-axis product. All axes are typed separately and have no
// common ordering. Evidence-based decisions do not issue capabilities.
type State struct {
	Observation ObservationState
	Operation   OperationState
	Authority   AuthorityState
	Admission   AdmissionState
	Recovery    RecoveryState
}

func validStateObservation(v ObservationState) bool {
	switch v {
	case ObservationUnknown, ObservationPresent, ObservationNotFound:
		return true
	}
	return false
}

func validStateOperation(v OperationState) bool {
	switch v {
	case OperationUndetermined, OperationNotStarted, OperationPending, OperationStarted, OperationSucceeded, OperationFailed:
		return true
	}
	return false
}

func validStateAuthority(v AuthorityState) bool {
	switch v {
	case AuthorityUnverified, AuthorityValid, AuthorityExpired, AuthorityRevoked, AuthorityMismatch:
		return true
	}
	return false
}

func validStateAdmission(v AdmissionState) bool {
	switch v {
	case AdmissionHeld, AdmissionClosed, AdmissionOpen:
		return true
	}
	return false
}

func validStateRecovery(v RecoveryState) bool {
	switch v {
	case RecoveryNone, RecoveryQueryOnly, RecoveryCleanupEligible, RecoveryReconciled:
		return true
	}
	return false
}

// Valid reports whether all axes are members of their own defined value sets.
func (s State) Valid() bool {
	return validStateObservation(s.Observation) && validStateOperation(s.Operation) &&
		validStateAuthority(s.Authority) && validStateAdmission(s.Admission) && validStateRecovery(s.Recovery)
}

// Equal compares two valid products without converting one axis into another.
func (s State) Equal(other State) bool { return s.Valid() && other.Valid() && s == other }

// AuthorizesMutation reports the capability of this pure state value.
func (State) AuthorizesMutation() bool { return false }

// SubjectKind distinguishes a single immutable effect from a finite Inventory projection.
type SubjectKind string

const (
	SubjectEffect    SubjectKind = "EFFECT"
	SubjectInventory SubjectKind = "INVENTORY"
)

// TargetSubject binds a comparison to an exact scope and cut. Effect carries
// its own original Owner and Scope. The independent Scope and Owner fields
// belong to the Inventory variant only. References are opaque values.
type TargetSubject struct {
	Kind           SubjectKind
	Effect         EffectQueryKey
	Scope          PhysicalScopeKey
	OwnerNamespace string
	OwnerID        string
	ProjectionID   string
	AcquisitionID  string
	Boundary       string
	PayloadRef     string
	CutID          string
	Incarnation    uint64
}

func stateScopeUnset(s PhysicalScopeKey) bool {
	return s.RealmID == "" && s.ConflictDomainID == "" && len(s.Path) == 0
}

func stateEffectUnset(q EffectQueryKey) bool {
	return stateScopeUnset(q.Scope) && q.OwnerNamespace == "" && q.OriginalOwnerID == "" &&
		q.OperationNamespace == "" && q.OriginalOperationID == "" && q.OriginalAttemptID == "" &&
		q.OriginalResourceID == "" && q.EffectClass == 0 && q.VerbID == "" && q.Kind == 0 &&
		q.SlotID == "" && q.OriginalAcquisitionID == ""
}

func (t TargetSubject) valid() bool {
	if t.CutID == "" {
		return false
	}
	switch t.Kind {
	case SubjectEffect:
		if !t.Effect.Valid() || !stateScopeUnset(t.Scope) || t.OwnerNamespace != "" ||
			t.OwnerID != "" || t.ProjectionID != "" || t.Boundary == "" || t.Incarnation == 0 {
			return false
		}
		switch t.Effect.Kind {
		case OccurrenceAcquisition:
			return t.AcquisitionID == t.Effect.SlotID
		case OccurrenceCleanup:
			return t.AcquisitionID == t.Effect.OriginalAcquisitionID
		default:
			return t.AcquisitionID == "" || validCanonicalID(t.AcquisitionID)
		}
	case SubjectInventory:
		return t.Scope.Valid() && stateEffectUnset(t.Effect) && validCanonicalID(t.OwnerNamespace) &&
			validCanonicalID(t.OwnerID) && t.ProjectionID != "" && t.AcquisitionID == "" &&
			t.Boundary == "" && t.PayloadRef == "" && t.Incarnation == 0
	default:
		return false
	}
}

func (t TargetSubject) equal(other TargetSubject) bool {
	if t.Kind != other.Kind || t.CutID != other.CutID {
		return false
	}
	switch t.Kind {
	case SubjectEffect:
		return t.Effect.Equal(other.Effect) && t.AcquisitionID == other.AcquisitionID &&
			t.Boundary == other.Boundary && t.Incarnation == other.Incarnation && t.PayloadRef == other.PayloadRef
	case SubjectInventory:
		return t.Scope.Equal(other.Scope) && t.OwnerNamespace == other.OwnerNamespace &&
			t.OwnerID == other.OwnerID && t.ProjectionID == other.ProjectionID
	default:
		return false
	}
}

// AuthorityRole keeps authorization evidence tied to a single use.
type AuthorityRole string

const (
	RoleQuery     AuthorityRole = "QUERY"
	RoleExecution AuthorityRole = "EXECUTION"
	RoleRecovery  AuthorityRole = "RECOVERY"
	RoleAdmission AuthorityRole = "ADMISSION"
)

// ReadPurpose distinguishes current assessment from disclosure of retained history.
type ReadPurpose string

const (
	PurposeCurrentAssessment ReadPurpose = "CURRENT_ASSESSMENT"
	PurposeHistoricalInquiry ReadPurpose = "HISTORICAL_INQUIRY"
)

const (
	ActionOriginalOperationInspect = "ORIGINAL_OPERATION_INSPECT"
	ActionResultRead               = "RESULT_READ"
	ActionOwnerInventoryRead       = "OWNER_INVENTORY_READ"
	ActionReceiptRead              = "RECEIPT_READ"
	ActionAcquisitionRead          = "ACQUISITION_READ"
	ActionEvidenceRead             = "EVIDENCE_READ"
	ActionStart                    = "START"
	ActionStop                     = "STOP"
	ActionClose                    = "CLOSE"
	ActionRelease                  = "RELEASE"
	ActionCleanup                  = "CLEANUP"
)

// GrantBinding is the exact subject, role, audience, action and purpose to compare.
type GrantBinding struct {
	Role                          AuthorityRole
	ReaderID, SessionID, Audience string
	Action                        string
	Purpose                       ReadPurpose
	Target                        TargetSubject
}

func (g GrantBinding) valid() bool {
	if !g.Target.valid() || g.ReaderID == "" || g.SessionID == "" || g.Audience == "" || g.Action == "" {
		return false
	}
	switch g.Role {
	case RoleQuery:
		if g.Purpose != PurposeCurrentAssessment && g.Purpose != PurposeHistoricalInquiry {
			return false
		}
		if g.Target.Kind == SubjectEffect && g.Purpose == PurposeCurrentAssessment && g.Target.PayloadRef == "" {
			return false
		}
		switch g.Action {
		case ActionOwnerInventoryRead:
			return g.Target.Kind == SubjectInventory
		case ActionOriginalOperationInspect, ActionResultRead, ActionReceiptRead, ActionAcquisitionRead, ActionEvidenceRead:
			return g.Target.Kind == SubjectEffect && (g.Action != ActionAcquisitionRead || g.Target.AcquisitionID != "")
		default:
			return false
		}
	case RoleExecution, RoleAdmission:
		return g.Target.Kind == SubjectEffect && g.Target.Effect.Kind != OccurrenceCleanup && g.Target.PayloadRef != "" &&
			g.Purpose == "" && g.Action == ActionStart
	case RoleRecovery:
		return g.Target.Kind == SubjectEffect && g.Target.Effect.Kind == OccurrenceCleanup &&
			g.Target.PayloadRef != "" && g.Purpose == "" && matchesRecoveryAction(g.Action, g.Target.Effect.VerbID)
	default:
		return false
	}
}

func matchesRecoveryAction(action, verb string) bool {
	switch action {
	case ActionStop:
		return verb == "stop"
	case ActionClose:
		return verb == "close"
	case ActionRelease:
		return verb == "release"
	case ActionCleanup:
		return verb == "cleanup"
	default:
		return false
	}
}

func (g GrantBinding) equal(other GrantBinding) bool {
	return g.Role == other.Role && g.ReaderID == other.ReaderID && g.SessionID == other.SessionID &&
		g.Audience == other.Audience && g.Action == other.Action && g.Purpose == other.Purpose &&
		g.Target.equal(other.Target)
}

// AuthorityGrant carries the grant and its corresponding independent verification
// reference. The reference is evidence supplied by the caller's verifier.
type AuthorityGrant struct {
	Binding                                       GrantBinding
	Ref, VerifiedRef, Issuer, PolicyDigest, Clock string
	PolicyRevision, Epoch, NotBefore, NotAfter    uint64
}

// sameEnvelope compares the immutable verified contents. Responsive
// verification references can differ between reads of the same grant.
func (g AuthorityGrant) sameEnvelope(other AuthorityGrant) bool {
	return g.Ref == other.Ref && g.Binding.equal(other.Binding) && g.Issuer == other.Issuer &&
		g.PolicyDigest == other.PolicyDigest && g.PolicyRevision == other.PolicyRevision &&
		g.Epoch == other.Epoch && g.Clock == other.Clock &&
		g.NotBefore == other.NotBefore && g.NotAfter == other.NotAfter
}

// AuthorityHead is the current verified policy and revocation view. The
// independent readback and restore-boundary references are separate facts.
type AuthorityHead struct {
	Issuer, PolicyDigest, VerifiedRef, ReadBackRef, OutsideRestoreRef string
	PolicyRevision, Epoch                                             uint64
	RevokedGrantRefs                                                  []string
}

func (h AuthorityHead) current() bool {
	return h.Issuer != "" && h.PolicyRevision != 0 && h.PolicyDigest != "" && h.Epoch != 0 &&
		h.VerifiedRef != "" && h.ReadBackRef != "" && h.OutsideRestoreRef != ""
}

// TrustedTime is a supplied closed time interval in the named authority clock
// domain. The grant's expiration is an exclusive upper bound.
type TrustedTime struct {
	Clock, Ref string
	Min, Max   uint64
}

// AuthorityInput carries a verifier's supplied grant, policy and clock facts.
type AuthorityInput struct {
	Expected GrantBinding
	Grant    AuthorityGrant
	Head     AuthorityHead
	Time     TrustedTime
}

// AssessAuthority evaluates applicability for one binding. Verified mismatches
// and revocations are resolved before an independently proved expiry.
func AssessAuthority(input AuthorityInput) AuthorityState {
	g := input.Grant
	if !input.Expected.valid() || !g.Binding.valid() || g.Ref == "" || g.VerifiedRef == "" ||
		g.Issuer == "" || g.Clock == "" || g.PolicyDigest == "" || g.PolicyRevision == 0 ||
		g.Epoch == 0 || g.NotAfter <= g.NotBefore {
		return AuthorityUnverified
	}
	if !g.Binding.equal(input.Expected) {
		return AuthorityMismatch
	}
	h := input.Head
	checkedHead := h.current()
	if checkedHead && (g.Issuer != h.Issuer || g.PolicyRevision != h.PolicyRevision ||
		g.PolicyDigest != h.PolicyDigest || g.Epoch != h.Epoch) {
		return AuthorityMismatch
	}
	if checkedHead && slices.Contains(h.RevokedGrantRefs, g.Ref) {
		return AuthorityRevoked
	}
	now := input.Time
	if now.Clock != g.Clock || now.Ref == "" || now.Min > now.Max {
		return AuthorityUnverified
	}
	if now.Min >= g.NotAfter {
		return AuthorityExpired
	}
	if !checkedHead || now.Min < g.NotBefore || now.Max >= g.NotAfter {
		return AuthorityUnverified
	}
	return AuthorityValid
}

// QueryDecision is the eligibility of a single read-only request.
type QueryDecision string

const (
	QueryDeny          QueryDecision = "DENY"
	QueryAllowReadOnly QueryDecision = "ALLOW_READ_ONLY"
)

// StateReason identifies an assessment's primary blocking or positive condition.
type StateReason string

const (
	StateReasonInvalid       StateReason = "INVALID_SHAPE"
	StateReasonAuthority     StateReason = "AUTHORITY_INAPPLICABLE"
	StateReasonReadRoute     StateReason = "READ_ROUTE_UNQUALIFIED"
	StateReasonReadBinding   StateReason = "READ_BINDING_MISMATCH"
	StateReasonReadBack      StateReason = "READBACK_UNQUALIFIED"
	StateReasonReadEligible  StateReason = "READ_ONLY_ELIGIBLE"
	StateReasonClosed        StateReason = "CURRENT_CLOSED"
	StateReasonConflict      StateReason = "EVIDENCE_CONFLICT"
	StateReasonIncomplete    StateReason = "ADMISSION_EVIDENCE_INCOMPLETE"
	StateReasonHold          StateReason = "HOLD_UNRESOLVED"
	StateReasonOpen          StateReason = "CURRENT_OPEN"
	StateReasonRetryBinding  StateReason = "RETRY_BINDING_MISMATCH"
	StateReasonRetryConsumed StateReason = "RETRY_SLOT_NOT_UNCONSUMED"
	StateReasonRetryMissing  StateReason = "RETRY_EVIDENCE_INCOMPLETE"
	StateReasonRetryEligible StateReason = "RETRY_ELIGIBLE"
)

// ReadRequest describes one named reading operation. AdditionalActions asks
// for a combined action and is never eligible on the read path.
type ReadRequest struct {
	Version           uint16
	Binding           GrantBinding
	InquiryID         string
	AdditionalActions []string
}

// ReadRoute contains independent proof references for the read-only route.
type ReadRoute struct{ ReadOnlyRef, AuditRef, QuotaRef string }

// ResultReadView binds the independently verified result owner and designated
// ledger to this request, projection, and cut. It uses the result authority's
// lineage/revision separately from the Query grant policy head.
type ResultReadView struct {
	Binding                                                          GrantBinding
	InquiryID, WriterID, LedgerID, Lineage, VerifiedRef, ReadBackRef string
	Revision                                                         uint64
}

// ReadRelease contains the response binding and current read authorization at
// release. PolicyDigest belongs to the Query authorization head. WriterID,
// LedgerID, Lineage and Revision identify the designated result view. The
// observation is supplied by the verifier of the response and its coverage.
type ReadRelease struct {
	Authority                                                                                   AuthorityInput
	Binding                                                                                     GrantBinding
	WriterID, LedgerID                                                                          string
	InquiryID, ReadBackRef, CoverageRef, OutsideRestoreRef, Lineage, PolicyDigest, RetentionRef string
	Revision                                                                                    uint64
	Observation                                                                                 ObservationState
}

func (v ResultReadView) matches(request ReadRequest, release ReadRelease) bool {
	return v.VerifiedRef != "" && v.WriterID != "" && v.LedgerID != "" && v.Lineage != "" &&
		v.Revision != 0 && v.ReadBackRef != "" && v.Binding.valid() && v.Binding.equal(request.Binding) &&
		v.InquiryID == request.InquiryID && v.WriterID == release.WriterID && v.LedgerID == release.LedgerID &&
		v.Lineage == release.Lineage && v.Revision == release.Revision && v.ReadBackRef == release.ReadBackRef
}

// ReadInput contains only supplied facts. With no Release it assesses route
// eligibility without disclosing a result.
type ReadInput struct {
	Request    ReadRequest
	Authority  AuthorityInput
	Route      ReadRoute
	ResultView ResultReadView
	Release    *ReadRelease
}

// ReadAssessment reports eligibility and disclosure from supplied read facts.
type ReadAssessment struct {
	Comparison  ComparisonStatus
	Authority   AuthorityState
	Decision    QueryDecision
	Observation ObservationState
	Disclosure  bool
	Reason      StateReason
}

// AssessRead keeps the positive grant decision separate from whether the route
// and response may be used. It returns no result data, reference, or existence
// assertion on denial.
func AssessRead(input ReadInput) ReadAssessment {
	out := ReadAssessment{Comparison: ComparisonUnknown, Authority: AuthorityUnverified,
		Decision: QueryDeny, Observation: ObservationUnknown, Reason: StateReasonAuthority}
	request := input.Request
	want := request.Binding
	if request.Version != 1 || request.InquiryID == "" || len(request.AdditionalActions) != 0 ||
		want.Role != RoleQuery || !want.valid() {
		out.Comparison, out.Reason = ComparisonInvalid, StateReasonInvalid
		return out
	}
	a := input.Authority
	a.Expected = want
	out.Authority = AssessAuthority(a)
	if out.Authority != AuthorityValid {
		return out
	}
	if input.Route.ReadOnlyRef == "" || input.Route.AuditRef == "" || input.Route.QuotaRef == "" {
		out.Reason = StateReasonReadRoute
		return out
	}
	if input.Release == nil {
		out.Comparison, out.Decision, out.Reason = ComparisonCoherent, QueryAllowReadOnly, StateReasonReadEligible
		return out
	}
	r := *input.Release
	releaseAuthority := r.Authority
	releaseAuthority.Expected = want
	if releaseAuthority.Grant.Ref == a.Grant.Ref && releaseAuthority.Grant.VerifiedRef != "" &&
		!a.Grant.sameEnvelope(releaseAuthority.Grant) {
		out.Authority, out.Comparison, out.Reason = AuthorityMismatch, ComparisonConflict, StateReasonConflict
		return out
	}
	out.Authority = AssessAuthority(releaseAuthority)
	if out.Authority != AuthorityValid {
		return out
	}
	if releaseAuthority.Grant.Ref != a.Grant.Ref || !r.Binding.valid() || !r.Binding.equal(want) ||
		r.InquiryID != request.InquiryID || r.PolicyDigest != releaseAuthority.Head.PolicyDigest {
		out.Reason = StateReasonReadBinding
		return out
	}
	// Both samples are bound to the same grant clock. A provably older
	// release check cannot establish applicability at disclosure.
	if releaseAuthority.Time.Max < a.Time.Min {
		out.Authority = AuthorityUnverified
		return out
	}
	if !validStateObservation(r.Observation) {
		out.Comparison, out.Reason = ComparisonInvalid, StateReasonInvalid
		return out
	}
	if !input.ResultView.matches(request, r) ||
		(want.Purpose == PurposeCurrentAssessment && r.OutsideRestoreRef == "") ||
		(want.Purpose == PurposeHistoricalInquiry && r.RetentionRef == "") ||
		((r.Observation == ObservationNotFound || want.Target.Kind == SubjectInventory ||
			(want.Purpose == PurposeCurrentAssessment && r.Observation == ObservationPresent)) && r.CoverageRef == "") {
		out.Reason = StateReasonReadBack
		return out
	}
	out.Comparison, out.Decision, out.Reason = ComparisonCoherent, QueryAllowReadOnly, StateReasonReadEligible
	out.Observation = r.Observation
	out.Disclosure = r.Observation != ObservationUnknown
	return out
}

// GateBinding is the prospective effect and exact current decision point.
type GateBinding struct {
	Version                                                uint16
	Target                                                 TargetSubject
	Lineage                                                string
	Revision, WriterEpoch, AdmissionEpoch, RevocationEpoch uint64
}

func (b GateBinding) valid() bool {
	return b.Version == 1 && b.Target.Kind == SubjectEffect && b.Target.valid() &&
		b.Target.PayloadRef != "" && b.Lineage != "" && b.Revision != 0 && b.WriterEpoch != 0 &&
		b.AdmissionEpoch != 0 && b.RevocationEpoch != 0
}

func (b GateBinding) equal(o GateBinding) bool {
	return b.Version == o.Version && b.Lineage == o.Lineage && b.Revision == o.Revision &&
		b.WriterEpoch == o.WriterEpoch && b.AdmissionEpoch == o.AdmissionEpoch &&
		b.RevocationEpoch == o.RevocationEpoch && b.Target.equal(o.Target)
}

// GateEvidence is a separately verified readback from the Admission authority.
type GateEvidence struct {
	Binding                       GateBinding
	Decision                      AdmissionState
	Ref, VerifiedRef, ReadBackRef string
	RosterRef, RosterReadBackRef  string
}

// HoldCauseKind distinguishes an original effect from a scope-level cause.
type HoldCauseKind string

const (
	HoldCauseOriginal HoldCauseKind = "ORIGINAL_EFFECT"
	HoldCauseScope    HoldCauseKind = "SCOPE_CAUSE"
)

// HoldCause is the typed source of one hold within its separately bound Scope.
type HoldCause struct {
	Kind         HoldCauseKind
	Original     EffectQueryKey
	ScopeCauseID string
}

func (c HoldCause) valid() bool {
	switch c.Kind {
	case HoldCauseOriginal:
		return c.Original.Valid() && c.ScopeCauseID == ""
	case HoldCauseScope:
		return stateEffectUnset(c.Original) && validCanonicalID(c.ScopeCauseID)
	default:
		return false
	}
}

func (c HoldCause) equal(other HoldCause) bool {
	if c.Kind != other.Kind {
		return false
	}
	switch c.Kind {
	case HoldCauseOriginal:
		return c.Original.Equal(other.Original)
	case HoldCauseScope:
		return c.ScopeCauseID == other.ScopeCauseID
	default:
		return false
	}
}

// HoldDisposition is the independently verified claim of the hold record.
type HoldDisposition string

const (
	HoldPending HoldDisposition = "PENDING"
	HoldCleared HoldDisposition = "CLEARED"
)

// HoldEvidence relates an independently read hold to the assessed roster and
// cut. ScopeView carries the independently supplied current side of a
// catalog comparison for Scope.
type HoldEvidence struct {
	ID, Lineage, Ref, VerifiedRef, RosterRef, CutID string
	Revision                                        uint64
	Scope                                           PhysicalScopeKey
	ScopeView                                       ScopeSide
	Cause                                           HoldCause
	Disposition                                     HoldDisposition
	Clearance                                       *HoldClearance
}

// HoldClearance binds an independently qualified release proof to one exact
// hold record and its original-effect or scope-level cause.
type HoldClearance struct {
	Ref, VerifiedRef, HoldID, HoldLineage, HoldRecordRef, RosterRef, CutID string
	HoldRevision                                                           uint64
	Scope                                                                  PhysicalScopeKey
	Cause                                                                  HoldCause
}

func (p *HoldClearance) matches(h HoldEvidence) bool {
	return p != nil && p.Ref != "" && p.VerifiedRef != "" &&
		p.HoldID == h.ID && p.HoldLineage == h.Lineage && p.HoldRevision == h.Revision &&
		p.HoldRecordRef == h.Ref && p.RosterRef == h.RosterRef && p.CutID == h.CutID &&
		p.Scope.Equal(h.Scope) && p.Cause.valid() && p.Cause.equal(h.Cause)
}

// AdmissionInput keeps historical operation evidence separate from the
// prospective target. Use EvidenceBlocker only for evidence applicable to
// this exact target. The empty value adds no such blocker. ScopeView and
// ScopeCut supply the current catalog view for exact overlap proofs.
type AdmissionInput struct {
	Binding                                       GateBinding
	Gates                                         []GateEvidence
	Holds                                         []HoldEvidence
	RosterRef, RosterReadBackRef, OldWorkFenceRef string
	ScopeView                                     ScopeSide
	ScopeCut                                      ScopeCatalogCut
	ScopeProofs                                   []ScopeProof
	Authorization                                 AuthorityInput
	EvidenceBlocker                               ComparisonStatus
}

// AdmissionAssessment projects a decision from independently supplied proofs.
// Refs preserves the sorted, unique supporting references.
type AdmissionAssessment struct {
	Comparison     ComparisonStatus
	Decision       AdmissionState
	Reason         StateReason
	Refs           []string
	ClearedHoldIDs []string
}

func uniqueStateRefs(refs []string) []string {
	slices.Sort(refs)
	return slices.Compact(refs)
}

type holdIdentity struct {
	id, lineage string
	revision    uint64
}

type holdAssessment struct {
	refs, cleared []string
	pending       bool
	conflict      bool
}

func assessStateHolds(input AdmissionInput) holdAssessment {
	out := holdAssessment{}
	holds := make(map[holdIdentity]HoldEvidence)
	scope := input.Binding.Target.Effect.Scope
	for _, h := range input.Holds {
		if h.ID == "" || h.Lineage == "" || h.Revision == 0 || h.Ref == "" || h.VerifiedRef == "" ||
			!h.Scope.Valid() || input.RosterRef == "" || h.RosterRef != input.RosterRef ||
			h.CutID != input.Binding.Target.CutID || !h.Cause.valid() ||
			(h.Disposition != HoldPending && h.Disposition != HoldCleared) {
			out.pending = true
			continue
		}
		out.refs = append(out.refs, h.Ref)
		k := holdIdentity{h.ID, h.Lineage, h.Revision}
		if prior, found := holds[k]; found &&
			(!prior.Scope.Equal(h.Scope) || !prior.Cause.equal(h.Cause) || prior.Disposition != h.Disposition) {
			out.conflict = true
		}
		holds[k] = h

		left, right := ScopeSide{Key: h.Scope}, ScopeSide{Key: scope}
		if h.ScopeView.Key.Equal(h.Scope) && input.ScopeView.Key.Equal(scope) &&
			input.ScopeView.GateRevision == input.Binding.Revision &&
			input.ScopeCut.CutID == input.Binding.Target.CutID {
			left, right = h.ScopeView, input.ScopeView
		}
		relation := CompareScopeOverlap(left, right, input.ScopeCut, input.ScopeProofs...)
		out.refs = append(out.refs, relation.EvidenceRefs...)
		if relation.Conflict {
			out.conflict = true
			continue
		}
		if relation.Relation == RelationUnknown {
			out.pending = true
			continue
		}
		if relation.Relation == RelationDisjoint {
			continue
		}
		if h.Disposition != HoldCleared || !h.Clearance.matches(h) {
			out.pending = true
			continue
		}
		out.refs = append(out.refs, h.Clearance.Ref)
		out.cleared = append(out.cleared, h.ID)
	}
	if out.conflict {
		out.cleared = nil
	}
	return out
}

func validStateComparison(v ComparisonStatus) bool {
	switch v {
	case "", ComparisonCoherent, ComparisonUnknown, ComparisonInvalid, ComparisonConflict:
		return true
	}
	return false
}

// AssessAdmission preserves an independently established current CLOSED.
// A positive OPEN decision still requires an exact valid execution grant,
// a complete reconciled roster, and independent fencing evidence.
func AssessAdmission(input AdmissionInput) AdmissionAssessment {
	out := AdmissionAssessment{Comparison: ComparisonUnknown, Decision: AdmissionHeld, Reason: StateReasonIncomplete}
	if !input.Binding.valid() {
		out.Comparison, out.Reason = ComparisonInvalid, StateReasonInvalid
		return out
	}

	var closed, open, openClaim, held, invalid bool
	for _, g := range input.Gates {
		if g.Ref == "" || g.VerifiedRef == "" || g.ReadBackRef == "" ||
			!g.Binding.valid() || !g.Binding.equal(input.Binding) {
			continue
		}
		if !validStateAdmission(g.Decision) {
			invalid = true
			continue
		}
		if g.Decision == AdmissionOpen {
			if g.RosterRef == "" || g.RosterReadBackRef == "" {
				continue
			}
			openClaim = true
			open = open || (g.RosterRef == input.RosterRef && g.RosterReadBackRef == input.RosterReadBackRef)
		}
		out.Refs = append(out.Refs, g.Ref)
		closed = closed || g.Decision == AdmissionClosed
		held = held || g.Decision == AdmissionHeld
	}
	holds := assessStateHolds(input)
	out.Refs = uniqueStateRefs(append(out.Refs, holds.refs...))
	out.ClearedHoldIDs = uniqueStateRefs(holds.cleared)
	if closed {
		out.Decision, out.Comparison, out.Reason = AdmissionClosed, ComparisonCoherent, StateReasonClosed
	}
	if (closed && openClaim) || (held && open) || holds.conflict || input.EvidenceBlocker == ComparisonConflict {
		out.Comparison, out.Reason = ComparisonConflict, StateReasonConflict
		return out
	}
	if invalid || !validStateComparison(input.EvidenceBlocker) || input.EvidenceBlocker == ComparisonInvalid {
		out.Comparison, out.Reason = ComparisonInvalid, StateReasonInvalid
		return out
	}
	if closed {
		return out
	}
	if holds.pending {
		out.Reason = StateReasonHold
		return out
	}
	if !open || input.EvidenceBlocker == ComparisonUnknown || input.RosterRef == "" ||
		input.RosterReadBackRef == "" || input.OldWorkFenceRef == "" {
		return out
	}
	grant := input.Authorization
	if grant.Expected.Role != RoleExecution || grant.Expected.Action != ActionStart ||
		!grant.Expected.Target.equal(input.Binding.Target) || AssessAuthority(grant) != AuthorityValid {
		out.Reason = StateReasonAuthority
		return out
	}
	out.Decision, out.Comparison, out.Reason = AdmissionOpen, ComparisonCoherent, StateReasonOpen
	return out
}

// AttemptUse records consumption independently of physical start evidence.
type AttemptUse string

const (
	AttemptUnknown    AttemptUse = "UNKNOWN"
	AttemptUnconsumed AttemptUse = "UNCONSUMED"
	AttemptConsumed   AttemptUse = "CONSUMED"
)

// RetryInput contains supplied proof of the same operation and its unconsumed
// attempt. All positive conditions are independent.
type RetryInput struct {
	Original, Requested                                           TargetSubject
	Status                                                        ComparisonStatus
	Operation                                                     OperationState
	Attempt                                                       AttemptUse
	NoStartRef, ConsumptionRef, PolicyRef, FenceRef, SamePointRef string
	Authorization                                                 AuthorityInput
	Admission                                                     AdmissionInput
}

// RetryAssessment is the eligibility comparison of a particular retry.
type RetryAssessment struct {
	Eligible bool
	Reason   StateReason
}

// AssessRetry assesses an ordinary retry using supplied evidence. Use
// AssessCleanup to assess a retry of a cleanup.
func AssessRetry(input RetryInput) RetryAssessment {
	if input.Original.Kind != SubjectEffect || input.Original.Effect.Kind == OccurrenceCleanup ||
		!input.Original.valid() || !input.Requested.valid() ||
		!input.Original.equal(input.Requested) {
		return RetryAssessment{Reason: StateReasonRetryBinding}
	}
	if input.Attempt != AttemptUnconsumed {
		return RetryAssessment{Reason: StateReasonRetryConsumed}
	}
	if input.Status != ComparisonCoherent || input.Operation != OperationNotStarted ||
		input.NoStartRef == "" || input.ConsumptionRef == "" || input.PolicyRef == "" ||
		input.FenceRef == "" || input.SamePointRef == "" {
		return RetryAssessment{Reason: StateReasonRetryMissing}
	}
	grant := input.Authorization
	if grant.Expected.Role != RoleExecution || grant.Expected.Action != ActionStart ||
		!grant.Expected.Target.equal(input.Requested) || AssessAuthority(grant) != AuthorityValid {
		return RetryAssessment{Reason: StateReasonAuthority}
	}
	if !input.Admission.Binding.Target.equal(input.Requested) ||
		AssessAdmission(input.Admission).Decision != AdmissionOpen {
		return RetryAssessment{Reason: StateReasonIncomplete}
	}
	return RetryAssessment{Eligible: true, Reason: StateReasonRetryEligible}
}

// StateInput combines assessments for an exact historical original and an
// independently scoped prospective Admission candidate.
type StateInput struct {
	Original        TargetSubject
	Observation     ObservationState
	Operation       OperationState
	EffectAuthority AuthorityInput
	Admission       AdmissionInput
	Read            *ReadInput
}

// StateAssessment reports the internal product and its structural comparison.
type StateAssessment struct {
	State      State
	Comparison ComparisonStatus
}

// AssessState keeps a qualified historical operation visible internally even
// when its read or execution authority becomes inapplicable. Query eligibility
// contributes at most QUERY_ONLY. Admission is evaluated separately and
// cannot open using the same execution grant proved revoked here.
func AssessState(input StateInput) StateAssessment {
	admission := AssessAdmission(input.Admission)
	out := StateAssessment{
		State: State{
			Observation: ObservationUnknown,
			Operation:   OperationUndetermined,
			Authority:   AuthorityUnverified,
			Admission:   admission.Decision,
			Recovery:    RecoveryNone,
		},
		Comparison: admission.Comparison,
	}
	if input.Original.Kind != SubjectEffect || !input.Original.valid() ||
		!validStateObservation(input.Observation) || !validStateOperation(input.Operation) {
		out.Comparison = ComparisonInvalid
		if admission.Decision != AdmissionClosed {
			out.State.Admission = AdmissionHeld
		}
		return out
	}
	out.State.Observation, out.State.Operation = input.Observation, input.Operation
	if input.EffectAuthority.Expected.Role == RoleExecution &&
		input.EffectAuthority.Expected.Target.equal(input.Original) {
		out.State.Authority = AssessAuthority(input.EffectAuthority)
	}
	if admission.Decision == AdmissionOpen && out.State.Authority == AuthorityRevoked &&
		input.EffectAuthority.Grant.sameEnvelope(input.Admission.Authorization.Grant) {
		out.State.Admission, out.Comparison = AdmissionHeld, ComparisonConflict
	}
	if input.Read != nil && input.Read.Request.Binding.Target.equal(input.Original) &&
		AssessRead(*input.Read).Decision == QueryAllowReadOnly {
		out.State.Recovery = RecoveryQueryOnly
	}
	return out
}
