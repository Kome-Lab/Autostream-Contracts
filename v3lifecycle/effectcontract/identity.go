package effectcontract

import (
	"bytes"
	"slices"
)

const (
	asekHeaderSize     = 14
	asplHeaderSize     = 11
	maxFrameBody       = 4096
	physicalScopeFrame = 1
	effectQueryFrame   = 2
)

// IdentityError names a stable structural or evidence-comparison rejection.
type IdentityError string

func (e IdentityError) Error() string { return string(e) }

const (
	ErrInvalidEncoding           IdentityError = "INVALID_ENCODING"
	ErrKeyKindMismatch           IdentityError = "KEY_KIND_MISMATCH"
	ErrUnsupportedVersion        IdentityError = "UNSUPPORTED_VERSION"
	ErrPayloadNoncanonical       IdentityError = "PAYLOAD_NONCANONICAL"
	ErrPayloadVersionUnsupported IdentityError = "PAYLOAD_VERSION_UNSUPPORTED"
	ErrPayloadProfileUnsupported IdentityError = "PAYLOAD_PROFILE_UNSUPPORTED"
	ErrPayloadEvidenceRejected   IdentityError = "PAYLOAD_EVIDENCE_REJECTED"
	ErrPayloadEvidenceIncomplete IdentityError = "PAYLOAD_EVIDENCE_INCOMPLETE"
)

// PhysicalScopeKey identifies a hierarchy node in one physical conflict domain.
type PhysicalScopeKey struct {
	RealmID          string
	ConflictDomainID string
	Path             []string
}

// EffectClass classifies a physical effect without partitioning its physical scope.
type EffectClass uint8

const (
	EffectControlState EffectClass = iota + 1
	EffectLocalFile
	EffectProcess
	EffectMediaResource
	EffectNetwork
	EffectDelivery
	EffectExternalProvider
	EffectExecutionControl
	EffectResourceCleanup
	EffectRestoreControl
)

// OccurrenceKind determines how the original slot and its parent are represented.
type OccurrenceKind uint8

const (
	OccurrenceOrdinary OccurrenceKind = iota + 1
	OccurrenceAcquisition
	OccurrenceCleanup
)

// EffectQueryKey binds a query to its original effect, independently of current authority.
type EffectQueryKey struct {
	Scope                 PhysicalScopeKey
	OwnerNamespace        string
	OriginalOwnerID       string
	OperationNamespace    string
	OriginalOperationID   string
	OriginalAttemptID     string
	OriginalResourceID    string
	EffectClass           EffectClass
	VerbID                string
	Kind                  OccurrenceKind
	SlotID                string
	OriginalAcquisitionID string
}

func asciiLetterOrDigit(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= '0' && value <= '9'
}

func validCanonicalID(value string) bool {
	if len(value) < 1 || len(value) > 64 || !asciiLetterOrDigit(value[0]) || !asciiLetterOrDigit(value[len(value)-1]) {
		return false
	}
	for i := 1; i < len(value)-1; i++ {
		ch := value[i]
		if !asciiLetterOrDigit(ch) && ch != '.' && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

// Valid reports whether the key can be encoded as an ASEK V1 Scope frame.
func (key PhysicalScopeKey) Valid() bool {
	if !validCanonicalID(key.RealmID) || !validCanonicalID(key.ConflictDomainID) || len(key.Path) < 1 || len(key.Path) > 16 {
		return false
	}
	for _, id := range key.Path {
		if !validCanonicalID(id) {
			return false
		}
	}
	return true
}

// Valid reports whether the key can be encoded as an ASEK V1 Query frame.
func (key EffectQueryKey) Valid() bool {
	if !key.Scope.Valid() || key.EffectClass < EffectControlState || key.EffectClass > EffectRestoreControl {
		return false
	}
	for _, id := range key.ids() {
		if !validCanonicalID(id) {
			return false
		}
	}
	if !validCanonicalID(key.VerbID) || !validCanonicalID(key.SlotID) {
		return false
	}
	switch key.Kind {
	case OccurrenceOrdinary, OccurrenceAcquisition:
		return key.OriginalAcquisitionID == ""
	case OccurrenceCleanup:
		return validCanonicalID(key.OriginalAcquisitionID)
	default:
		return false
	}
}

func (key EffectQueryKey) ids() [6]string {
	return [6]string{key.OwnerNamespace, key.OriginalOwnerID, key.OperationNamespace,
		key.OriginalOperationID, key.OriginalAttemptID, key.OriginalResourceID}
}

func appendWireID(dst []byte, id string) []byte {
	return append(append(dst, byte(len(id))), id...)
}

func appendWireU16(dst []byte, value uint16) []byte {
	return append(dst, byte(value>>8), byte(value))
}

func wireU16(raw []byte) uint16 {
	return uint16(raw[0])<<8 | uint16(raw[1])
}

func asekFrame(kind byte, body []byte) []byte {
	header := []byte{'A', 'S', 'E', 'K', kind, 0, 1, 0, 1, 0, 1, 0}
	header = appendWireU16(header, uint16(len(body)))
	return append(header, body...)
}

// Encode returns fresh canonical ASEK V1 Scope bytes.
func (key PhysicalScopeKey) Encode() ([]byte, error) {
	if !key.Valid() {
		return nil, ErrInvalidEncoding
	}
	body := appendWireID(nil, key.RealmID)
	body = appendWireID(body, key.ConflictDomainID)
	body = append(body, byte(len(key.Path)))
	for _, id := range key.Path {
		body = appendWireID(body, id)
	}
	return asekFrame(physicalScopeFrame, body), nil
}

// Encode returns fresh canonical ASEK V1 Query bytes.
func (key EffectQueryKey) Encode() ([]byte, error) {
	if !key.Valid() {
		return nil, ErrInvalidEncoding
	}
	scope, err := key.Scope.Encode()
	if err != nil {
		return nil, err
	}
	body := appendWireU16(nil, uint16(len(scope)))
	body = append(body, scope...)
	for _, id := range key.ids() {
		body = appendWireID(body, id)
	}
	body = append(body, byte(key.EffectClass))
	body = appendWireID(body, key.VerbID)
	body = append(body, byte(key.Kind))
	body = appendWireID(body, key.SlotID)
	if key.Kind == OccurrenceCleanup {
		body = appendWireID(append(body, 1), key.OriginalAcquisitionID)
	} else {
		body = append(body, 0)
	}
	return asekFrame(effectQueryFrame, body), nil
}

func asekBody(frame []byte, expectedKind byte) ([]byte, error) {
	if len(frame) < asekHeaderSize || len(frame) > asekHeaderSize+maxFrameBody ||
		string(frame[:4]) != "ASEK" || int(wireU16(frame[12:14])) != len(frame)-asekHeaderSize {
		return nil, ErrInvalidEncoding
	}
	switch frame[4] {
	case physicalScopeFrame, effectQueryFrame:
	default:
		return nil, ErrInvalidEncoding
	}
	if expectedKind != 0 && frame[4] != expectedKind {
		return nil, ErrKeyKindMismatch
	}
	if wireU16(frame[5:7]) != 1 || wireU16(frame[7:9]) != 1 || wireU16(frame[9:11]) != 1 {
		return nil, ErrUnsupportedVersion
	}
	if frame[11] != 0 {
		return nil, ErrInvalidEncoding
	}
	return frame[asekHeaderSize:], nil
}

type wireReader struct {
	rest    []byte
	invalid bool
}

func (r *wireReader) take(count int) []byte {
	if r.invalid || count < 0 || count > len(r.rest) {
		r.invalid = true
		return nil
	}
	value := r.rest[:count]
	r.rest = r.rest[count:]
	return value
}

func (r *wireReader) octet() byte {
	value := r.take(1)
	if value == nil {
		return 0
	}
	return value[0]
}

func (r *wireReader) u16() uint16 {
	value := r.take(2)
	if value == nil {
		return 0
	}
	return wireU16(value)
}

func (r *wireReader) u64() uint64 {
	var value uint64
	for _, octet := range r.take(8) {
		value = value<<8 | uint64(octet)
	}
	return value
}

func (r *wireReader) id() string {
	count := int(r.octet())
	value := string(r.take(count))
	if !validCanonicalID(value) {
		r.invalid = true
	}
	return value
}

func (r wireReader) finished() bool {
	return !r.invalid && len(r.rest) == 0
}

// DecodePhysicalScopeKey accepts exactly one canonical ASEK V1 Scope frame.
func DecodePhysicalScopeKey(frame []byte) (PhysicalScopeKey, error) {
	body, err := asekBody(frame, physicalScopeFrame)
	if err != nil {
		return PhysicalScopeKey{}, err
	}
	reader := wireReader{rest: body}
	key := PhysicalScopeKey{RealmID: reader.id(), ConflictDomainID: reader.id()}
	count := int(reader.octet())
	if count < 1 || count > 16 {
		return PhysicalScopeKey{}, ErrInvalidEncoding
	}
	key.Path = make([]string, count)
	for i := range key.Path {
		key.Path[i] = reader.id()
	}
	if !reader.finished() {
		return PhysicalScopeKey{}, ErrInvalidEncoding
	}
	canonical, err := key.Encode()
	if err != nil || !bytes.Equal(canonical, frame) {
		return PhysicalScopeKey{}, ErrInvalidEncoding
	}
	return key, nil
}

// DecodeEffectQueryKey accepts exactly one canonical ASEK V1 Query frame.
func DecodeEffectQueryKey(frame []byte) (EffectQueryKey, error) {
	body, err := asekBody(frame, effectQueryFrame)
	if err != nil {
		return EffectQueryKey{}, err
	}
	reader := wireReader{rest: body}
	size := int(reader.u16())
	scope, err := DecodePhysicalScopeKey(reader.take(size))
	if err == ErrUnsupportedVersion {
		return EffectQueryKey{}, err
	}
	if err != nil {
		return EffectQueryKey{}, ErrInvalidEncoding
	}
	key := EffectQueryKey{
		Scope: scope, OwnerNamespace: reader.id(), OriginalOwnerID: reader.id(),
		OperationNamespace: reader.id(), OriginalOperationID: reader.id(),
		OriginalAttemptID: reader.id(), OriginalResourceID: reader.id(),
		EffectClass: EffectClass(reader.octet()), VerbID: reader.id(),
		Kind: OccurrenceKind(reader.octet()), SlotID: reader.id(),
	}
	presence := reader.octet()
	if presence == 1 {
		key.OriginalAcquisitionID = reader.id()
	}
	if presence > 1 || (presence == 1) != (key.Kind == OccurrenceCleanup) || !reader.finished() {
		return EffectQueryKey{}, ErrInvalidEncoding
	}
	canonical, err := key.Encode()
	if err != nil || !bytes.Equal(canonical, frame) {
		return EffectQueryKey{}, ErrInvalidEncoding
	}
	return key, nil
}

// Equal compares two validated Scope keys.
func (key PhysicalScopeKey) Equal(other PhysicalScopeKey) bool {
	return key.Valid() && other.Valid() && key.RealmID == other.RealmID &&
		key.ConflictDomainID == other.ConflictDomainID && slices.Equal(key.Path, other.Path)
}

// Equal compares two validated Query keys in their entirety.
func (key EffectQueryKey) Equal(other EffectQueryKey) bool {
	return key.Valid() && other.Valid() && key.Scope.Equal(other.Scope) && key.ids() == other.ids() &&
		key.EffectClass == other.EffectClass && key.VerbID == other.VerbID && key.Kind == other.Kind &&
		key.SlotID == other.SlotID && key.OriginalAcquisitionID == other.OriginalAcquisitionID
}

// SameOriginalOperation compares the realm-qualified original operation projection.
func SameOriginalOperation(left, right EffectQueryKey) bool {
	return left.Valid() && right.Valid() && left.Scope.RealmID == right.Scope.RealmID &&
		left.OwnerNamespace == right.OwnerNamespace && left.OriginalOwnerID == right.OriginalOwnerID &&
		left.OperationNamespace == right.OperationNamespace && left.OriginalOperationID == right.OriginalOperationID
}

func validateASEKFrame(frame []byte) error {
	if _, err := asekBody(frame, 0); err != nil {
		return err
	}
	if frame[4] == physicalScopeFrame {
		_, err := DecodePhysicalScopeKey(frame)
		return err
	}
	_, err := DecodeEffectQueryKey(frame)
	return err
}

// CompareASEKFrames orders fully validated frames of the same key kind by unsigned bytes.
func CompareASEKFrames(left, right []byte) (int, error) {
	if err := validateASEKFrame(left); err != nil {
		return 0, err
	}
	if err := validateASEKFrame(right); err != nil {
		return 0, err
	}
	if left[4] != right[4] {
		return 0, ErrKeyKindMismatch
	}
	return bytes.Compare(left, right), nil
}

// PhysicalRelation is the conclusiveness of a Scope pair's overlap evidence.
type PhysicalRelation string

const (
	RelationUnknown  PhysicalRelation = "UNKNOWN"
	RelationOverlap  PhysicalRelation = "OVERLAP"
	RelationDisjoint PhysicalRelation = "DISJOINT"
)

// ScopeSide binds a Scope key to the supplied current view of a physical resource.
type ScopeSide struct {
	Key          PhysicalScopeKey
	Holder       string
	Incarnation  string
	GateRevision uint64
}

// ScopeCatalogCut identifies the supplied current authoritative catalog cut.
type ScopeCatalogCut struct {
	Authority string
	RealmID   string
	Lineage   string
	CutID     string
	Revision  uint64
}

// ScopeProof is a supplied proof of the physical relation at an exact catalog cut.
// Qualified records external verification of this proof with its original pair, not a check performed here.
type ScopeProof struct {
	Left, Right  ScopeSide
	Cut          ScopeCatalogCut
	Ref          string
	Qualified    bool
	BothComplete bool
	Relation     PhysicalRelation
}

// ScopeOverlapResult keeps proof conflicts separate from confirmed physical overlap.
type ScopeOverlapResult struct {
	Relation     PhysicalRelation
	Conflict     bool
	EvidenceRefs []string
}

func matchingScopeSide(left, right ScopeSide) bool {
	return left.Key.Equal(right.Key) && left.Holder != "" && left.Holder == right.Holder &&
		left.Incarnation != "" && left.Incarnation == right.Incarnation &&
		left.GateRevision != 0 && left.GateRevision == right.GateRevision
}

func (cut ScopeCatalogCut) valid() bool {
	return cut.Authority != "" && cut.RealmID != "" && cut.Lineage != "" && cut.CutID != "" && cut.Revision != 0
}

func structurallyOverlapping(left, right PhysicalScopeKey) bool {
	if left.RealmID != right.RealmID || left.ConflictDomainID != right.ConflictDomainID {
		return false
	}
	length := min(len(left.Path), len(right.Path))
	return slices.Equal(left.Path[:length], right.Path[:length])
}

// CompareScopeOverlap keeps canonical tree overlap even when current supplied proofs conflict.
// Without that structural proof, disjointness requires complete, qualified evidence for both exact sides.
func CompareScopeOverlap(left, right ScopeSide, current ScopeCatalogCut, proofs ...ScopeProof) ScopeOverlapResult {
	result := ScopeOverlapResult{Relation: RelationUnknown}
	if !left.Key.Valid() || !right.Key.Valid() {
		return result
	}
	structural := structurallyOverlapping(left.Key, right.Key)
	var positiveOverlap, positiveDisjoint bool
	if current.valid() {
		for _, proof := range proofs {
			if !proof.Qualified || proof.Cut != current || proof.Ref == "" {
				continue
			}
			sameOrder := matchingScopeSide(left, proof.Left) && matchingScopeSide(right, proof.Right)
			reverseOrder := matchingScopeSide(left, proof.Right) && matchingScopeSide(right, proof.Left)
			if !sameOrder && !reverseOrder {
				continue
			}
			switch {
			case proof.Relation == RelationOverlap:
				positiveOverlap = true
			case proof.Relation == RelationDisjoint && proof.BothComplete:
				positiveDisjoint = true
			default:
				continue
			}
			result.EvidenceRefs = append(result.EvidenceRefs, proof.Ref)
		}
	}
	slices.Sort(result.EvidenceRefs)
	result.EvidenceRefs = slices.Compact(result.EvidenceRefs)
	result.Conflict = (structural || positiveOverlap) && positiveDisjoint
	switch {
	case structural, positiveOverlap && !result.Conflict:
		result.Relation = RelationOverlap
	case positiveDisjoint && !result.Conflict:
		result.Relation = RelationDisjoint
	}
	return result
}

// PayloadFieldKind selects exactly one ASPL V1 field representation.
type PayloadFieldKind uint8

const (
	PayloadID PayloadFieldKind = iota + 1
	PayloadU64
	PayloadBoolean
	PayloadOctets
)

// PayloadField describes one immutable profile field in wire order.
// For ID and Octets, zero Min and Max select the full format bounds.
// For U64, the bounds always describe the exact allowed numeric interval.
type PayloadField struct {
	Name     string
	Kind     PayloadFieldKind
	Optional bool
	Min, Max uint64
}

// PayloadProfile is the caller's expected verified descriptor, independent of the presented frame.
type PayloadProfile struct {
	ID               string
	Encoding, Schema uint16
	EffectClass      EffectClass
	VerbID           string
	Kind             OccurrenceKind
	Fields           []PayloadField
}

// PayloadValue holds a field in profile order. Present distinguishes omission from an explicit value.
type PayloadValue struct {
	Present bool
	ID      string
	U64     uint64
	Boolean bool
	Octets  []byte
}

func (field PayloadField) bounds() (uint64, uint64, bool) {
	switch field.Kind {
	case PayloadID, PayloadOctets:
		var limit uint64 = 64
		if field.Kind == PayloadOctets {
			limit = 1024
		}
		if field.Min == 0 && field.Max == 0 {
			return 1, limit, true
		}
		return field.Min, field.Max, field.Min > 0 && field.Min <= field.Max && field.Max <= limit
	case PayloadU64:
		return field.Min, field.Max, field.Min <= field.Max
	case PayloadBoolean:
		return 0, 1, field.Min == 0 && field.Max == 0
	default:
		return 0, 0, false
	}
}

func (profile PayloadProfile) validate() error {
	if profile.Encoding != 1 || profile.Schema != 1 {
		return ErrPayloadVersionUnsupported
	}
	if !validCanonicalID(profile.ID) || !validCanonicalID(profile.VerbID) ||
		profile.EffectClass < EffectControlState || profile.EffectClass > EffectRestoreControl ||
		profile.Kind < OccurrenceOrdinary || profile.Kind > OccurrenceCleanup ||
		len(profile.Fields) < 1 || len(profile.Fields) > 32 {
		return ErrPayloadProfileUnsupported
	}
	names := make(map[string]bool, len(profile.Fields))
	for _, field := range profile.Fields {
		if _, _, ok := field.bounds(); !ok || !validCanonicalID(field.Name) || names[field.Name] {
			return ErrPayloadProfileUnsupported
		}
		names[field.Name] = true
	}
	return nil
}

// ValidFor checks that the descriptor applies to the query's immutable effect profile.
func (profile PayloadProfile) ValidFor(query EffectQueryKey) bool {
	return profile.validate() == nil && query.Valid() &&
		profile.EffectClass == query.EffectClass && profile.VerbID == query.VerbID && profile.Kind == query.Kind
}

func payloadValueInBounds(value uint64, field PayloadField) bool {
	minimum, maximum, ok := field.bounds()
	return ok && value >= minimum && value <= maximum
}

func (value PayloadValue) valid(field PayloadField) bool {
	if !value.Present {
		return field.Optional && value.ID == "" && value.U64 == 0 && !value.Boolean && value.Octets == nil
	}
	switch field.Kind {
	case PayloadID:
		return validCanonicalID(value.ID) && payloadValueInBounds(uint64(len(value.ID)), field) &&
			value.U64 == 0 && !value.Boolean && value.Octets == nil
	case PayloadU64:
		return payloadValueInBounds(value.U64, field) && value.ID == "" && !value.Boolean && value.Octets == nil
	case PayloadBoolean:
		return value.ID == "" && value.U64 == 0 && value.Octets == nil
	case PayloadOctets:
		return payloadValueInBounds(uint64(len(value.Octets)), field) && value.ID == "" && value.U64 == 0 && !value.Boolean
	default:
		return false
	}
}

func appendPayloadField(body []byte, field PayloadField, value PayloadValue) []byte {
	switch field.Kind {
	case PayloadID:
		return appendWireID(body, value.ID)
	case PayloadU64:
		for shift := 56; shift >= 0; shift -= 8 {
			body = append(body, byte(value.U64>>shift))
		}
		return body
	case PayloadBoolean:
		if value.Boolean {
			return append(body, 1)
		}
		return append(body, 0)
	case PayloadOctets:
		body = appendWireU16(body, uint16(len(value.Octets)))
		return append(body, value.Octets...)
	default:
		return body
	}
}

// EncodePayload encodes fresh canonical ASPL V1 bytes under the supplied profile.
func EncodePayload(profile PayloadProfile, values []PayloadValue) ([]byte, error) {
	if err := profile.validate(); err != nil {
		return nil, err
	}
	if len(values) != len(profile.Fields) {
		return nil, ErrPayloadNoncanonical
	}
	body := appendWireID(nil, profile.ID)
	for i, field := range profile.Fields {
		value := values[i]
		if !value.valid(field) {
			return nil, ErrPayloadNoncanonical
		}
		if field.Optional {
			if !value.Present {
				body = append(body, 0)
				continue
			}
			body = append(body, 1)
		}
		body = appendPayloadField(body, field, value)
	}
	if len(body) > maxFrameBody {
		return nil, ErrPayloadNoncanonical
	}
	header := []byte{'A', 'S', 'P', 'L', 0, 1, 0, 1, 0}
	header = appendWireU16(header, uint16(len(body)))
	return append(header, body...), nil
}

func payloadBody(frame []byte) ([]byte, error) {
	if len(frame) < asplHeaderSize || len(frame) > asplHeaderSize+maxFrameBody ||
		string(frame[:4]) != "ASPL" || int(wireU16(frame[9:11])) != len(frame)-asplHeaderSize {
		return nil, ErrPayloadNoncanonical
	}
	if wireU16(frame[4:6]) != 1 || wireU16(frame[6:8]) != 1 {
		return nil, ErrPayloadVersionUnsupported
	}
	if frame[8] != 0 {
		return nil, ErrPayloadNoncanonical
	}
	return frame[asplHeaderSize:], nil
}

func readPayloadField(reader *wireReader, field PayloadField) PayloadValue {
	value := PayloadValue{Present: true}
	switch field.Kind {
	case PayloadID:
		value.ID = reader.id()
	case PayloadU64:
		value.U64 = reader.u64()
	case PayloadBoolean:
		bit := reader.octet()
		if bit > 1 {
			reader.invalid = true
		}
		value.Boolean = bit == 1
	case PayloadOctets:
		count := int(reader.u16())
		data := reader.take(count)
		if payloadValueInBounds(uint64(count), field) && !reader.invalid {
			value.Octets = bytes.Clone(data)
		} else {
			reader.invalid = true
		}
	}
	return value
}

// DecodePayload accepts exactly one ASPL V1 frame matching the independent expected profile.
func DecodePayload(profile PayloadProfile, frame []byte) ([]PayloadValue, error) {
	body, err := payloadBody(frame)
	if err != nil {
		return nil, err
	}
	if err := profile.validate(); err != nil {
		return nil, err
	}
	reader := wireReader{rest: body}
	profileID := reader.id()
	if reader.invalid {
		return nil, ErrPayloadNoncanonical
	}
	if profileID != profile.ID {
		return nil, ErrPayloadProfileUnsupported
	}
	values := make([]PayloadValue, len(profile.Fields))
	for i, field := range profile.Fields {
		if field.Optional {
			tag := reader.octet()
			switch tag {
			case 0:
				continue
			case 1:
			default:
				return nil, ErrPayloadNoncanonical
			}
		}
		value := readPayloadField(&reader, field)
		if !value.valid(field) || reader.invalid {
			return nil, ErrPayloadNoncanonical
		}
		values[i] = value
	}
	if !reader.finished() {
		return nil, ErrPayloadNoncanonical
	}
	canonical, err := EncodePayload(profile, values)
	if err != nil || !bytes.Equal(canonical, frame) {
		return nil, ErrPayloadNoncanonical
	}
	return values, nil
}

// PayloadAttachment describes externally verified consistency between a supplied frame and its commitment.
type PayloadAttachment uint8

const (
	PayloadAttachmentUnchecked PayloadAttachment = iota
	PayloadAttachmentMatched
	PayloadAttachmentMismatched
)

// PayloadComparisonDomain identifies the independently verified original ledger
// and lineage from which a payload binding was read.
type PayloadComparisonDomain struct {
	Authority, Ledger, Lineage string
}

func (domain PayloadComparisonDomain) valid() bool {
	return validCanonicalID(domain.Authority) && validCanonicalID(domain.Ledger) &&
		validCanonicalID(domain.Lineage)
}

// PayloadDomainBridge is supplied proof that this exact qualified payload
// evidence can be compared in another ledger/lineage domain.
type PayloadDomainBridge struct {
	EvidenceRef, ProfileID, ProofRef string
	Query                            EffectQueryKey
	Encoding, Schema                 uint16
	From, To                         PayloadComparisonDomain
	Qualified                        bool
}

// PayloadEvidence represents supplied validation of one immutable query binding.
// Qualified covers provenance, original issuance and durable readback. A claim
// with both bytes and digest requires the separately verified attachment result.
// Domain describes original readback comparability, independently of the
// CommitmentDomain used to compare independently verified digest claims.
type PayloadEvidence struct {
	Ref              string
	Query            EffectQueryKey
	ProfileID        string
	Encoding, Schema uint16
	Domain           PayloadComparisonDomain
	Bridge           *PayloadDomainBridge
	CommitmentDomain string
	Qualified        bool
	CanonicalBytes   []byte
	Digest           *[32]byte
	Attachment       PayloadAttachment
}

func (evidence PayloadEvidence) bridgeTarget() (PayloadComparisonDomain, bool) {
	bridge := evidence.Bridge
	if bridge == nil || !bridge.Qualified || !validCanonicalID(bridge.ProofRef) ||
		!bridge.From.valid() || !bridge.To.valid() || bridge.From != evidence.Domain ||
		bridge.EvidenceRef != evidence.Ref || !bridge.Query.Equal(evidence.Query) ||
		bridge.ProfileID != evidence.ProfileID || bridge.Encoding != evidence.Encoding || bridge.Schema != evidence.Schema {
		return PayloadComparisonDomain{}, false
	}
	return bridge.To, true
}

func payloadDomainsComparable(left, right PayloadEvidence) bool {
	if !left.Domain.valid() || !right.Domain.valid() {
		return false
	}
	if left.Domain == right.Domain {
		return true
	}
	leftTarget, hasLeft := left.bridgeTarget()
	rightTarget, hasRight := right.bridgeTarget()
	return hasLeft && leftTarget == right.Domain || hasRight && rightTarget == left.Domain ||
		hasLeft && hasRight && leftTarget == rightTarget
}

// PayloadOutcome states the result of comparing the original query and its payload.
type PayloadOutcome string

const (
	PayloadSame     PayloadOutcome = "SAME_ORIGINAL_OPERATION"
	PayloadDistinct PayloadOutcome = "DISTINCT_OPERATION"
	PayloadConflict PayloadOutcome = "CONFLICT"
	PayloadUnknown  PayloadOutcome = "UNKNOWN"
	PayloadInvalid  PayloadOutcome = "INVALID"
)

// PayloadExact describes the comparison of complete canonical bytes.
type PayloadExact string

const (
	PayloadExactEqual     PayloadExact = "EQUAL"
	PayloadExactDifferent PayloadExact = "DIFFERENT"
	PayloadExactUnknown   PayloadExact = "UNKNOWN"
)

// PayloadCommitment describes an independently supplied commitment comparison.
type PayloadCommitment string

const (
	PayloadCommitmentMatch    PayloadCommitment = "VERIFIED_MATCH"
	PayloadCommitmentConflict PayloadCommitment = "VERIFIED_CONFLICT"
	PayloadCommitmentUnknown  PayloadCommitment = "UNVERIFIED"
	PayloadCommitmentRejected PayloadCommitment = "REJECTED"
)

// PayloadComparison maintains exact bytes and commitment comparison as separate facts.
type PayloadComparison struct {
	Outcome      PayloadOutcome
	Exact        PayloadExact
	Commitment   PayloadCommitment
	Reason       IdentityError // Diagnostic for rejected or incomplete input; Exact and Commitment show established differences.
	EvidenceRefs []string
}

type qualifiedPayload struct {
	claim  bool
	exact  []byte
	reason IdentityError
}

func qualifyPayload(query EffectQueryKey, profile PayloadProfile, evidence PayloadEvidence) qualifiedPayload {
	if !evidence.Qualified || evidence.Ref == "" || !query.Equal(evidence.Query) || !evidence.Domain.valid() {
		return qualifiedPayload{reason: ErrPayloadEvidenceIncomplete}
	}
	if evidence.Attachment == PayloadAttachmentMismatched || evidence.Attachment > PayloadAttachmentMismatched ||
		(evidence.CanonicalBytes != nil && evidence.Digest != nil && evidence.Attachment != PayloadAttachmentMatched) ||
		(evidence.Attachment == PayloadAttachmentMatched && (evidence.CanonicalBytes == nil || evidence.Digest == nil)) {
		return qualifiedPayload{reason: ErrPayloadEvidenceRejected}
	}
	if evidence.Encoding != 1 || evidence.Schema != 1 {
		return qualifiedPayload{reason: ErrPayloadVersionUnsupported}
	}
	if !validCanonicalID(evidence.ProfileID) {
		return qualifiedPayload{reason: ErrPayloadProfileUnsupported}
	}

	claim := evidence.Digest != nil && evidence.CommitmentDomain != ""
	if evidence.CanonicalBytes == nil {
		return qualifiedPayload{claim: claim, reason: ErrPayloadEvidenceIncomplete}
	}

	// Even a separately qualified commitment must not be used if its claimed
	// profile contradicts the identity in the attached frame.
	body, err := payloadBody(evidence.CanonicalBytes)
	if err != nil {
		return qualifiedPayload{reason: err.(IdentityError)}
	}
	reader := wireReader{rest: body}
	id := reader.id()
	if reader.invalid {
		return qualifiedPayload{reason: ErrPayloadNoncanonical}
	}
	if id != evidence.ProfileID {
		return qualifiedPayload{reason: ErrPayloadEvidenceRejected}
	}
	if id != profile.ID {
		return qualifiedPayload{claim: claim, reason: ErrPayloadProfileUnsupported}
	}
	if _, err := DecodePayload(profile, evidence.CanonicalBytes); err != nil {
		return qualifiedPayload{reason: err.(IdentityError)}
	}
	return qualifiedPayload{claim: claim, exact: evidence.CanonicalBytes}
}

func payloadComparisonReason(left, right IdentityError) IdentityError {
	for _, reason := range []IdentityError{ErrPayloadEvidenceRejected, ErrPayloadVersionUnsupported, ErrPayloadNoncanonical,
		ErrPayloadProfileUnsupported, ErrPayloadEvidenceIncomplete} {
		if left == reason || right == reason {
			return reason
		}
	}
	return ""
}

// CompareQueryPayload validates both original keys first. Commitment equality
// never stands in for exact canonical payload equality.
func CompareQueryPayload(left, right EffectQueryKey, profile PayloadProfile, leftEvidence, rightEvidence PayloadEvidence) PayloadComparison {
	result := PayloadComparison{Outcome: PayloadUnknown, Exact: PayloadExactUnknown, Commitment: PayloadCommitmentUnknown}
	if !left.Valid() || !right.Valid() {
		result.Outcome, result.Reason = PayloadInvalid, ErrInvalidEncoding
		return result
	}
	if !left.Equal(right) {
		result.Outcome = PayloadDistinct
		return result
	}
	if err := profile.validate(); err != nil {
		result.Reason = err.(IdentityError)
		return result
	}
	if !profile.ValidFor(left) {
		result.Reason = ErrPayloadProfileUnsupported
		return result
	}

	a := qualifyPayload(left, profile, leftEvidence)
	b := qualifyPayload(right, profile, rightEvidence)
	result.Reason = payloadComparisonReason(a.reason, b.reason)
	if a.reason == ErrPayloadEvidenceRejected || b.reason == ErrPayloadEvidenceRejected {
		result.Commitment = PayloadCommitmentRejected
	}
	if !payloadDomainsComparable(leftEvidence, rightEvidence) {
		if result.Reason == "" {
			result.Reason = ErrPayloadEvidenceIncomplete
		}
		return result
	}
	if a.claim && b.claim {
		sameDigestDomain := leftEvidence.CommitmentDomain == rightEvidence.CommitmentDomain
		switch {
		case leftEvidence.ProfileID != rightEvidence.ProfileID,
			sameDigestDomain && *leftEvidence.Digest != *rightEvidence.Digest:
			result.Commitment = PayloadCommitmentConflict
		case sameDigestDomain:
			result.Commitment = PayloadCommitmentMatch
		}
	}
	if a.exact != nil && b.exact != nil {
		result.Exact = PayloadExactDifferent
		if bytes.Equal(a.exact, b.exact) {
			result.Exact = PayloadExactEqual
		}
	}
	switch {
	case result.Commitment == PayloadCommitmentConflict || result.Exact == PayloadExactDifferent:
		result.Outcome = PayloadConflict
		result.EvidenceRefs = []string{leftEvidence.Ref, rightEvidence.Ref}
		slices.Sort(result.EvidenceRefs)
	case result.Exact == PayloadExactEqual:
		result.Outcome = PayloadSame
	}
	return result
}
