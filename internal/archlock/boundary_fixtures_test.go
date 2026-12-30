package archlock

import (
	"cmp"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
)

// fixture is a package written for the walk to read. A line the walk must
// refuse ends in a comment that opens with "//!" and has a part of what each
// refusal says, " | " between two; a line without one must be left alone. The
// package is type-checked against the packages the tree is, so each is a shape
// the walk cannot be talked out of by a spelling.
type fixture struct {
	// as is the import path the fixture stands in for, and file the repository
	// file it is read as.
	as, file string
	src      string
	// stubs are packages the fixture system does not build.
	stubs map[string]string
	// parsed is read for its syntax alone, since it cannot be type-checked.
	parsed bool
}

var boundaryFixtures = map[string]fixture{
	"a file changed, however it is spelt": {src: `package fixture
import (
	operating "os"
	"io/ioutil"
	"net/http"
	"golang.org/x/sys/unix"
)
type wrapper struct{ *operating.Root }
type remover interface{ Remove(string) error }
func save(name string) error { return operating.Remove(name) } //! os.Remove
func create(name string) (*operating.File, error) { return operating.OpenFile(name, 0, 0) } //! os.OpenFile
func temporary() (string, error) { return ioutil.TempDir("", "") } //! io/ioutil.TempDir
func promoted(w wrapper) error { return w.Remove("x") } //! os.Root.Remove
func answered(r remover) error { return r.Remove("x") } //! through an interface to Remove
func anyOf[T remover](x T) error { return x.Remove("y") } //! through an interface to Remove
func raw(from, to string) error { return unix.Renameat2(from, to) } //! golang.org/x/sys/unix.Renameat2
func form(r *http.Request) error { return r.ParseMultipartForm(1 << 20) } //! net/http.Request.ParseMultipartForm
func wipe(root *operating.Root) (func(string) error, func(*operating.Root, string) error) {
	return root.Remove, (*operating.Root).Remove //! os.Root.Remove | os.Root.Remove
}`,
		stubs: map[string]string{"golang.org/x/sys/unix": `package unix
func Renameat2(from, to string) error { return nil }`}},
	"a program run or loaded": {src: `package fixture
import "os/exec" //! imports os/exec
import "plugin" //! imports plugin
import "net/http/cgi" //! imports net/http/cgi, which starts a program through os/exec
var handler = &cgi.Handler{Path: "/bin/sh"}
func run() error { return exec.Command("rm", "x").Run() } //! os/exec.Command | os/exec.Cmd.Run
func load() { _, _ = plugin.Open("x.so") } //! plugin.Open`},
	"code this cannot read": {parsed: true, src: `package fixture
import _ "unsafe" //! imports unsafe
import "reflect" //! imports reflect
import _ "text/template" //! imports text/template
import _ "net/http/httputil" //! imports net/http/httputil, which opens a connection
import _ "net/smtp" //! imports net/smtp, which opens a connection
import _ "os/user" //! imports os/user, which reads the environment
func call(v any) { reflect.ValueOf(v).MethodByName("Remove").Call(nil) }
func rawsys(trap, a1 uintptr) uintptr //! rawsys has no body
//go:linkname write os.write //! go:linkname
func write(fd int, p []byte) (int, error) { return 0, nil }`},

	// What the two packages that write may do.
	"machinefile, by a path and with no Folder": {as: machineFileWriter, src: `package machinefile
import ("os"; "github.com/koopa0/yomihon/internal/mark/atomicfile")
type Folder struct{ root *os.Root }
func (f *Folder) Fill() error { return f.root.MkdirAll("marks", 0o755) }
func Plant(root *os.Root) error { return atomicfile.Replace(root, "note.md", nil, 0o600) } //! Plant changes a file, or a process, and takes no Folder
func move(from, to string) error { return os.Rename(from, to) } //! os.Rename`},
	"a file replaced from outside the two writers": {src: `package fixture
import ("os"; "github.com/koopa0/yomihon/internal/mark/atomicfile")
func plant(vault *os.Root) error { return atomicfile.Replace(vault, "note.md", nil, 0o600) } //! internal/mark/atomicfile.Replace, which replaces a file in any folder it is handed`},
	"atomicfile, in a folder it opens itself": {as: fileReplacer, src: `package atomicfile
import ("os"; "golang.org/x/sys/windows")
func Remove(dir *os.Root, name string) error { return dir.Remove(name) }
func Wipe(path, name string) error { //! Wipe changes a file, or a process, and takes no os.Root
	dir, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	return dir.Remove(name)
}
func wipe(path *uint16) error { return windows.DeleteFile(path) } //! golang.org/x/sys/windows.DeleteFile`,
		stubs: map[string]string{"golang.org/x/sys/windows": `package windows
func DeleteFile(path *uint16) error { return nil }`}},
	"confdir, with no Dir": {as: rawWriter, src: `package confdir
import ("os"; "syscall")
type Dir struct{ path string }
type held struct{ dirs []Dir }
func (d Dir) Clear() error { return wipe(d.path) }
func ClearAll(h *held) error { return wipe(h.dirs[0].path) }
func Wipe(path string) error { return wipe(path) } //! Wipe changes a file, or a process, and takes no Dir
func wipe(path string) error { return os.Remove(path) }
var Plant = os.RemoveAll //! Plant is a variable that holds what changes a file
var rename = os.Rename
func Move(from, to string) error { return rename(from, to) } //! Move changes a file, or a process, and takes no Dir
func Alive(p *os.Process) error { return p.Signal(syscall.Signal(0)) }
func Stop(p *os.Process) error { return p.Signal(syscall.Signal(9)) } //! os.Process.Signal, which is called only with signal 0`},

	// The environment, the network and standard output.
	"the environment, the network and standard output": {src: `package fixture
import ("context"; "crypto/tls"; "fmt"; "net"; "net/http"; "os"; "syscall")
func read() {
	_ = os.Getenv("YOMIHON_PORT") //! os.Getenv, which is read in main alone
	_, _ = os.UserConfigDir() //! os.UserConfigDir, which
	_, _ = os.UserHomeDir() //! os.UserHomeDir, which
	_ = os.Environ() //! os.Environ, which
	_, _ = syscall.Getenv("HOME") //! syscall.Getenv, which
}
func reach(ctx context.Context, f *os.File) {
	_, _ = http.Get("http://example.invalid") //! net/http.Get
	_, _ = net.Dial("tcp", "example.invalid:80") //! net.Dial,
	_, _ = (&net.Dialer{}).DialContext(ctx, "tcp", "example.invalid:80") //! net.Dialer, | net.Dialer.DialContext
	_, _ = tls.Dial("tcp", "example.invalid:443", nil) //! crypto/tls.Dial,
	_, _ = net.ResolveTCPAddr("tcp", "example.invalid:80") //! net.ResolveTCPAddr
	_ = (&http.Server{Addr: ":8080"}).ListenAndServe() //! net/http.Server.ListenAndServe
	_, _ = net.FileListener(f) //! net.FileListener
	_, _ = net.Listen("tcp", "127.0.0.1:0") //! net.Listen, which opens a listener
}
func say() {
	fmt.Fprintln(os.Stdout, "x") //! os.Stdout, which is standard output
	fmt.Println("y") //! fmt.Println, which is standard output
	println("z") //! println, which writes to standard error
}`},
	"main reading a variable other than the port": {file: mainFile, src: `package fixture
import "os"
func port() string { return os.Getenv("YOMIHON_PORT") }
func home() string { return os.Getenv("HOME") } //! os.Getenv, which is called only with "YOMIHON_PORT"`},

	// What leaves for an agent.
	"the gate gone round": {file: "internal/egress/sub/fixture.go", src: `package sub
import (
	"context"
	"fmt"
	"io"
	"github.com/koopa0/yomihon/internal/egress"
	"github.com/koopa0/yomihon/internal/schema"
	"github.com/koopa0/yomihon/internal/vault"
)
func withheld(p schema.PrivacyPolicy) bool { return p.EgressAllowed("x") } //! schema.PrivacyPolicy.EgressAllowed, which asks what is withheld
func dirs(p schema.PrivacyPolicy) []string { return p.WithheldDirs() } //! schema.PrivacyPolicy.WithheldDirs, which asks what is withheld
func open(ctx context.Context, r *vault.Reader, links func(string) []string) {
	_, _ = egress.Open(ctx, r, links) //! egress.Open, which is called only with judge.LinkTargets
}
func handedOn(w io.Writer, p egress.Payload) {
	out := w
	hand(out, p)
	fmt.Fprintln(w, "and a word of its own") //! w is written an egress.Payload and is used here for something else
}
func hand(out io.Writer, p egress.Payload) { _, _ = p.WriteTo(out) }
func converted(w io.Writer, p egress.Payload) {
	_, _ = p.WriteTo(io.Writer(w))
	fmt.Fprintln(w, "unsealed text") //! w is written an egress.Payload and is used here for something else
}`},
	"a command that prints what no gate sealed": {as: module + "/cmd/yomihon", file: mainFile, src: `package main
import (
	"context"
	"fmt"
	"io"
	"os"
	"github.com/koopa0/yomihon/internal/judge"
)
func main() { run(context.Background(), os.Stdout) }
func run(ctx context.Context, stdout io.Writer) { //! stdout is standard output in a command that opens a gate or runs an engine
	_, _, err := judge.RunCheck(ctx, &judge.CheckOptions{Root: "."})
	fmt.Fprintln(stdout, err)
}`},
	// The first line stands for the file, which has no line of its own.
	"a command handed standard output some other way": {as: module + "/cmd/yomihon", file: mainFile, src: `package main //! main hands it standard output by no parameter this walk follows
import (
	"context"
	"fmt"
	"io"
	"os"
	"github.com/koopa0/yomihon/internal/judge"
)
type streams struct{ out io.Writer }
func main() { run(context.Background(), &streams{out: os.Stdout}) }
func run(ctx context.Context, s *streams) {
	_, _, err := judge.RunCheck(ctx, &judge.CheckOptions{Root: "."})
	fmt.Fprintln(s.out, err)
}`},

	"the source's own words and ways": {src: `package fixture
import (
	"net/http"
	"go.yaml.in/yaml/v3"
	"github.com/koopa0/yomihon/internal/mark/confdir"
)
const sorry = "nothing here"
var at = confdir.At("/vault") //! confdir.At, which makes a configuration directory at any path
func decode(b []byte) error { var v any; return yaml.Unmarshal(b, &v) } //! go.yaml.in/yaml/v3.Unmarshal, which decodes YAML
func h(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "boom: "+r.URL.Path, http.StatusInternalServerError) //! net/http.Error, which is handed a sentence
	http.Error(w, sorry, http.StatusNotFound) //! net/http.Error, which is handed a sentence
	http.NotFound(w, r) //! net/http.NotFound, which writes the standard library's own sentence
}`},
	"reading, and names that only look like writes": {src: `package fixture
import ("errors"; "fmt"; "io"; "net"; "net/http"; "os")
type notes struct{}
func (notes) Remove(string) error { return nil }
func look(root *os.Root, name string, w io.Writer, l net.Listener, rw http.ResponseWriter, n notes, text fmt.Stringer) error {
	_, _ = os.ReadFile(name)
	_, _ = root.Open(name)
	_, _ = w.Write(nil)
	_ = l.Close()
	http.Error(rw, text.String(), http.StatusInternalServerError)
	fmt.Fprintln(os.Stderr, "x")
	if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
		return n.Remove(name)
	}
	return nil
}`},
}

func TestTheBoundaryWalkRefusesEachWayAcross(t *testing.T) {
	t.Parallel()
	all, err := worlds()
	if err != nil {
		t.Fatal(err)
	}
	w := all[fixtureTarget]
	for name, f := range boundaryFixtures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u, err := f.read(w)
			if err != nil {
				t.Fatalf("the fixture does not read: %v", err)
			}
			said := map[int][]string{}
			for _, one := range check(u, w.starters) {
				at := max(one.line, 1)
				said[at] = append(said[at], one.text)
			}
			for i, line := range strings.Split(f.src, "\n") {
				_, comment, refused := strings.Cut(line, "//! ")
				var want []string
				if refused {
					want = strings.Split(comment, " | ")
				}
				got := said[i+1]
				if len(got) != len(want) || slices.ContainsFunc(want, func(part string) bool {
					return !slices.ContainsFunc(got, func(text string) bool { return strings.Contains(text, part) })
				}) {
					t.Errorf("of the line\n\t%s\nthe walk says %q, want %q", line, got, want)
				}
			}
		})
	}

	other := &unit{path: module + "/internal/fixture", others: []string{"internal/fixture/zz_asm_amd64.s"}}
	if said := check(other, w.starters); len(said) != 1 || !strings.Contains(said[0].text, "a file that is not Go") {
		t.Errorf("of a file of assembly the walk says %v, want it refused", said)
	}
}

func (f *fixture) read(w *world) (*unit, error) {
	path := cmp.Or(f.as, module+"/internal/fixture")
	file := cmp.Or(f.file, strings.TrimPrefix(path, module+"/")+"/fixture.go")
	if f.parsed {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, f.src, parser.ParseComments)
		return &unit{path: path, fset: fset, files: []*ast.File{parsed}}, err
	}
	stubs := importer(func(path string) (*types.Package, error) {
		if src, isStub := f.stubs[path]; isStub {
			u, err := typed(path, path+".go", src, nil)
			if err != nil {
				return nil, err
			}
			return u.pkg, nil
		}
		return w.Import(path)
	})
	return typed(path, file, f.src, stubs)
}

type importer func(path string) (*types.Package, error)

func (i importer) Import(path string) (*types.Package, error) {
	if i == nil {
		return nil, errors.New("a stub imports nothing")
	}
	return i(path)
}

func typed(path, name, src string, imports importer) (*unit, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	info := &types.Info{
		Uses:  map[*ast.Ident]types.Object{},
		Defs:  map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{},
	}
	pkg, err := (&types.Config{Importer: imports}).Check(path, fset, []*ast.File{file}, info)
	if err != nil {
		return nil, err
	}
	return &unit{path: path, fset: fset, files: []*ast.File{file}, info: info, pkg: pkg}, nil
}
