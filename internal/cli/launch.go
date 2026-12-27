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
		return a.start(path, args, nil)
	}

	untrusted, err := a.reviewProject(ag, explain)
	if err != nil {
		return a.fail("could not check this project: %v. To start %s without dxai, add --plain", err, ag.Name())
	}
	s, err := a.merged(len(untrusted) == 0)
	if err != nil {
		// A typo in a settings file must not keep the user from working.
		// Which safety level it asked for is unknown, so use the highest.
		a.say("%v. Starting without your skills and servers, at the strict safety level", err)
		s = setup.Merge(nil)
		s.Safety, s.SafetyFrom = "strict", "a settings file could not be read"
	}
	skills, plugins, servers := a.prepare(s, !explain)
	session := agent.Session{
		Dir: a.dir, Skills: skills, Plugins: plugins, Servers: servers, Safety: s.Safety, Options: s.Agents[ag.ID()],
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
	a.noticeUpdate()
	plan, err := a.build(ag, path, session)
	if err != nil {
		if len(untrusted) > 0 {
			return a.fail("not starting %s: %v. To start it without dxai, add --plain", ag.Name(), err)
		}
		a.say("%v. Starting %s without dxai's Setup", err, ag.Name())
		return a.start(path, args, nil)
	}
	for _, n := range plan.Notes {
		a.say("%s", n)
	}
	return a.start(plan.Path, plan.Args, plan.Env)
}

func (a *app) start(path string, args, env []string) int {
	code, err := a.replace(path, args, withEnv(os.Environ(), env))
	if err != nil {
		return a.fail("could not start %s: %v", path, err)
	}
	return code
}

// withEnv sets variables, replacing earlier values: programs disagree about
// which one wins when a name appears twice.
func withEnv(env, add []string) []string {
	names := map[string]bool{}
	for _, kv := range add {
		name, _, _ := strings.Cut(kv, "=")
		names[name] = true
	}
	out := slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return names[name]
	})
	return append(out, add...)
}

// reviewProject returns what the project carries that the user has not
// approved, after asking about it where possible.
func (a *app) reviewProject(ag agent.Agent, quiet bool) ([]trust.Item, error) {
	items, err := trust.Scan(a.root, a.dir)
	if err != nil {
		return nil, err
	}
	items = slices.DeleteFunc(items, func(i trust.Item) bool { return !i.For(ag.ID()) })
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
func (a *app) prepare(s setup.Setup, download bool) ([]agent.Skill, []agent.Plugin, []agent.Server) {
	unknown := func(kind string, it setup.Item) {
		a.say("leaving out the %s %q (%s): it is not in the catalogue", kind, it.Name, it.From)
	}
	var folders, missing []catalog.Skill // a plugin is stored just like a skill
	var plugins []catalog.Plugin
	want := func(sk catalog.Skill) {
		folders = append(folders, sk)
		if _, err := a.store.VerifySkill(sk); store.Missing(err) {
			missing = append(missing, sk)
		}
	}
	for _, it := range s.Skills {
		if sk, ok := a.catalog.Skill(it.Name); ok {
			want(sk)
		} else {
			unknown("skill", it)
		}
	}
	var servers, missingServers []catalog.Server
	add := func(srv catalog.Server) {
		if slices.ContainsFunc(servers, func(o catalog.Server) bool { return o.ID == srv.ID || srv.URL != "" && o.URL == srv.URL }) {
			return
		}
		servers = append(servers, srv)
		if srv.NPM != nil {
			if _, err := a.store.VerifyNPM(srv); store.Missing(err) {
				missingServers = append(missingServers, srv)
			}
		}
	}
	for _, it := range s.Servers {
		if srv, ok := a.catalog.Server(it.Name); ok {
			add(srv)
		} else {
			unknown("server", it)
		}
	}
	for _, it := range s.Plugins {
		if p, ok := a.catalog.Plugin(it.Name); ok {
			want(p.Skill)
			plugins = append(plugins, p)
			for _, srv := range p.Servers {
				if !slices.ContainsFunc(s.ServersRemoved, func(n string) bool { return n == srv.ID }) {
					add(srv)
				}
			}
		} else {
			unknown("plugin", it)
		}
	}
	failed := map[string]error{}
	if download {
		failed = a.download(missing, missingServers)
	}

	dirs := map[string]string{}
	for _, sk := range folders {
		dir, err := a.store.VerifySkill(sk)
		if store.Missing(err) && !download {
			dir, err = a.store.SkillDir(sk), nil
		}
		if err != nil {
			a.leftOut("", sk.ID, err, failed["skill "+sk.ID])
			continue
		}
		dirs[sk.ID] = dir
	}
	var outSkills []agent.Skill
	for _, sk := range folders {
		if _, isPlugin := a.catalog.Plugin(sk.ID); dirs[sk.ID] != "" && !isPlugin {
			outSkills = append(outSkills, agent.Skill{Name: sk.ID, Description: sk.Description, Dir: dirs[sk.ID]})
		}
	}
	var outPlugins []agent.Plugin
	for _, p := range plugins {
		dir := dirs[p.ID]
		if dir == "" {
			continue
		}
		out := agent.Plugin{Name: p.ID, Dir: dir, Hooks: len(p.Hooks) > 0}
		if out.Hooks {
			allowed, err := a.hooks.Allowed(p.ID, p.Digest)
			if err != nil {
				a.say("%v. Leaving out all plugin hooks", err)
			}
			out.Allowed = allowed && err == nil
		}
		for _, name := range p.Skills {
			out.Skills = append(out.Skills, agent.Skill{Name: name, Description: "From the plugin " + p.ID, Dir: filepath.Join(dir, "skills", name)})
		}
		outPlugins = append(outPlugins, out)
	}
	var outServers []agent.Server
	for _, srv := range servers {
		if srv.NPM == nil {
			outServers = append(outServers, agent.Server{Name: srv.ID, URL: srv.URL})
			continue
		}
		if _, err := a.store.VerifyNPM(srv); err != nil && (download || !store.Missing(err)) {
			a.leftOut("server ", srv.ID, err, failed["server "+srv.ID])
			continue
		}
		outServers = append(outServers, agent.Server{Name: srv.ID, Command: a.self, Args: a.serverArgs(srv.ID)})
	}
	return outSkills, outPlugins, outServers
}

// serverArgs starts a local server through dxai. Agents may start servers
// without the user's environment, so a moved data folder is passed along.
func (a *app) serverArgs(id string) []string {
	args := []string{"mcp", "run", id}
	if os.Getenv("DXAI_HOME") != "" || os.Getenv("XDG_DATA_HOME") != "" {
		args = append(args, a.store.Root)
	}
	return args
}

func (a *app) leftOut(kind, id string, err, downloadErr error) {
	a.missed++
	if downloadErr != nil {
		err = downloadErr
	}
	hint := ""
	if errors.Is(err, store.ErrAltered) || errors.Is(err, fsx.ErrSpecialFile) {
		hint = ". Get a clean copy with: dxai update"
	}
	a.say("leaving out %s%q: %s%s", kind, id, strings.TrimPrefix(err.Error(), id+": "), hint)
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
	for _, n := range slices.Concat(plan.Notes, plan.Limits) {
		fmt.Fprintf(a.out, "\n%s\n", n)
	}
	fmt.Fprintf(a.out, "\nCommand:\n  %s\n", commandLine(plan.Path, plan.Args))
	if len(plan.Env) > 0 {
		fmt.Fprintf(a.out, "\nWith:\n  %s\n", strings.Join(plan.Env, "\n  "))
	}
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
