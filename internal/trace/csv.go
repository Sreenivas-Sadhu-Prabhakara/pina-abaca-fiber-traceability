package trace

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

var csvHeader = []string{
	"seq", "recorded_at", "kind", "batch_id", "stage",
	"barangay", "municipality", "province", "in_philippines",
	"actor", "actor_role", "event_date",
	"qty_in", "qty_in_unit", "qty_out", "qty_out_unit",
	"notes", "supersedes", "reason",
	"version", "prev_hash", "hash",
}

func entryRow(e Entry) []string {
	boolStr := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	supersedes := ""
	if e.Supersedes != 0 {
		supersedes = strconv.Itoa(e.Supersedes)
	}
	return []string{
		strconv.Itoa(e.Seq), e.RecordedAt, string(e.Kind), e.BatchID, string(e.Stage),
		e.Place.Barangay, e.Place.Municipality, e.Place.Province, boolStr(e.Place.InPhilippines),
		e.Actor, e.ActorRole, e.EventDate.String(),
		qtyAmount(e.QtyIn), e.QtyIn.Base, qtyAmount(e.QtyOut), e.QtyOut.Base,
		e.Notes, supersedes, e.Reason,
		e.Version, e.PrevHash, e.Hash,
	}
}

func qtyAmount(q Quantity) string {
	if !q.Recorded() {
		return ""
	}
	return strconv.FormatInt(q.Amount, 10)
}

// WriteRegisterCSV writes the whole append-only log, every entry including
// superseded ones and corrections, with the hashes so a reader can re-verify
// the chain independently.
func WriteRegisterCSV(w io.Writer, r *Register) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, e := range r.Log {
		if err := cw.Write(entryRow(e)); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteBatchCSV writes one batch's entries only.
func WriteBatchCSV(w io.Writer, r *Register, batchID string) error {
	key := batchKey(batchID)
	if _, ok := r.openBatches()[key]; !ok {
		return fmt.Errorf("no batch %q is open", batchID)
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, e := range r.Log {
		if batchKey(e.BatchID) != key {
			continue
		}
		if err := cw.Write(entryRow(e)); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
