package trace

import (
	"fmt"
	"sort"
	"strings"
)

// HopView is one custody step as shown to a reader. A superseded hop still
// appears, marked, because the record is append-only and a reader is entitled
// to see what was corrected and why.
type HopView struct {
	Seq          int      `json:"seq"`
	Kind         Kind     `json:"kind"`
	Stage        Stage    `json:"stage"`
	StageLabel   string   `json:"stageLabel"`
	Place        Place    `json:"place"`
	PlaceText    string   `json:"placeText"`
	Actor        string   `json:"actor"`
	ActorRole    string   `json:"actorRole"`
	EventDate    Date     `json:"eventDate"`
	QtyIn        Quantity `json:"qtyIn"`
	QtyOut       Quantity `json:"qtyOut"`
	Notes        string   `json:"notes"`
	RecordedAt   string   `json:"recordedAt"`
	Superseded   bool     `json:"superseded"`
	SupersededBy int      `json:"supersededBy,omitempty"`
	Corrects     int      `json:"corrects,omitempty"`
	Reason       string   `json:"reason,omitempty"`
}

// AnchorView is one of the four RA 9242 place-facts, with the fact recorded (or
// not). It is never a pass mark: Satisfied means only that this tool has a
// recorded place in the Philippines for the step, not that the batch qualifies.
type AnchorView struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	Satisfied     bool   `json:"satisfied"`
	PlaceText     string `json:"placeText"`
	InPhilippines bool   `json:"inPhilippines"`
	Note          string `json:"note"`
}

// ReconFlag is one finding from the quantity reconciliation.
type ReconFlag struct {
	Level   string `json:"level"` // "warn" for a suspicious gain, "info" otherwise
	Message string `json:"message"`
}

// BatchView is the whole provenance of one batch, derived by replaying the log.
type BatchView struct {
	ID            string       `json:"id"`
	FiberType     string       `json:"fiberType"`
	Title         string       `json:"title"`
	Opened        string       `json:"opened"`
	Sealed        bool         `json:"sealed"`
	Hops          []HopView    `json:"hops"`    // effective hops, in the physical order they happened
	History       []HopView    `json:"history"` // every hop and correction, in the order recorded
	Anchors       []AnchorView `json:"anchors"`
	Complete      bool         `json:"complete"`
	Missing       []string     `json:"missing"`
	Recon         []ReconFlag  `json:"recon"`
	LookAlikes    []string     `json:"lookAlikes"`
	ChainIntact   bool         `json:"chainIntact"`
	IntegrityNote string       `json:"integrityNote"`
	Entries       int          `json:"entries"`
}

// BatchSummary is a one-line entry in the batch list.
type BatchSummary struct {
	ID        string `json:"id"`
	FiberType string `json:"fiberType"`
	Title     string `json:"title"`
	Sealed    bool   `json:"sealed"`
	Hops      int    `json:"hops"`
	Complete  bool   `json:"complete"`
}

// Batches lists every opened batch, worst-provenance consideration aside, in the
// order they were opened.
func (r *Register) Batches() []BatchSummary {
	var out []BatchSummary
	for _, e := range r.Log {
		if e.Kind != KindOpen {
			continue
		}
		v := r.Batch(e.BatchID)
		out = append(out, BatchSummary{
			ID: v.ID, FiberType: v.FiberType, Title: v.Title,
			Sealed: v.Sealed, Hops: len(v.Hops), Complete: v.Complete,
		})
	}
	return out
}

// supersededSet is the set of seqs that some correction replaces. It depends
// only on the set of entries, not the order they were recorded in, so a
// correction recorded late gives the same derived view as one recorded in
// order.
func (r *Register) supersededSet(key string) map[int]int {
	out := map[int]int{} // superseded seq -> the correction's seq
	for _, e := range r.Log {
		if e.Kind == KindCorrect && batchKey(e.BatchID) == key {
			out[e.Supersedes] = e.Seq
		}
	}
	return out
}

// Batch derives the full provenance of one batch.
func (r *Register) Batch(batchID string) BatchView {
	key := batchKey(batchID)
	open, exists := r.openBatches()[key]
	view := BatchView{ID: strings.TrimSpace(batchID), Hops: []HopView{}, History: []HopView{},
		Anchors: []AnchorView{}, Missing: []string{}, Recon: []ReconFlag{}, LookAlikes: []string{}}
	if !exists {
		view.IntegrityNote = "no such batch"
		return view
	}
	view.ID = open.BatchID
	view.FiberType = open.FiberType
	view.Title = open.Title
	view.Opened = open.RecordedAt
	view.Sealed = r.sealed(key)

	superBy := r.supersededSet(key)
	var lastSeq int
	for _, e := range r.Log {
		if batchKey(e.BatchID) != key {
			continue
		}
		if e.Seq > lastSeq {
			lastSeq = e.Seq
		}
		if e.Kind != KindHop && e.Kind != KindCorrect {
			continue
		}
		view.Entries++
		hv := toHopView(e)
		if by, ok := superBy[e.Seq]; ok {
			hv.Superseded = true
			hv.SupersededBy = by
		}
		view.History = append(view.History, hv)
		if !hv.Superseded {
			view.Hops = append(view.Hops, hv)
		}
	}

	// Physical order for the effective chain: by the date it happened, then by
	// sequence to break a tie deterministically.
	sort.SliceStable(view.Hops, func(i, j int) bool {
		a, b := view.Hops[i], view.Hops[j]
		if a.EventDate != b.EventDate {
			return a.EventDate.Before(b.EventDate)
		}
		return a.Seq < b.Seq
	})

	view.Anchors, view.Complete, view.Missing = anchorsFor(view.Hops)
	view.Recon = reconcile(view.Hops)
	view.LookAlikes = lookAlikes(view.Hops)

	report := r.Verify()
	if report.OK || report.BreakAt > lastSeq {
		view.ChainIntact = true
		view.IntegrityNote = "the record for this batch verifies"
	} else {
		view.ChainIntact = false
		view.IntegrityNote = fmt.Sprintf("the log is broken at entry %d; this batch's record cannot be trusted. %s", report.BreakAt, report.Reason)
	}
	return view
}

func toHopView(e Entry) HopView {
	return HopView{
		Seq: e.Seq, Kind: e.Kind, Stage: e.Stage, StageLabel: StageLabel(e.Stage),
		Place: e.Place, PlaceText: e.Place.Text(), Actor: e.Actor, ActorRole: e.ActorRole,
		EventDate: e.EventDate, QtyIn: e.QtyIn, QtyOut: e.QtyOut, Notes: e.Notes,
		RecordedAt: e.RecordedAt, Corrects: e.Supersedes, Reason: e.Reason,
	}
}

// anchorsFor evaluates the four RA 9242 place-facts over the effective hops.
func anchorsFor(hops []HopView) ([]AnchorView, bool, []string) {
	out := make([]AnchorView, 0, len(RA9242Anchors))
	complete := true
	var missing []string
	for _, a := range RA9242Anchors {
		av := AnchorView{Key: a.Key, Label: a.Label}
		var any, placed bool
		for _, h := range hops {
			if !stageIn(h.Stage, a.Stages) {
				continue
			}
			any = true
			if h.Place.Recorded() {
				placed = true
				// Prefer a hop marked in the Philippines for the shown fact.
				if h.Place.InPhilippines {
					av.Satisfied = true
					av.PlaceText = h.PlaceText
					av.InPhilippines = true
					break
				}
				if av.PlaceText == "" {
					av.PlaceText = h.PlaceText
				}
			}
		}
		switch {
		case !any:
			av.Note = "no hop recorded for this step"
		case !placed:
			av.Note = "a hop is recorded, but its place was not given"
		case !av.Satisfied:
			av.Note = "place recorded but not marked as in the Philippines"
		default:
			av.Note = "a place in the Philippines is on the record"
		}
		if !av.Satisfied {
			complete = false
			missing = append(missing, a.Label)
		}
		out = append(out, av)
	}
	if missing == nil {
		missing = []string{}
	}
	return out, complete, missing
}

func stageIn(s Stage, set []Stage) bool {
	for _, x := range set {
		if x == s {
			return true
		}
	}
	return false
}

// reconcile walks the effective hops in physical order and reports where the
// quantities do not hold. A gain (more material leaving or entering than came
// before) is a "warn" because it means untracked material; a form change
// between dimensions is reported as "info" so it is never silently read as a
// clean reconciliation. If no quantities are recorded at all, that too is said
// plainly.
func reconcile(hops []HopView) []ReconFlag {
	var flags []ReconFlag
	anyQty := false
	for _, h := range hops {
		if h.QtyIn.Recorded() || h.QtyOut.Recorded() {
			anyQty = true
		}
		if h.QtyIn.Recorded() && h.QtyOut.Recorded() {
			switch {
			case h.QtyIn.Base != h.QtyOut.Base:
				flags = append(flags, ReconFlag{Level: "info", Message: fmt.Sprintf(
					"%s (entry %d) changed the material's form, in %s and out %s; mass is not carried across this step and was not reconciled",
					h.StageLabel, h.Seq, h.QtyIn.Display(), h.QtyOut.Display())})
			case h.QtyOut.Amount > h.QtyIn.Amount:
				flags = append(flags, ReconFlag{Level: "warn", Message: fmt.Sprintf(
					"%s (entry %d): output %s is more than the input %s — material appears to have been added, or a figure is wrong",
					h.StageLabel, h.Seq, h.QtyOut.Display(), h.QtyIn.Display())})
			}
		}
	}
	for i := 1; i < len(hops); i++ {
		prev, cur := hops[i-1], hops[i]
		prevOut, curIn := prev.QtyOut.Recorded(), cur.QtyIn.Recorded()
		if !prevOut && !curIn {
			continue // no amount on either side of this handover
		}
		if !prevOut || !curIn {
			// Only one side of the handover carries an amount, so the step
			// cannot be reconciled. Say so rather than leave it silent: an
			// unchecked step read as a clean one is exactly how untracked
			// material slips in (trap 11).
			gap := "the amount that left the earlier step was not recorded"
			if prevOut {
				gap = "the amount taken in here was not recorded"
			}
			flags = append(flags, ReconFlag{Level: "info", Message: fmt.Sprintf(
				"between %s (entry %d) and %s (entry %d) the quantities could not be reconciled: %s, so a change in amount across this step would not be caught",
				prev.StageLabel, prev.Seq, cur.StageLabel, cur.Seq, gap)})
			continue
		}
		if prev.QtyOut.Base != cur.QtyIn.Base {
			flags = append(flags, ReconFlag{Level: "info", Message: fmt.Sprintf(
				"between %s (entry %d, out %s) and %s (entry %d, in %s) the material changed form; the amounts are not comparable and were not reconciled",
				prev.StageLabel, prev.Seq, prev.QtyOut.Display(), cur.StageLabel, cur.Seq, cur.QtyIn.Display())})
			continue
		}
		if cur.QtyIn.Amount > prev.QtyOut.Amount {
			flags = append(flags, ReconFlag{Level: "warn", Message: fmt.Sprintf(
				"%s (entry %d) takes in %s, more than the %s that left %s (entry %d) — material appears to have been added",
				cur.StageLabel, cur.Seq, cur.QtyIn.Display(), prev.QtyOut.Display(), prev.StageLabel, prev.Seq)})
		} else if cur.QtyIn.Amount < prev.QtyOut.Amount {
			diff := prev.QtyOut.Amount - cur.QtyIn.Amount
			flags = append(flags, ReconFlag{Level: "info", Message: fmt.Sprintf(
				"%s (entry %d) takes in %s, %d %s less than left %s (entry %d) — a loss or waste, or an unrecorded hop in between",
				cur.StageLabel, cur.Seq, cur.QtyIn.Display(), diff, BaseLabel(prev.QtyOut.Base), prev.StageLabel, prev.Seq)})
		}
	}
	if len(hops) > 0 && !anyQty {
		flags = append(flags, ReconFlag{Level: "info", Message: "no quantities were recorded; this sheet traces places and hands, not amounts"})
	}
	if flags == nil {
		flags = []ReconFlag{}
	}
	return flags
}

// lookAlikes finds place texts or actor names that fold to the same key but are
// typed differently, so a reader is warned that two spellings may be one thing
// (or that one spelling may be hiding two).
func lookAlikes(hops []HopView) []string {
	groups := map[string]map[string]bool{}
	note := func(kind, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		fk := kind + ":" + foldKey(raw)
		if fk == kind+":" {
			return
		}
		if groups[fk] == nil {
			groups[fk] = map[string]bool{}
		}
		groups[fk][raw] = true
	}
	for _, h := range hops {
		note("place", h.PlaceText)
		note("actor", h.Actor)
	}
	var out []string
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		set := groups[k]
		if len(set) < 2 {
			continue
		}
		variants := make([]string, 0, len(set))
		for v := range set {
			variants = append(variants, v)
		}
		sort.Strings(variants)
		kind := strings.SplitN(k, ":", 2)[0]
		out = append(out, fmt.Sprintf("these %s names look like one another — check whether they are the same: %s",
			kind, strings.Join(quoteAll(variants), ", ")))
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}
