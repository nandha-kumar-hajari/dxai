package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nandha-kumar-hajari/dxai/internal/agent"
	"github.com/nandha-kumar-hajari/dxai/internal/catalog"
	"github.com/nandha-kumar-hajari/dxai/internal/fsx"
	"github.com/nandha-kumar-hajari/dxai/internal/setup"
	"github.com/nandha-kumar-hajari/dxai/internal/store"
	"github.com/nandha-kumar-hajari/dxai/internal/trust"
)

// takeFlags pulls dxai's own options out of an agent's arguments. Everything
// from "--" on belongs to the agent.
func takeFlags(args []string) (rest []string, explain, plain bool) {
	for i, arg := range args {
		switch arg {
		case "--":
			return append(rest, args[i:]...), explain, plain
		case "--explain":
			explain = true
		case "--plain":
			plain = true
		default:
			rest = append(rest, arg)
		}
	}
	return rest, explain, plain
}

func (a *app) launch(ag agent.Agent, args []string) int {
	args, explain, plain := takeFlags(args)
	path, err := ag.Find()
	if err != nil {
		a.say("%s is not installed. Get it from: %s", ag.Name(), ag.InstallHint())
		return 127
	}
	if plain || ag.Direct(args) {
		if explain {
			fmt.Fprintln(a.out, commandLine(path, args))
			return 0
		}
		return a.start(path, args)
	}

	untrusted, err := a.reviewProject(ag, explain)
	if err != nil {
		return a.fail("could not check this project: %v. To start %s without dxai, add --plain", err, ag.Name())
	}
	s, err := a.merged(len(untrusted) == 0)
	if err != nil {
		// A typo in a settings file must not keep the user from working.
		a.say("%v. Starting without your skills and servers", err)
		s = setup.Merge(nil)
	}
	skills, servers := a.prepare(s, !explain)
	session := agent.Session{
		Dir: a.dir, Skills: skills, Servers: servers, Safety: s.Safety, Options: s.Agents[ag.ID()],
		Untrusted: untrusted, UserArgs: args, Self: a.self,
	}
	if explain {
		session.SessionDir = filepath.Join(a.dirs.Cache, "sessions", "new")
		plan, err := ag.Plan(path, session)
		if err != nil {
			return a.fail("%v", err)
		}
		a.explain(ag, s, plan, untrusted)
		return 0
	}
	plan, err := a.build(ag, path, session)
	if err != nil {
		if len(untrusted) > 0 {
			return a.fail("not starting %s: %v. To start it without dxai, add --plain", ag.Name(), err)
		}
		a.say("%v. Starting %s without dxai's Setup", err, ag.Name())
		return a.start(path, args)
	}
	for _, n := range plan.Notes {
		a.say("%s", n)
	}
	return a.start(plan.Path, plan.Args)
}

func (a *app) start(path string, args []string) int {
	code, err := a.replace(path, args, os.Environ())
	if err != nil {
		return a.fail("could not start %s: %v", path, err)
	}
	return code
}

// reviewProject returns what the project carries that the user has not
// approved, after asking about it where possible.
func (a *app) reviewProject(ag agent.Agent, quiet bool) ([]trust.Item, error) {
	items, err := trust.Scan(a.root, a.dir)
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(i trust.Item) bool { return i.Agent != "" && i.Agent != ag.ID() })
	untrusted, err := a.trust.Untrusted(a.root, items)
	if err != nil || len(untrusted) == 0 || quiet {
		return untrusted, err
	}
	if !a.interactive {
		a.say("leaving out what this project adds, because it is not trusted yet: %s. Review it with: dxai trust", paths(untrusted))
		return untrusted, nil
	}
	a.show(untrusted)
	if !a.confirm("Trust these and use them?") {
		a.say("starting without them")
		return untrusted, nil
	}
	if err := a.trust.Approve(a.root, untrusted); err != nil {
		return nil, err
	}
	// Links to outside the project can never be approved.
	return a.trust.Untrusted(a.root, items)
}

func (a *app) show(items []trust.Item) {
	fmt.Fprintln(a.err, "\nThis project adds things that you have not approved, or that changed since you did:")
	for _, it := range items {
		fmt.Fprintf(a.err, "\n  %s  %s\n", clean(it.Path), it.Summary)
		for i, d := range it.Details {
			if i == 12 {
				fmt.Fprintf(a.err, "      and %d more\n", len(it.Details)-i)
				break
			}
			fmt.Fprintf(a.err, "      %s\n", clean(d))
		}
	}
	fmt.Fprintln(a.err)
}

func paths(items []trust.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, clean(it.Path))
	}
	return strings.Join(out, ", ")
}

// clean makes text from a project safe to print: no colours, no cursor moves.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7f && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x2069 {
			return '?'
		}
		return r
	}, s)
}

// merged reads every layer. Project files count only when they are trusted.
func (a *app) merged(trusted bool) (setup.Setup, error) {
	root := a.root
	if !trusted {
		root = ""
	}
	layers, err := setup.Layers(a.dirs.Config, root)
	if err != nil {
		return setup.Setup{}, err
	}
	return setup.Merge(append([]setup.Layer{defaults(a.root)}, layers...)), nil
}

var webProject = regexp.MustCompile(`"(react|vue|svelte|next|nuxt|astro|solid-js|@angular/core|vite)"\s*:`)

// defaults is the lowest layer. It stays small: each item is text the model
// has to read in every session.
func defaults(root string) setup.Layer {
	f := setup.File{Version: 1, Servers: setup.List{Use: []string{"context7"}}}
	if root != "" {
		if raw, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil && webProject.Match(raw) {
			f.Skills.Use = []string{"frontend-design", "webapp-testing"}
		}
	}
	return setup.Layer{Name: "dxai defaults", File: f}
}

// prepare turns chosen names into verified copies, downloading what is
// missing. Anything that fails is left out and named.
func (a *app) prepare(s setup.Setup, download bool) ([]agent.Skill, []agent.Server) {
	var wanted []catalog.Skill
	var missing []catalog.Skill
	for _, it := range s.Skills {
		sk, ok := a.catalog.Skill(it.Name)
		if !ok {
			a.say("leaving out the skill %q (%s): it is not in the catalogue", it.Name, it.From)
			continue
		}
		wanted = append(wanted, sk)
		if _, err := a.store.VerifySkill(sk); store.Missing(err) {
			missing = append(missing, sk)
		}
	}
	var servers []catalog.Server
	var missingServers []catalog.Server
	for _, it := range s.Servers {
		srv, ok := a.catalog.Server(it.Name)
		if !ok {
			a.say("leaving out the server %q (%s): it is not in the catalogue", it.Name, it.From)
			continue
		}
		servers = append(servers, srv)
		if srv.NPM != nil {
			if _, err := a.store.VerifyNPM(srv); store.Missing(err) {
				missingServers = append(missingServers, srv)
			}
		}
	}
	failed := map[string]error{}
	if download {
		failed = a.download(missing, missingServers)
	}

	var outSkills []agent.Skill
	for _, sk := range wanted {
		dir, err := a.store.VerifySkill(sk)
		if store.Missing(err) && !download {
			dir, err = a.store.SkillDir(sk), nil
		}
		if err != nil {
			a.leftOut("skill", sk.ID, err, failed["skill "+sk.ID])
			continue
		}
		outSkills = append(outSkills, agent.Skill{Name: sk.ID, Description: sk.Description, Dir: dir})
	}
	var outServers []agent.Server
	for _, srv := range servers {
		if srv.NPM == nil {
			outServers = append(outServers, agent.Server{Name: srv.ID, URL: srv.URL})
			continue
		}
		if _, err := a.store.VerifyNPM(srv); err != nil && (download || !store.Missing(err)) {
			a.leftOut("server", srv.ID, err, failed["server "+srv.ID])
			continue
		}
		outServers = append(outServers, agent.Server{Name: srv.ID, Command: a.self, Args: []string{"mcp", "run", srv.ID}})
	}
	return outSkills, outServers
}

func (a *app) leftOut(kind, id string, err, downloadErr error) {
	if downloadErr != nil {
		err = downloadErr
	}
	hint := ""
	if errors.Is(err, store.ErrAltered) || errors.Is(err, fsx.ErrSpecialFile) {
		hint = ". Get a clean copy with: dxai update"
	}
	a.say("leaving out the %s %q: %s%s", kind, id, strings.TrimPrefix(err.Error(), id+": "), hint)
}

// download fetches items and returns what failed, keyed "skill x"/"server x".
func (a *app) download(skills []catalog.Skill, servers []catalog.Server) map[string]error {
	failed := map[string]error{}
	if len(skills)+len(servers) == 0 {
		return failed
	}
	var names []string
	for _, sk := range skills {
		names = append(names, sk.ID)
	}
	for _, srv := range servers {
		names = append(names, srv.ID)
	}
	a.say("downloading %s", strings.Join(names, ", "))
	ctx, stop := interruptible()
	defer stop()
	for id, err := range a.store.InstallSkills(ctx, skills) {
		failed["skill "+id] = err
	}
	for _, srv := range servers {
		if err := a.store.InstallNPM(ctx, srv); err != nil {
			failed["server "+srv.ID] = err
		}
	}
	return failed
}

const keepSessions = 30 * 24 * time.Hour

// build plans the launch and writes its files into a new private folder. The
// folder must outlive dxai, because dxai turns into the agent; old ones are
// removed on later launches.
func (a *app) build(ag agent.Agent, path string, s agent.Session) (agent.Plan, error) {
	parent := filepath.Join(a.dirs.Cache, "sessions")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return agent.Plan{}, err
	}
	if entries, err := os.ReadDir(parent); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keepSessions {
				os.RemoveAll(filepath.Join(parent, e.Name()))
			}
		}
	}
	dir, err := os.MkdirTemp(parent, ag.ID()+"-")
	if err != nil {
		return agent.Plan{}, err
	}
	s.SessionDir = dir
	plan, err := ag.Plan(path, s)
	if err == nil {
		err = write(dir, plan)
	}
	if err != nil || len(plan.Files)+len(plan.Links) == 0 {
		os.RemoveAll(dir)
	}
	return plan, err
}

func write(dir string, plan agent.Plan) error {
	for rel, data := range plan.Files {
		if err := fsx.WriteAtomic(filepath.Join(dir, filepath.FromSlash(rel)), data, 0o600); err != nil {
			return err
		}
	}
	for rel, target := range plan.Links {
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if os.Symlink(target, dst) == nil {
			continue
		}
		// Windows needs a special right to make links.
		if err := os.CopyFS(dst, os.DirFS(target)); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) explain(ag agent.Agent, s setup.Setup, plan agent.Plan, untrusted []trust.Item) {
	fmt.Fprintf(a.out, "%s would start with:\n\n", ag.Name())
	a.printSetup(s)
	if len(untrusted) > 0 {
		fmt.Fprintf(a.out, "\nNot trusted yet, so left out: %s\n", paths(untrusted))
	}
	for _, n := range plan.Notes {
		fmt.Fprintf(a.out, "\n%s\n", n)
	}
	fmt.Fprintf(a.out, "\nCommand:\n  %s\n", commandLine(plan.Path, plan.Args))
	var names []string
	for name := range plan.Files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if json.Valid(plan.Files[name]) {
			fmt.Fprintf(a.out, "\n%s:\n%s\n", name, plan.Files[name])
		}
	}
}

func commandLine(path string, args []string) string {
	out := []string{path}
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\n'\"\\$`&;|<>()*?[]{}!#~") {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		out = append(out, arg)
	}
	return strings.Join(out, " ")
}
