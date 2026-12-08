package domain

type Verdict string

const (
	VerdictOK Verdict = "OK"
	VerdictRE Verdict = "RE"
	VerdictTL Verdict = "TL"
)

type Result struct {
	Verdict  Verdict `json:"verdict"`
	Stage    string  `json:"stage,omitempty"`
	Reason   string  `json:"reason,omitempty"`
	Message  string  `json:"message,omitempty"`
	Revision string  `json:"revision,omitempty"`
	Score    *int    `json:"score,omitempty"`
	MaxScore *int    `json:"max_score,omitempty"`
}
