package machinemarks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/koopa0/yomihon/internal/mark/sealedline"
)

// values is one mark by its id, the value that counts first, as the program in
// read-marks.jq says it and as Yomihon does.
type values map[string][]Mark

// jqReads runs read-marks.jq over the machine files in dir. It skips the test
// when jq is not installed, unless YOMIHON_REQUIRE_JQ is set, which a CI job
// that is meant to have it sets.
func jqReads(t *testing.T, dir string) values {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		if os.Getenv("YOMIHON_REQUIRE_JQ") != "" {
			t.Fatalf("jq is required and is not installed: %v", err)
		}
		t.Skip("jq is not installed")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "jq", append([]string{"-c", "-n", "-R", "-f", "read-marks.jq"}, files...)...) // #nosec G204 -- jq, with the test's own program and files
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err = cmd.Run(); err != nil {
		t.Fatalf("jq: %v\n%s", err, stderr.String())
	}
	got := values{}
	for _, line := range sealedline.Lines(out.Bytes()) {
		var e struct {
			ID       string `json:"id"`
			Mark     Mark   `json:"mark"`
			Conflict []Mark `json:"conflict"`
		}
		if err = json.Unmarshal(line, &e); err != nil {
			t.Fatalf("jq said %q: %v", line, err)
		}
		got[e.ID] = append([]Mark{e.Mark}, e.Conflict...)
	}
	return got
}

// TestMachineFilesReadTheSameWithoutYomihon draws files of lines at random, with
// what git leaves in a file between them, and reads them with Yomihon and with
// read-marks.jq, which says the rule of what counts a second time.
func TestMachineFilesReadTheSameWithoutYomihon(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(7, 11)) // #nosec G404 -- a test's own sequence
	machines := []string{"11111111", "22222222", "33333333"}
	processes := []string{"", "aaaaaaaa", "bbbbbbbb"}
	pick := func(from []string) string { return from[rng.IntN(len(from))] }
	for round := range 60 {
		d := newClone(t, "D")
		files := map[string][]byte{}
		for range 2 + rng.IntN(20) {
			l := markLine{
				Fmt: lineFormat, M: pick(machines), S: pick(processes), Rev: 1 + rng.Uint64N(6), T: int64(rng.IntN(5)),
				Mark: thought(1+rng.IntN(3), fmt.Sprintf("body %d", rng.IntN(100))), Seen: Seen{},
			}
			l.Mark.Deleted = rng.IntN(4) == 0
			l.Mark.At = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			for range rng.IntN(5) {
				l.Seen[pick(machines)+"/"+pick(processes)] = rng.Uint64N(7)
			}
			raw, err := l.encode()
			if err != nil {
				t.Fatal(err)
			}
			beside := []string{"", string(raw), "<<<<<<< HEAD", "not json", `{"fmt":2,"m":"11111111","rev":1,"mark":{"id":"` + mid(77) + `"}}`}
			file := pick(machines)
			files[file] = fmt.Appendf(files[file], "%s\n%s\n", raw, pick(beside))
		}
		for id, data := range files {
			d.receive(id, data)
		}
		want, got := jqReads(t, d.marksDir()), values{}
		for _, e := range d.view().Entries(open) {
			for i := range e.Values {
				got[e.Mark().ID] = append(got[e.Mark().ID], e.Values[i].Mark)
			}
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("round %d: jq (-) and Yomihon (+) disagree:\n%s", round, diff)
		}
	}
}
