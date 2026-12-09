package jet

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func runtimeTemplate(t *testing.T, source string) *Template {
	t.Helper()
	l := NewInMemLoader()
	l.Set("runtime", source)
	tpl, err := NewSet(l).GetTemplate("runtime")
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

type failingRuntimeWriter struct{ err error }

func (w failingRuntimeWriter) Write(p []byte) (int, error) { return 0, w.err }

func TestRuntimeWriterFailures(t *testing.T) {
	cause := errors.New("sink failed")
	for _, source := range []string{"text", `{{ "<&" }}`, `{{ raw("<&") }}`, `{{ safeHtml("<&") }}`, `{{ json(.) }}`, `{{ try }}text{{ catch }}caught{{ end }}`} {
		t.Run(source, func(t *testing.T) {
			tpl := runtimeTemplate(t, source)
			for _, err := range []error{cause, nil} {
				want := err
				if want == nil {
					want = io.ErrShortWrite
				}
				got := tpl.Execute(failingRuntimeWriter{err}, nil, "data")
				if !errors.Is(got, want) {
					t.Fatalf("got %v, want cause %v", got, want)
				}
				// Text nodes pass the failure to node.error, which names the template.
				// They carry no line number, so the line isn't checked.
				if source == "text" && !strings.HasPrefix(got.Error(), `Jet Runtime Error ("/runtime":`) {
					t.Fatalf("got %v, want the template named", got)
				}
			}
		})
	}
}

func TestRuntimeWriterUnwrap(t *testing.T) {
	var out bytes.Buffer
	var unwrapped io.Writer
	vars := VarMap{}.SetFunc("writer", func(a Arguments) reflect.Value {
		w, ok := a.Runtime().Writer.(interface{ Unwrap() io.Writer })
		if ok {
			unwrapped = w.Unwrap()
		}
		return reflect.Value{}
	})
	if err := runtimeTemplate(t, `{{ writer() }}`).Execute(&out, vars, nil); err != nil {
		t.Fatal(err)
	}
	if unwrapped != &out {
		t.Fatalf("got %T, want the writer passed to Execute", unwrapped)
	}
}

func TestRuntimeReleasesReferences(t *testing.T) {
	for _, source := range []string{`{{ capture() }}`, `{{ capture() }}{{ missing }}`, `{{ capture() }}{{ crash() }}`} {
		t.Run(source, func(t *testing.T) {
			var retained *Runtime
			vars := VarMap{}.SetFunc("capture", func(a Arguments) reflect.Value { retained = a.Runtime(); return reflect.Value{} }).SetFunc("crash", func(a Arguments) reflect.Value { panic("fault") })
			func() {
				defer func() { recover() }()
				_ = runtimeTemplate(t, source).Execute(new(bytes.Buffer), vars, &struct{ Name string }{"caller"})
			}()
			if retained == nil {
				t.Fatal("callback not called")
			}
			if retained.Writer != nil || retained.set != nil || retained.content != nil || retained.context.IsValid() || retained.scope.parent != nil || retained.variables != nil || retained.blocks != nil || retained.includeDepth != 0 {
				t.Fatal("runtime retained caller state")
			}
		})
	}
}

func TestRuntimeTryRestoresContext(t *testing.T) {
	tpl := runtimeTemplate(t, `{{ try }}discard{{ range .Items }}{{ missing }}{{ end }}{{ catch }}{{ .Name }}{{ end }}`)
	var out bytes.Buffer
	if err := tpl.Execute(&out, nil, struct {
		Name  string
		Items []string
	}{"root", []string{"child"}}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "root" {
		t.Fatalf("got %q", out.String())
	}
}
