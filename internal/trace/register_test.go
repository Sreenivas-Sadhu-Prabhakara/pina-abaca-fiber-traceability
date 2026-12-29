package trace

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func at(day int) time.Time {
	return time.Date(2026, time.March, day, 9, 0, 0, 0, time.UTC)
}

func hop(batch string, s Stage, date string, inPH bool, muni string) HopReq {
	return HopReq{BatchID: batch, Stage: s, EventDate: date,
		Place: Place{Municipality: muni, InPhilippines: inPH}}
}

func mustOpen(t *testing.T, r *Register, id, fiber string) {
	t.Helper()
	if _, _, err := r.Open(OpenReq{BatchID: id, FiberType: fiber}, at(1)); err != nil {
		t.Fatalf("Open(%q): %v", id, err)
	}
}

func mustHop(t *testing.T, r *Register, req HopReq, day int) Entry {
	t.Helper()
	e, err := r.Hop(req, at(day))
	if err != nil {
		t.Fatalf("Hop(%+v): %v", req, err)
	}
	return e
}

// --- trap 1: a hand-edited file must not pass as authentic provenance ---

func TestVerifyDetectsTamper(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)
	mustHop(t, r, hop("LOT-1", StageWeaving, "2026-02-10", true, "Kalibo"), 3)

	if rep := r.Verify(); !rep.OK {
		t.Fatalf("a clean chain failed to verify: %+v", rep)
	}

	// Serialise, tamper with a stored field, reload, and expect the break named.
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), "Kalibo", "Manila", 1)
	if tampered == string(raw) {
		t.Fatal("test setup: nothing was changed")
	}
	var loaded Register
	if err := json.Unmarshal([]byte(tampered), &loaded); err != nil {
		t.Fatal(err)
	}
	loaded.Normalise()
	rep := loaded.Verify()
	if rep.OK {
		t.Fatal("Verify passed a tampered log; the hash chain is not protecting anything")
	}
	if rep.BreakAt != 2 {
		t.Errorf("Verify reported the break at entry %d, want 2 (the first hop)", rep.BreakAt)
	}
}

func TestVerifyDetectsReorder(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "abaca")
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Catanduanes"), 2)
	mustHop(t, r, hop("LOT-1", StageWeaving, "2026-02-10", true, "Catanduanes"), 3)
	// Swap two entries' positions without fixing their links.
	r.Log[1], r.Log[2] = r.Log[2], r.Log[1]
	if rep := r.Verify(); rep.OK {
		t.Fatal("Verify passed a reordered log")
	}
}

// --- trap 4 and 16: append-only corrections, order-independent replay ---

func TestCorrectionIsAppendOnlyAndVisible(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	orig := mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)

	before := len(r.Log)
	_, err := r.Correct(CorrectReq{
		HopReq:     hop("LOT-1", StageFiberSource, "2026-02-01", true, "Aklan"),
		Supersedes: orig.Seq,
		Reason:     "wrong municipality typed",
	}, at(3))
	if err != nil {
		t.Fatalf("Correct: %v", err)
	}
	if len(r.Log) != before+1 {
		t.Fatalf("a correction did not append a new entry: log went %d -> %d", before, len(r.Log))
	}
	// The original entry is untouched on disk.
	if r.Log[orig.Seq-1].Place.Municipality != "Kalibo" {
		t.Error("the original entry was mutated; corrections must be append-only")
	}
	v := r.Batch("LOT-1")
	// Effective chain shows only the correction, not the superseded original.
	if len(v.Hops) != 1 || v.Hops[0].PlaceText != "Aklan" {
		t.Fatalf("effective hop = %+v, want the corrected place Aklan", v.Hops)
	}
	// History shows both, the original marked superseded.
	var sawSuperseded bool
	for _, h := range v.History {
		if h.Seq == orig.Seq {
			sawSuperseded = h.Superseded
		}
	}
	if !sawSuperseded {
		t.Error("the superseded original is not visible/marked in the history")
	}
}

func TestCannotCorrectAnAlreadyCorrectedHop(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	orig := mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)
	if _, err := r.Correct(CorrectReq{HopReq: hop("LOT-1", StageFiberSource, "2026-02-01", true, "Aklan"), Supersedes: orig.Seq, Reason: "x"}, at(3)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Correct(CorrectReq{HopReq: hop("LOT-1", StageFiberSource, "2026-02-01", true, "Capiz"), Supersedes: orig.Seq, Reason: "y"}, at(4)); err == nil {
		t.Error("correcting an already-corrected hop was allowed; the supersede chain must stay linear")
	}
}

// Replaying must not depend on the order entries were recorded in: a hop whose
// event date is earlier but was recorded later still sorts into its physical
// place, and the derived reconciliation is the same.
func TestReplayOrderIndependent(t *testing.T) {
	// Register A: recorded in physical order.
	a := New()
	mustOpen(t, a, "LOT-1", "abaca")
	mustHop(t, a, qhop("LOT-1", StageFiberSource, "2026-02-01", "1000", "g", "900", "g"), 2)
	mustHop(t, a, qhop("LOT-1", StageStripping, "2026-02-05", "900", "g", "800", "g"), 3)

	// Register B: the same two hops recorded in the reverse order.
	b := New()
	mustOpen(t, b, "LOT-1", "abaca")
	mustHop(t, b, qhop("LOT-1", StageStripping, "2026-02-05", "900", "g", "800", "g"), 2)
	mustHop(t, b, qhop("LOT-1", StageFiberSource, "2026-02-01", "1000", "g", "900", "g"), 3)

	va, vb := a.Batch("LOT-1"), b.Batch("LOT-1")
	if len(va.Hops) != len(vb.Hops) {
		t.Fatalf("different hop counts: %d vs %d", len(va.Hops), len(vb.Hops))
	}
	for i := range va.Hops {
		if va.Hops[i].Stage != vb.Hops[i].Stage {
			t.Errorf("hop %d differs by record order: %q vs %q", i, va.Hops[i].Stage, vb.Hops[i].Stage)
		}
	}
	if len(va.Recon) != len(vb.Recon) {
		t.Errorf("reconciliation depends on record order: %v vs %v", va.Recon, vb.Recon)
	}
}

func qhop(batch string, s Stage, date, in, inU, out, outU string) HopReq {
	return HopReq{BatchID: batch, Stage: s, EventDate: date,
		Place: Place{Municipality: "Kalibo", InPhilippines: true},
		QtyIn: in, QtyInUnit: inU, QtyOut: out, QtyOutUnit: outU}
}

// --- trap 20: duplicate / look-alike batch ids ---

func TestDuplicateBatchRefused(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	if _, _, err := r.Open(OpenReq{BatchID: "lot-1", FiberType: "pina"}, at(2)); err == nil {
		t.Error("opening 'lot-1' after 'LOT-1' was allowed; a duplicate batch id (case only) must be refused")
	}
	if _, _, err := r.Open(OpenReq{BatchID: "  LOT-1 ", FiberType: "pina"}, at(2)); err == nil {
		t.Error("opening '  LOT-1 ' after 'LOT-1' was allowed; surrounding whitespace is not a different batch")
	}
}

func TestLookAlikeBatchWarns(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	_, warnings, err := r.Open(OpenReq{BatchID: "LOT1", FiberType: "pina"}, at(2))
	if err != nil {
		t.Fatalf("LOT1 should be allowed (distinct identity) but warn: %v", err)
	}
	if len(warnings) == 0 {
		t.Error("opening 'LOT1' alongside 'LOT-1' gave no look-alike warning")
	}
}
