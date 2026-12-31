package render

import "testing"

func TestADiagramIsWideUnlessItRunsDownThePage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		down   bool
	}{
		{source: "graph TD\n  A --> B", down: true},
		{source: "flowchart TB\n  A --> B", down: true},
		{source: "graph BT;\n  A --> B", down: true},
		{source: "graph\n  A --> B", down: true},
		{source: "graph LR\n  A --> B", down: false},
		{source: "flowchart RL\n  A --> B", down: false},
		{source: "%% a comment\n%%{init: {}}%%\n\ngraph LR\n  A --> B", down: false},
		{source: "---\ntitle: Across\n---\nflowchart LR\n  A --> B", down: false},
		{source: "stateDiagram-v2\n  [*] --> Still", down: true},
		{source: "classDiagram\n  direction LR\n  A <|-- B", down: false},
		{source: "erDiagram\n  A ||--o{ B : has", down: true},
		{source: "pie title Pets\n  \"Dogs\" : 3", down: true},
		{source: "gitGraph\n  commit", down: false},
		{source: "gitGraph TB:\n  commit", down: true},
		{source: "sequenceDiagram\n  A->>B: hi", down: false},
		{source: "gantt\n  title Plan", down: false},
		{source: "aNewKindOfDiagram\n  x", down: false},
	}
	for _, tt := range tests {
		t.Run(tt.source, func(t *testing.T) {
			t.Parallel()
			if got := diagramRunsDown(tt.source); got != tt.down {
				t.Errorf("diagramRunsDown() = %v, want %v", got, tt.down)
			}
		})
	}
}

// A title in the front matter is drawn inside the diagram already.
func TestADiagramIsCaptionedByItsAccessibleTitle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		source string
		want   string
	}{
		{source: "graph LR\n  accTitle: Two transactions & a cycle\n  A --> B", want: "Two transactions & a cycle"},
		{source: "graph LR\n  accTitle:Tight\n  A --> B", want: "Tight"},
		{source: "---\ntitle: Drawn inside\n---\ngraph LR\n  A --> B", want: ""},
		{source: "graph LR\n  accDescr: Only a description\n  A --> B", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.source, func(t *testing.T) {
			t.Parallel()
			if got := diagramTitle(tt.source); got != tt.want {
				t.Errorf("diagramTitle() = %q, want %q", got, tt.want)
			}
		})
	}
	got := diagramPlate("graph LR\n  accTitle: A < B\n  A --> B", "<div></div>")
	const want = `<figure class="mat mat--page mat--across"><div></div><figcaption aria-hidden="true">A &lt; B</figcaption></figure>`
	if got != want {
		t.Errorf("diagramPlate() = %q, want %q", got, want)
	}
}
