package trace

import (
	"strings"
	"testing"
)

// --- trap 2, 10, 11: an incomplete chain must never read as compliant ---

func TestAnchorsIncompleteIsNotSatisfied(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	// Only a fibre source and weaving; no spinning/knotting, no finishing.
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)
	mustHop(t, r, hop("LOT-1", StageWeaving, "2026-02-10", true, "Kalibo"), 3)

	v := r.Batch("LOT-1")
	if v.Complete {
		t.Fatal("a batch missing the spun and finished steps was reported complete")
	}
	wantMissing := map[string]bool{"Spun or knotted": true, "Finished": true}
	for _, m := range v.Missing {
		delete(wantMissing, m)
	}
	if len(wantMissing) != 0 {
		t.Errorf("missing anchors not all reported; still expected %v, got %v", wantMissing, v.Missing)
	}
}

func TestAnchorNotInPhilippinesIsNotSatisfied(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "jusi")
	// A finishing step abroad: recorded, placed, but not in the Philippines.
	mustHop(t, r, hop("LOT-1", StageFinishing, "2026-02-20", false, "Hong Kong"), 2)

	v := r.Batch("LOT-1")
	for _, a := range v.Anchors {
		if a.Key == "finished" {
			if a.Satisfied {
				t.Error("a finishing step marked NOT in the Philippines was counted as satisfied")
			}
			if !strings.Contains(a.Note, "not marked as in the Philippines") {
				t.Errorf("finished anchor note = %q, want it to say the place is not in the Philippines", a.Note)
			}
		}
	}
}

func TestFullChainComplete(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)
	mustHop(t, r, hop("LOT-1", StageKnotting, "2026-02-04", true, "Kalibo"), 3)
	mustHop(t, r, hop("LOT-1", StageWeaving, "2026-02-10", true, "Kalibo"), 4)
	mustHop(t, r, hop("LOT-1", StageFinishing, "2026-02-14", true, "Kalibo"), 5)

	v := r.Batch("LOT-1")
	if !v.Complete {
		t.Errorf("a full in-Philippines chain was not reported complete; missing: %v", v.Missing)
	}
}

// --- trap 3: untracked material appearing mid-chain must warn ---

func TestReconciliationFlagsMassGain(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "abaca")
	// 1000 g in, 1200 g out of one hop: material appeared.
	mustHop(t, r, qhop("LOT-1", StageStripping, "2026-02-05", "1000", "g", "1200", "g"), 2)

	v := r.Batch("LOT-1")
	if !hasWarn(v.Recon) {
		t.Fatalf("a hop whose output exceeds its input produced no warning: %+v", v.Recon)
	}
}

func TestReconciliationFlagsGainBetweenHops(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "abaca")
	mustHop(t, r, qhop("LOT-1", StageFiberSource, "2026-02-01", "", "g", "900", "g"), 2)
	// Next hop takes in MORE than left the previous hop.
	mustHop(t, r, qhop("LOT-1", StageStripping, "2026-02-05", "1100", "g", "1000", "g"), 3)

	v := r.Batch("LOT-1")
	if !hasWarn(v.Recon) {
		t.Fatalf("taking in more than the previous hop passed on produced no warning: %+v", v.Recon)
	}
}

func TestReconciliationFormChangeIsNotSilentlyClean(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	mustHop(t, r, qhop("LOT-1", StageSpinning, "2026-02-05", "900", "g", "850", "g"), 2)
	// Weaving turns yarn (g) into cloth (cm): a form change.
	mustHop(t, r, qhop("LOT-1", StageWeaving, "2026-02-10", "850", "g", "500", "cm"), 3)

	v := r.Batch("LOT-1")
	found := false
	for _, f := range v.Recon {
		if strings.Contains(f.Message, "form") && strings.Contains(f.Message, "not reconciled") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a fibre-to-cloth form change was not reported; it must not read as a clean reconciliation: %+v", v.Recon)
	}
}

func TestNoQuantitiesIsStatedPlainly(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo"), 2)
	v := r.Batch("LOT-1")
	found := false
	for _, f := range v.Recon {
		if strings.Contains(f.Message, "no quantities") {
			found = true
		}
	}
	if !found {
		t.Error("a batch with no quantities said nothing; absence must not read as a clean reconciliation")
	}
}

// --- trap 20: two spellings of one place must be surfaced ---

func TestLookAlikePlacesWarned(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	mustHop(t, r, hop("LOT-1", StageFiberSource, "2026-02-01", true, "Kalibo, Aklan"), 2)
	mustHop(t, r, hop("LOT-1", StageWeaving, "2026-02-10", true, "kalibo aklan"), 3)

	v := r.Batch("LOT-1")
	if len(v.LookAlikes) == 0 {
		t.Error("'Kalibo, Aklan' and 'kalibo aklan' were not flagged as look-alikes")
	}
}

func hasWarn(flags []ReconFlag) bool {
	for _, f := range flags {
		if f.Level == "warn" {
			return true
		}
	}
	return false
}

// Trap 11 / partial quantities: when a handover records a quantity on only one
// side, the step cannot be reconciled. That must be stated, not left as an empty
// (and so falsely clean) reconciliation that could hide added material.
func TestPartialQuantitiesNotSilentlyClean(t *testing.T) {
	r := New()
	mustOpen(t, r, "LOT-1", "pina")
	// Each hop records only what it took in, never what it passed on. A jump
	// from 1000 g to 5000 g between the two must not read as a clean sheet.
	mustHop(t, r, qhop("LOT-1", StageFiberSource, "2026-02-01", "1000", "g", "", "g"), 2)
	mustHop(t, r, qhop("LOT-1", StageSpinning, "2026-02-05", "5000", "g", "", "g"), 3)

	v := r.Batch("LOT-1")
	if len(v.Recon) == 0 {
		t.Fatalf("a chain with one-sided quantities produced no reconciliation note; an unchecked step must be stated, not left silently clean: %+v", v.Recon)
	}
	found := false
	for _, f := range v.Recon {
		if strings.Contains(f.Message, "could not be reconciled") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a 'could not be reconciled' note for the one-sided handover, got %+v", v.Recon)
	}
}
