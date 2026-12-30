package ledger

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// FuzzLineRoundTrip writes any event Record takes as a line and reads it back.
// The line is one line, and no longer than base64 makes it: a file of marks is
// kept in one whole.
func FuzzLineRoundTrip(f *testing.F) {
	f.Add(uint64(1), "mark", "id", "writer", "s", []byte(`{"mark":{"id":"m1"}}`))
	f.Add(uint64(1<<63), "k", "", "", "", []byte{0xc3, 0x28, '\n', '"', '\\'})
	f.Add(uint64(42), "marks-replaced", "<&>", "\u2028", ",\"h\":\"", []byte(`,"h":"0123456789abcdef"}`))
	f.Add(uint64(3), "marks-replaced", "", "", "", bytes.Repeat([]byte(`\"`), 1000))
	f.Fuzz(func(t *testing.T, seq uint64, kind, id, machine, process string, content []byte) {
		given := Event{Seq: seq, Time: time.UnixMilli(1795164060000), Kind: kind, ID: id, Machine: machine, Process: process, Mark: "m", Content: content}
		if seq == 0 || given.check() != nil {
			return
		}
		line := encode(&given)
		if longest := 200 + 6*len(kind+id+machine+process) + base64.StdEncoding.EncodedLen(len(content)); bytes.IndexByte(line, '\n') >= 0 || len(line) > longest {
			t.Fatalf("encode(%+v) is %d bytes, want one line of at most %d: %q", given, len(line), longest, line)
		}
		got, v := decode(line)
		if diff := cmp.Diff(given, got, cmpopts.IgnoreUnexported(Event{}), cmpopts.EquateEmpty()); v != whole || diff != "" {
			t.Fatalf("the line read back is %v and differs (-given +got):\n%s", v, diff)
		}
	})
}
