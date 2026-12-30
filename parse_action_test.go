package jet

import (
	"strings"
	"testing"
)

func TestActionPipelineNodes(t *testing.T) {
	const source = "{{ x := \"<item>\" }}\n{{ v := x; echo(v) | upper | echo }}{{ x }}"
	set := NewSet(NewInMemLoader())
	tpl, err := set.Parse("action.jet", source)
	if err != nil {
		t.Fatal(err)
	}
	if len(tpl.Root.Nodes) != 4 {
		t.Fatalf("unexpected node count: %d", len(tpl.Root.Nodes))
	}
	assign := tpl.Root.Nodes[0].(*ActionNode)
	multi := tpl.Root.Nodes[2].(*ActionNode)
	one := tpl.Root.Nodes[3].(*ActionNode)
	if assign.Set == nil || assign.Pipe != nil ||
		multi.Set == nil || multi.Pipe == nil || len(multi.Pipe.Cmds) != 3 ||
		one.Set != nil || one.Pipe == nil || len(one.Pipe.Cmds) != 1 {
		t.Fatal("unexpected action or pipeline structure")
	}
	first := multi.Pipe.Cmds[0]
	if multi.Pos != Pos(strings.Index(source, "v :=")) || multi.Line != 2 ||
		multi.Pipe.Pos != Pos(strings.IndexByte(source, '|')) || multi.Pipe.Line != 2 ||
		first.Pos != multi.Pipe.Pos || first.Type() != NodeCommand ||
		first.CallExprNode.Pos != Pos(strings.Index(source, "echo(")) || first.CallExprNode.Line != 2 {
		t.Fatalf("unexpected source positions: %+v %+v %+v", multi.NodeBase, multi.Pipe.NodeBase, first.NodeBase)
	}

	vars := VarMap{}.Set("echo", func(s string) string { return s }).Set("upper", strings.ToUpper)
	var out strings.Builder
	if err := tpl.Execute(&out, vars, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "\n&lt;ITEM&gt;&lt;item&gt;"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func BenchmarkParseActions(b *testing.B) {
	for _, tc := range []struct{ name, source string }{
		{"Single", "<p>{{ title }}</p>"},
		{"Pipeline", "{{ echo(value) | upper | echo }}"},
		{"Assignment", "{{ x := value }}"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			set := NewSet(NewInMemLoader())
			source := strings.Repeat(tc.source, 32)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := set.Parse("actions.jet", source); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
