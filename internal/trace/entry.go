package trace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// CanonVersion tags the canonical form that entry hashes are computed over.
// Every entry stores the version it was hashed under, so adding a field to the
// entry in a future build (which would be a new version) does not make every
// existing chain verify as broken. Old entries keep hashing under their own
// version.
const CanonVersion = "pina-trace-v1"

// Kind is what an entry records.
type Kind string

const (
	KindOpen    Kind = "open"    // opens a batch; carries the fibre type and title
	KindHop     Kind = "hop"     // one custody step in a batch
	KindCorrect Kind = "correct" // supersedes an earlier hop in the same batch
	KindSeal    Kind = "seal"    // marks a batch finished; no more hops expected
)

// Entry is one immutable record in the append-only log. Once written it is
// never edited or deleted. A mistake is fixed by appending a correction that
// references the entry it supersedes; both stay on the record. Every fact a hop
// is judged by — its place, its quantities, its dates — lives inside the entry
// and is covered by the entry's hash, so none of it can be rewritten later to
// make a past hop read differently.
type Entry struct {
	Seq        int    `json:"seq"`
	Kind       Kind   `json:"kind"`
	BatchID    string `json:"batchId"`
	RecordedAt string `json:"recordedAt"` // RFC3339, the moment of recording on this machine
	Version    string `json:"version"`
	PrevHash   string `json:"prevHash"`
	Hash       string `json:"hash"`

	// KindOpen
	FiberType string `json:"fiberType,omitempty"`
	Title     string `json:"title,omitempty"`

	// KindHop and KindCorrect
	Stage     Stage    `json:"stage,omitempty"`
	Place     Place    `json:"place"`
	Actor     string   `json:"actor,omitempty"`
	ActorRole string   `json:"actorRole,omitempty"`
	EventDate Date     `json:"eventDate"`
	QtyIn     Quantity `json:"qtyIn"`
	QtyOut    Quantity `json:"qtyOut"`
	Notes     string   `json:"notes,omitempty"`

	// KindCorrect
	Supersedes int    `json:"supersedes,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// canonicalBytes is the exact byte string an entry's hash is taken over. It
// lists every meaningful field in a fixed order and omits only the entry's own
// Hash. Changing any recorded fact — a place, a quantity, a date, the recording
// time, the chain link — changes these bytes and so breaks the hash, which is
// what makes a hand-edited data file detectable.
func (e Entry) canonicalBytes() []byte {
	type canon struct {
		V          string
		Seq        int
		Prev       string
		Kind       Kind
		Batch      string
		RecordedAt string
		FiberType  string
		Title      string
		Stage      Stage
		Place      Place
		Actor      string
		ActorRole  string
		EventDate  string
		QtyIn      Quantity
		QtyOut     Quantity
		Notes      string
		Supersedes int
		Reason     string
	}
	c := canon{
		V:          e.Version,
		Seq:        e.Seq,
		Prev:       e.PrevHash,
		Kind:       e.Kind,
		Batch:      e.BatchID,
		RecordedAt: e.RecordedAt,
		FiberType:  e.FiberType,
		Title:      e.Title,
		Stage:      e.Stage,
		Place:      e.Place,
		Actor:      e.Actor,
		ActorRole:  e.ActorRole,
		EventDate:  e.EventDate.String(),
		QtyIn:      e.QtyIn,
		QtyOut:     e.QtyOut,
		Notes:      e.Notes,
		Supersedes: e.Supersedes,
		Reason:     e.Reason,
	}
	// json.Marshal of a struct is deterministic (fields in declaration order),
	// which is all the canonical form needs.
	b, _ := json.Marshal(c)
	return b
}

// computeHash is the hex sha256 of the canonical bytes.
func (e Entry) computeHash() string {
	sum := sha256.Sum256(e.canonicalBytes())
	return hex.EncodeToString(sum[:])
}

// batchKey is the identity of a batch: its id trimmed, lower-cased and with
// runs of whitespace collapsed, so "LOT 1" and "lot  1" are the one batch and a
// hop is never filed against a second, look-alike batch by accident.
func batchKey(id string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(id))), " ")
}

// nowRFC3339 formats a recording time to the second in UTC.
func nowRFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
