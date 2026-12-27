package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/apply"
	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/dirs"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

// fake is an agent that records what it was asked to load.
type fake struct {
	got     *agent.Session
	planErr error
}

func (fake) ID() string             { return "fake" }
func (fake) Name() string           { return "Fake" }
func (fake) Find() (string, error)  { return "/bin/fake", nil }
func (fake) InstallHint() string    { return "" }
func (fake) Direct(a []string) bool { return slices.Equal(a, []string{"update"}) }
func (f fake) Plan(path string, s agent.Session) (agent.Plan, error) {
	*f.got = s
	return agent.Plan{Path: path, Args: append([]string{"SETUP"}, s.UserArgs...), Files: map[string][]byte{"a/b": []byte("x")}}, f.planErr
}

type trial struct {
	*app
	out, err *bytes.Buffer
	got      *agent.Session
	started  *[]string
}

func newTrial(t *testing.T, answer string) trial {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	x := trial{out: &bytes.Buffer{}, err: &bytes.Buffer{}, got: &agent.Session{}, started: &[]string{}}
	x.app = &app{
		in: bufio.NewReader(strings.NewReader(answer)), out: x.out, err: x.err, interactive: answer != "",
		dirs: dirs.Dirs{Config: home + "/c", Data: home + "/d", State: home + "/s", Cache: home + "/k"},
		dir:  root, root: root, self: "/dxai", catalog: c,
		store: &store.Store{Root: home + "/d", Fetch: func(context.Context, string, string) (io.ReadCloser, error) {
			return nil, errors.New("offline")
		}},
		trust: trust.Store{Path: home + "/s/trust.json"}, hooks: trust.Hooks{Path: home + "/s/hooks.json"}, applied: apply.Store{Path: home + "/s/applied.json", Backups: home + "/s/backups"}, agents: []agent.Agent{fake{got: x.got}},
		replace: func(_ string, args, _ []string) (int, error) { *x.started = args; return 7, nil },
	}
	return x
}

func (x trial) put(t *testing.T, rel, text string) {
	path := filepath.Join(x.root, rel)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func serverNames(s *agent.Session) string {
	var out []string
	for _, srv := range s.Servers {
		out = append(out, srv.Name)
	}
	return strings.Join(out, " ")
}

const projectSetup = "version = 1\n[servers]\nuse = [\"linear\"]\n"

func TestProjectSetupCountsOnlyOnceTrusted(t *testing.T) {
	for answer, want := range map[string]string{"": "context7", "n\n": "context7", "y\n": "context7 linear"} {
		x := newTrial(t, answer)
		x.put(t, "dxai.toml", projectSetup)
		if code := x.run([]string{"fake", "hi"}); code != 7 {
			t.Errorf("exit code %d, want the agent's own", code)
		}
		if got := serverNames(x.got); got != want {
			t.Errorf("answer %q: got %q, want %q", answer, got, want)
		}
	}
}

func TestOfflineStillStartsAndSaysWhatIsMissing(t *testing.T) {
	x := newTrial(t, "")
	x.put(t, "package.json", `{"dependencies":{"react":"19"}}`)
	x.run([]string{"fake"})
	if len(x.got.Skills) != 0 || !strings.Contains(x.err.String(), `"frontend-design": offline`) {
		t.Errorf("skills %v, said: %s", x.got.Skills, x.err)
	}
	if !slices.Equal(*x.started, []string{"SETUP"}) {
		t.Errorf("started %v", *x.started)
	}
}

func TestABugInDxaiOpensTheAgentUnlessTheProjectIsUntrusted(t *testing.T) {
	x := newTrial(t, "")
	x.agents = []agent.Agent{fake{got: x.got, planErr: errors.New("broken")}}
	x.run([]string{"fake", "hi"})
	if !slices.Equal(*x.started, []string{"hi"}) {
		t.Errorf("started %v", *x.started)
	}
	*x.started = nil
	x.put(t, ".mcp.json", "{}")
	x.agents = []agent.Agent{fake{got: x.got, planErr: errors.New("broken")}}
	x.put(t, "dxai.toml", projectSetup)
	if code := x.run([]string{"fake", "hi"}); code == 0 || *x.started != nil {
		t.Errorf("opened an untrusted project: %d %v", code, *x.started)
	}
}

func TestTypoInUserFileStillStarts(t *testing.T) {
	x := newTrial(t, "")
	os.MkdirAll(x.dirs.Config, 0o755)
	os.WriteFile(filepath.Join(x.dirs.Config, "dxai.toml"), []byte("version = 1\nskils = 1"), 0o600)
	x.run([]string{"fake"})
	// It may have asked for strict, so nothing lower will do.
	if x.got.Safety != "strict" || !strings.Contains(x.err.String(), "skils") {
		t.Errorf("%+v %s", x.got, x.err)
	}
}

func TestPlainExplainAndManagementCommands(t *testing.T) {
	x := newTrial(t, "")
	x.run([]string{"fake", "--plain", "a"})
	if !slices.Equal(*x.started, []string{"a"}) {
		t.Errorf("plain: %v", *x.started)
	}
	x.run([]string{"fake", "update"})
	if !slices.Equal(*x.started, []string{"update"}) {
		t.Errorf("management: %v", *x.started)
	}
	x.run([]string{"fake", "--", "--plain"})
	if !slices.Equal(*x.started, []string{"SETUP", "--", "--plain"}) {
		t.Errorf("after --: %v", *x.started)
	}
	*x.started = nil
	os.RemoveAll(x.dirs.Cache)
	x.run([]string{"fake", "--explain"})
	if _, err := os.Stat(x.dirs.Cache); *x.started != nil || err == nil {
		t.Error("explain started or wrote something")
	}
}

func TestAddAndRemove(t *testing.T) {
	x := newTrial(t, "")
	servers := func() string {
		x.run([]string{"fake"})
		return serverNames(x.got)
	}
	if code := x.run([]string{"add", "linear", "notion"}); code != 0 || servers() != "context7 linear notion" {
		t.Errorf("add: %q %s", servers(), x.err)
	}
	if code := x.run([]string{"remove", "linear", "context7"}); code != 0 || servers() != "notion" {
		t.Errorf("remove: %q %s", servers(), x.err)
	}
	if code := x.run([]string{"add", "context7"}); code != 0 || servers() != "context7 notion" {
		t.Errorf("add back: %q %s", servers(), x.err)
	}
	if code := x.run([]string{"add", "nope"}); code == 0 {
		t.Error("added something unknown")
	}
	x.run([]string{"add", "--project", "figma"})
	if got := servers(); !strings.Contains(got, "figma") {
		t.Errorf("your own project change was not trusted: %q %s", got, x.err)
	}
	if code := x.run([]string{"remove", "figma"}); code != 0 || strings.Contains(servers(), "figma") {
		t.Errorf("taking out a project item for yourself: %d %q", code, servers())
	}
	x.put(t, "dxai.toml", projectSetup)
	if code := x.run([]string{"add", "--project", "github"}); code == 0 {
		t.Error("approved a file nobody reviewed")
	}
}

func TestSharedNameAddsSkillAndServer(t *testing.T) {
	x := newTrial(t, "")
	x.run([]string{"add", "neon"})
	s, err := x.merged(true)
	if err != nil || len(s.Skills) != 1 || len(s.Servers) != 2 {
		t.Errorf("%+v %v", s, err)
	}
	x.run([]string{"remove", "neon"})
	if s, _ = x.merged(true); len(s.Skills) != 0 || len(s.Servers) != 1 {
		t.Errorf("%+v", s)
	}
}

func TestHooksNeedApprovalForEachVersion(t *testing.T) {
	x := newTrial(t, "y\n")
	p, _ := x.catalog.Plugin("hookify")
	ok := func(digest string) bool { ok, _ := x.hooks.Allowed(p.ID, digest); return ok }
	if ok(p.Digest) {
		t.Error("on before anyone was asked")
	}
	if code := x.run([]string{"allow", "hookify"}); code != 0 || !ok(p.Digest) || ok("another version") {
		t.Errorf("code %d: %s", code, x.err)
	}
	if x.run([]string{"allow", "hookify", "--stop"}); ok(p.Digest) {
		t.Error("still on")
	}
	if x.interactive = false; x.run([]string{"allow", "hookify"}) == 0 {
		t.Error("approved without a person")
	}
}

func TestApplyStopsWhenPartOfTheSetupIsMissing(t *testing.T) {
	x := newTrial(t, "")
	bin := t.TempDir()
	name := "cursor"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, name), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	home, _ := os.UserHomeDir()
	file := filepath.Join(home, ".cursor", "mcp.json")
	if code := x.run([]string{"apply", "cursor"}); code != 0 {
		t.Fatalf("%s", x.err)
	}
	before, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(before), "context7") {
		t.Fatalf("%s %v", before, err)
	}
	x.run([]string{"add", "pdf"})
	if !strings.Contains(x.out.String(), "dxai apply cursor") {
		t.Error("no reminder to apply again")
	}
	if code := x.run([]string{"apply", "cursor"}); code == 0 { // the trial is offline
		t.Error("went on without a skill")
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Errorf("%s", after)
	}
	if code := x.run([]string{"undo"}); code != 0 {
		t.Errorf("%s", x.err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the file is still there")
	}
}

func TestDocsNameEveryCommand(t *testing.T) {
	page, err := os.ReadFile("../../docs/src/content/docs/start/commands.md")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^  (dxai [a-z]+)`).FindAllStringSubmatch(help, -1)
	if len(found) < 12 {
		t.Fatalf("only %d commands in the help", len(found))
	}
	for _, m := range found {
		if m[1] != "dxai codex" && !strings.Contains(string(page), "`"+m[1]) {
			t.Errorf("commands.md does not mention %q", m[1])
		}
	}
}

func TestExplainWorksBeforeAPluginIsDownloaded(t *testing.T) {
	x := newTrial(t, "")
	x.agents = []agent.Agent{explained{fake{got: x.got}}}
	x.run([]string{"add", "hookify"})
	if code := x.run([]string{"fake", "--explain"}); code != 0 || !strings.Contains(x.out.String(), "hookify will be downloaded") {
		t.Errorf("code %d: %s%s", code, x.out, x.err)
	}
}

// explained is the fake agent with Claude's real plan.
type explained struct{ fake }

func (explained) Plan(path string, s agent.Session) (agent.Plan, error) {
	return agent.Claude{}.Plan(path, s)
}
