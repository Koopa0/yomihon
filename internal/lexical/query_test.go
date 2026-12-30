package lexical

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParse(t *testing.T) {
	t.Parallel()
	filter := func(key, value string) []Filter { return []Filter{{Key: key, Value: value}} }
	for input, want := range map[string]Query{
		"   \t ":               {},
		"Kafka 100%":           {tokens: []string{"kafka", "100%"}},
		"深度 type:Lesson 工作":    {tokens: []string{"深度", "工作"}, filters: filter("type", "lesson")},
		"type:a type:b":        {filters: []Filter{{Key: "type", Value: "a"}, {Key: "type", Value: "b"}}},
		"type:\u304b\u3099":    {filters: filter("type", "\u304c")},
		"folder:Writing/":      {filters: filter("folder", "Writing")},
		"type:A:b":             {filters: filter("type", "a:b")},
		"foo:bar foo:x Type:y": {tokens: []string{"foo:bar", "foo:x", "type:y"}},
		"draft:TRUE draft:yes": {tokens: []string{"draft:yes"}, filters: filter("draft", "true")},
		"draft:false":          {filters: filter("draft", "false")},
		"a -b OR -b or -":      {tokens: []string{"a", "-b", "or", "-b", "or", "-"}},
		`"OR" 「-flag」`:         {tokens: []string{"or", "-flag"}},
		`"Semantic Retrieval"`: {tokens: []string{"semantic retrieval"}},
		"「深度 工作」 『深度 工作』":      {tokens: []string{"深度 工作", "深度 工作"}},
		`"semantic retrieval`:  {tokens: []string{"semantic", "retrieval"}},
		"“semantic retrieval”": {tokens: []string{"semantic retrieval"}},
		`"`:                    {tokens: []string{`"`}},
		`"" " "`:               {},
		`don"t 読本」`:            {tokens: []string{`don"t`, "読本」"}},
		`cause="lease epoch"`:  {tokens: []string{`cause="lease`, `epoch"`}},
		`"type:lesson"`:        {tokens: []string{"type:lesson"}},
		"「深度 工作」的時候":           {tokens: []string{"深度", "工作」的時候"}},
		"「甲」乙 丙」":              {tokens: []string{"甲」乙 丙"}},
		`type:"FP lang" "a b"`: {tokens: []string{"a b"}, filters: filter("type", "fp lang")},
		`folder:"My Notes/"`:   {filters: filter("folder", "My Notes")},
		`"type":x`:             {tokens: []string{`type":x`}},
	} {
		if diff := cmp.Diff(&want, Parse(input), cmp.AllowUnexported(Query{})); diff != "" {
			t.Errorf("Parse(%q) mismatch (-want +got):\n%s", input, diff)
		}
	}
}
