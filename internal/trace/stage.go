package trace

// A Stage is one kind of hop in the journey of a fibre batch. The set is fixed
// so the form can never submit a stage the engine does not know, and every
// option in the UI carries an explicit value.
type Stage string

const (
	StageFiberSource Stage = "fiber-source" // where the fibre is grown and extracted
	StageStripping   Stage = "stripping"    // hand-stripping / decortication of the leaf
	StageKnotting    Stage = "knotting"     // knotting fibres end to end (the pina way of joining)
	StageSpinning    Stage = "spinning"     // spinning fibre into yarn
	StageWeaving     Stage = "weaving"      // weaving or knitting into cloth
	StageFinishing   Stage = "finishing"    // washing, dyeing, calendering, finishing
	StageOther       Stage = "other"        // anything else the maker wants on the record
)

// stageInfo carries the label and order of a stage.
type stageInfo struct {
	Label string
	Order int
}

var stages = map[Stage]stageInfo{
	StageFiberSource: {"Fibre source", 1},
	StageStripping:   {"Stripping / extraction", 2},
	StageKnotting:    {"Knotting", 3},
	StageSpinning:    {"Spinning", 4},
	StageWeaving:     {"Weaving / knitting", 5},
	StageFinishing:   {"Finishing", 6},
	StageOther:       {"Other", 7},
}

// StageOrder is the stages in the order they usually happen, for the form.
var StageOrder = []Stage{
	StageFiberSource, StageStripping, StageKnotting,
	StageSpinning, StageWeaving, StageFinishing, StageOther,
}

// KnownStage reports whether s is a stage this tool records.
func KnownStage(s Stage) bool {
	_, ok := stages[s]
	return ok
}

// StageLabel is the human name of a stage, or the raw code if it is unknown.
func StageLabel(s Stage) string {
	if info, ok := stages[s]; ok {
		return info.Label
	}
	return string(s)
}

func stageRank(s Stage) int {
	if info, ok := stages[s]; ok {
		return info.Order
	}
	return 99
}

// An Anchor is one of the four place-facts the legal definition of a Philippine
// tropical fabric turns on under RA 9242: where the fibre was produced, spun or
// knotted, woven or knitted, and finished. The tool records these as separate
// facts and never prints a pass mark or a fibre-content percentage: whether a
// batch qualifies is a determination for the buyer and the authority against the
// current implementing rules, which this tool has not verified.
type Anchor struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Stages whose presence satisfies this anchor.
	Stages []Stage `json:"-"`
}

// RA9242Anchors are the four legally-named steps, in order.
var RA9242Anchors = []Anchor{
	{Key: "produced", Label: "Fibre produced", Stages: []Stage{StageFiberSource, StageStripping}},
	{Key: "spun", Label: "Spun or knotted", Stages: []Stage{StageSpinning, StageKnotting}},
	{Key: "woven", Label: "Woven or knitted", Stages: []Stage{StageWeaving}},
	{Key: "finished", Label: "Finished", Stages: []Stage{StageFinishing}},
}
