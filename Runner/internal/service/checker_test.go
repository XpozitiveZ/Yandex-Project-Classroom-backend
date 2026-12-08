package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckerReportsProgressAndZeroScore(t *testing.T) {
	var progress [][2]int
	grade, err := readChecker(strings.NewReader(`{"event":"ready"}
{"event":"test","number":1,"total":2}
{"event":"test","number":2,"total":2}
{"event":"result","score":0,"max_score":20}
`), func() bool { return true }, func(number, total int) {
		progress = append(progress, [2]int{number, total})
	})
	if err != nil || grade != (checkGrade{Score: 0, MaxScore: 20}) {
		t.Fatalf("readChecker = %+v, %v", grade, err)
	}
	if want := [][2]int{{1, 2}, {2, 2}}; !reflect.DeepEqual(progress, want) {
		t.Fatalf("progress = %v, want %v", progress, want)
	}
}

func TestCheckerRejectsInvalidProtocol(t *testing.T) {
	const ready = "{\"event\":\"ready\"}\n"
	const test = "{\"event\":\"test\",\"number\":1,\"total\":1}\n"
	const result = "{\"event\":\"result\",\"score\":4,\"max_score\":20}\n"
	for _, tc := range []struct {
		name, output string
		started      bool
	}{
		{"premature ready", ready, false},
		{"missing result", ready + test, true},
		{"missing tests", ready + result, true},
		{"missing score", ready + test + `{"event":"result","max_score":20}`, true},
		{"over maximum", ready + test + `{"event":"result","score":21,"max_score":20}`, true},
		{"output after result", ready + test + result + result, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readChecker(strings.NewReader(tc.output), func() bool { return tc.started }, func(int, int) {})
			if err == nil {
				t.Fatal("accepted invalid protocol")
			}
		})
	}
}
