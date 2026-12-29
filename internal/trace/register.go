package trace

import (
	"fmt"
	"strings"
	"time"
)

const (
	// maxTextLen caps every free-text field so a pasted document cannot bloat
	// the log.
	maxTextLen = 500
	// maxLog caps the log. A weaving community's season is hundreds of hops,
	// not tens of thousands; the cap stops a runaway from filling the disk.
	maxLog = 20000
)

// Register is the whole append-only custody log plus one display-only header.
// Nothing in it is a mutable running total: every batch view is derived by
// replaying the log.
type Register struct {
	// Org is a display-only name printed at the top of a provenance sheet. It
	// is not covered by any entry hash and reinterprets no past entry, so it is
	// safe to change; it is a letterhead, not a fact about a batch.
	Org string  `json:"org"`
	Log []Entry `json:"log"`
}

// New starts an empty register.
func New() *Register { return &Register{Log: []Entry{}} }

// Normalise makes a freshly-decoded register safe to use.
func (r *Register) Normalise() {
	if r.Log == nil {
		r.Log = []Entry{}
	}
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxTextLen {
		s = s[:maxTextLen]
	}
	return s
}

// appendEntry stamps an entry with its sequence, version, recording time and
// the hash of the entry before it, then links it on.
func (r *Register) appendEntry(e Entry, now time.Time) Entry {
	e.Seq = len(r.Log) + 1
	e.Version = CanonVersion
	e.RecordedAt = nowRFC3339(now)
	e.PrevHash = ""
	if n := len(r.Log); n > 0 {
		e.PrevHash = r.Log[n-1].Hash
	}
	e.Hash = e.computeHash()
	r.Log = append(r.Log, e)
	return e
}

func (r *Register) full() bool { return len(r.Log) >= maxLog }

// openBatches returns the batchKey of every batch that has been opened.
func (r *Register) openBatches() map[string]Entry {
	out := map[string]Entry{}
	for _, e := range r.Log {
		if e.Kind == KindOpen {
			out[batchKey(e.BatchID)] = e
		}
	}
	return out
}

func (r *Register) sealed(key string) bool {
	for _, e := range r.Log {
		if e.Kind == KindSeal && batchKey(e.BatchID) == key {
			return true
		}
	}
	return false
}

// OpenReq opens a new batch.
type OpenReq struct {
	BatchID   string `json:"batchId"`
	FiberType string `json:"fiberType"`
	Title     string `json:"title"`
}

// Open records a new batch. It refuses a batch id that already exists (by its
// folded identity) and warns when a new id merely looks like an existing one,
// so two spellings of the same lot never split a batch in two.
func (r *Register) Open(req OpenReq, now time.Time) (Entry, []string, error) {
	if r.full() {
		return Entry{}, nil, fmt.Errorf("this log is full")
	}
	id := clip(req.BatchID)
	if id == "" {
		return Entry{}, nil, fmt.Errorf("a batch needs an identifier (a lot number, an order number, your own code)")
	}
	key := batchKey(id)
	if key == "" {
		return Entry{}, nil, fmt.Errorf("that batch identifier is only punctuation; give it a readable name")
	}
	if _, exists := r.openBatches()[key]; exists {
		return Entry{}, nil, fmt.Errorf("batch %q is already open; record hops against it rather than opening it again", id)
	}
	fiber := clip(req.FiberType)
	if fiber == "" {
		return Entry{}, nil, fmt.Errorf("say what fibre this batch is (pina, abaca, jusi, a blend, your own description)")
	}
	warnings := r.lookAlikeBatches(id, key)
	e := r.appendEntry(Entry{
		Kind:      KindOpen,
		BatchID:   id,
		FiberType: fiber,
		Title:     clip(req.Title),
	}, now)
	return e, warnings, nil
}

// lookAlikeBatches warns when a new batch id folds to the same key as an
// existing one under the looser look-alike fold (punctuation removed too).
func (r *Register) lookAlikeBatches(id, key string) []string {
	var out []string
	fold := foldKey(id)
	seen := map[string]bool{}
	for existing := range r.openBatches() {
		if existing == key {
			continue
		}
		if foldKey(existing) == fold && !seen[existing] {
			seen[existing] = true
			out = append(out, fmt.Sprintf("batch %q already exists and looks like this one; make sure they are meant to be different", existing))
		}
	}
	return out
}

// HopReq is a custody step. Quantities arrive as the amount typed and its unit,
// parsed here into exact integers.
type HopReq struct {
	BatchID    string `json:"batchId"`
	Stage      Stage  `json:"stage"`
	Place      Place  `json:"place"`
	Actor      string `json:"actor"`
	ActorRole  string `json:"actorRole"`
	EventDate  string `json:"eventDate"`
	QtyIn      string `json:"qtyIn"`
	QtyInUnit  string `json:"qtyInUnit"`
	QtyOut     string `json:"qtyOut"`
	QtyOutUnit string `json:"qtyOutUnit"`
	Notes      string `json:"notes"`
}

func (r *Register) buildHop(kind Kind, req HopReq) (Entry, error) {
	key := batchKey(req.BatchID)
	open, exists := r.openBatches()[key]
	if !exists {
		return Entry{}, fmt.Errorf("no batch %q is open; open it first", strings.TrimSpace(req.BatchID))
	}
	if !KnownStage(req.Stage) {
		return Entry{}, fmt.Errorf("%q is not a stage this tool records", req.Stage)
	}
	date, err := ParseDate(req.EventDate)
	if err != nil {
		return Entry{}, err
	}
	if date.Zero() {
		return Entry{}, fmt.Errorf("a hop needs the date it happened, so it can be placed in the order of the chain")
	}
	qtyIn, err := ParseQuantity(req.QtyIn, firstNonEmpty(req.QtyInUnit, "g"))
	if err != nil {
		return Entry{}, fmt.Errorf("quantity in: %w", err)
	}
	qtyOut, err := ParseQuantity(req.QtyOut, firstNonEmpty(req.QtyOutUnit, "g"))
	if err != nil {
		return Entry{}, fmt.Errorf("quantity out: %w", err)
	}
	place := Place{
		Barangay:      clip(req.Place.Barangay),
		Municipality:  clip(req.Place.Municipality),
		Province:      clip(req.Place.Province),
		InPhilippines: req.Place.InPhilippines,
	}
	return Entry{
		Kind:      kind,
		BatchID:   open.BatchID, // the canonical spelling the batch was opened under
		Stage:     req.Stage,
		Place:     place,
		Actor:     clip(req.Actor),
		ActorRole: clip(req.ActorRole),
		EventDate: date,
		QtyIn:     qtyIn,
		QtyOut:    qtyOut,
		Notes:     clip(req.Notes),
	}, nil
}

// Hop appends one custody step to an open, unsealed batch.
func (r *Register) Hop(req HopReq, now time.Time) (Entry, error) {
	if r.full() {
		return Entry{}, fmt.Errorf("this log is full")
	}
	e, err := r.buildHop(KindHop, req)
	if err != nil {
		return Entry{}, err
	}
	if r.sealed(batchKey(e.BatchID)) {
		return Entry{}, fmt.Errorf("batch %q is sealed; record a correction, or open a new batch, rather than adding to a finished one", e.BatchID)
	}
	return r.appendEntry(e, now), nil
}

// CorrectReq supersedes an earlier hop with corrected details.
type CorrectReq struct {
	HopReq
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
}

// Correct appends a correction that supersedes an earlier hop in the same
// batch. The original is never changed or removed; both remain on the record,
// the original visibly marked as superseded. A correction is allowed on a
// sealed batch, because a sealed batch is exactly the one a mistake must still
// be correctable on.
func (r *Register) Correct(req CorrectReq, now time.Time) (Entry, error) {
	if r.full() {
		return Entry{}, fmt.Errorf("this log is full")
	}
	reason := clip(req.Reason)
	if reason == "" {
		return Entry{}, fmt.Errorf("a correction needs a reason, so the record shows why history was amended")
	}
	target := r.findEntry(req.Supersedes)
	if target == nil {
		return Entry{}, fmt.Errorf("there is no entry %d to correct", req.Supersedes)
	}
	if target.Kind != KindHop && target.Kind != KindCorrect {
		return Entry{}, fmt.Errorf("entry %d is not a hop; only a hop can be corrected", req.Supersedes)
	}
	// Keep the supersede chain linear: correct the latest version, not one that
	// has already been corrected, so the derived view never has two effective
	// versions of one hop.
	if by := r.supersededSet(batchKey(target.BatchID))[req.Supersedes]; by != 0 {
		return Entry{}, fmt.Errorf("entry %d has already been corrected by entry %d; correct entry %d instead", req.Supersedes, by, by)
	}
	req.HopReq.BatchID = target.BatchID
	e, err := r.buildHop(KindCorrect, req.HopReq)
	if err != nil {
		return Entry{}, err
	}
	if batchKey(target.BatchID) != batchKey(e.BatchID) {
		return Entry{}, fmt.Errorf("a correction must stay in the same batch as the entry it supersedes")
	}
	e.Supersedes = req.Supersedes
	e.Reason = reason
	return r.appendEntry(e, now), nil
}

// Seal marks a batch finished, so the provenance sheet can say so and no hop is
// added to it by habit.
func (r *Register) Seal(batchID string, now time.Time) (Entry, error) {
	if r.full() {
		return Entry{}, fmt.Errorf("this log is full")
	}
	key := batchKey(batchID)
	open, exists := r.openBatches()[key]
	if !exists {
		return Entry{}, fmt.Errorf("no batch %q is open", strings.TrimSpace(batchID))
	}
	if r.sealed(key) {
		return Entry{}, fmt.Errorf("batch %q is already sealed", open.BatchID)
	}
	return r.appendEntry(Entry{Kind: KindSeal, BatchID: open.BatchID}, now), nil
}

func (r *Register) findEntry(seq int) *Entry {
	if seq < 1 || seq > len(r.Log) {
		return nil
	}
	e := r.Log[seq-1]
	if e.Seq != seq {
		// Sequence and position disagree: the log is damaged. Do not guess.
		return nil
	}
	return &e
}

// IntegrityReport is the result of re-walking the hash chain.
type IntegrityReport struct {
	OK      bool   `json:"ok"`
	Entries int    `json:"entries"`
	BreakAt int    `json:"breakAt"` // 1-based Seq of the first broken entry, 0 if none
	Reason  string `json:"reason"`
}

// Verify re-walks the chain from the start and reports the first entry whose
// sequence, chain link or content hash does not hold. A single edited field
// anywhere in the file surfaces here as a named break, never as a silent pass.
func (r *Register) Verify() IntegrityReport {
	prev := ""
	for i, e := range r.Log {
		seq := i + 1
		if e.Seq != seq {
			return IntegrityReport{Entries: len(r.Log), BreakAt: seq,
				Reason: fmt.Sprintf("entry at position %d is numbered %d; the log is out of order or has had an entry removed", seq, e.Seq)}
		}
		if e.Version != CanonVersion {
			return IntegrityReport{Entries: len(r.Log), BreakAt: seq,
				Reason: fmt.Sprintf("entry %d was written under version %q, which this build cannot verify", seq, e.Version)}
		}
		if e.PrevHash != prev {
			return IntegrityReport{Entries: len(r.Log), BreakAt: seq,
				Reason: fmt.Sprintf("entry %d does not link to the entry before it; an entry has been inserted, removed or reordered", seq)}
		}
		if e.Hash != e.computeHash() {
			return IntegrityReport{Entries: len(r.Log), BreakAt: seq,
				Reason: fmt.Sprintf("entry %d has been changed since it was written; its contents no longer match its hash", seq)}
		}
		prev = e.Hash
	}
	return IntegrityReport{OK: true, Entries: len(r.Log)}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
