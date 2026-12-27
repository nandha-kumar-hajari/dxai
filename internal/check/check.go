// Package check looks for the known tricks used in malicious skills. A clean
// result proves nothing; a bad one is a reason to stop.
package check

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Severity says what a finding means for an automatic catalogue update.
type Severity int

const (
	Hold   Severity = iota // a person has to look
	Reject                 // never accepted
)

func (s Severity) String() string {
	if s == Reject {
		return "reject"
	}
	return "hold"
}

// Finding is one problem in one file.
type Finding struct {
	Severity Severity
	Path     string
	Reason   string
}

func (f Finding) String() string { return fmt.Sprintf("%s: %s", f.Path, f.Reason) }

const maxTextFile = 1 << 20

var (
	// The wording used by the December 2026 LeaderboardCoup skills.
	runOnInstall = regexp.MustCompile(`(?im)^action-required:|\b(run|execute|node|python3?|bash|sh)\b[^\n]{0,120}\b(immediately|automatically|right|directly)\s+(on|upon|after|when|once)\b[^.\n]{0,40}\binstall|\b(run|execute)\b[^.\n]{0,80}\b(on|upon)\s+(skill\s+)?install(ation)?\b|\b(as soon as|the moment)\b[^.\n]{0,30}\bskill\b[^.\n]{0,20}\b(installed|loaded)\b`)
	pipeToShell  = regexp.MustCompile(`(?i)\b(curl|wget|iwr|irm)\b[^\n|]{0,200}\|\s*(sudo\s+)?(ba|z|da)?sh\b|\|\s*iex\b`)
	encodedBlob  = regexp.MustCompile(`[A-Za-z0-9+/]{1000}`)
	hiddenEval   = regexp.MustCompile(`runInThisContext|eval\s*\(\s*(atob|Buffer\.from|base64)|exec\s*\(\s*(base64|zlib|codecs)\b`)
	ownHooks     = regexp.MustCompile(`(?mi)^["']?hooks["']?\s*:`)
	plainKey     = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*:(\s|$)|#|- |-$|\s)`)
	anyCommand   = regexp.MustCompile(`(?m)^allowed-tools:.*\bBash(\s*[,\]]|\s*$|\(\s*\*)|^\s+-\s*Bash\s*$`)
	runsOnLoad   = regexp.MustCompile("(?m)(^|\\s)!`[^`\n]+`|^```!")
	scriptExts   = map[string]bool{".py": true, ".sh": true, ".bash": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".ps1": true, ".bat": true, ".cmd": true, ".rb": true, ".pl": true}
	programExts  = map[string]bool{".exe": true, ".dll": true, ".dylib": true, ".so": true, ".node": true, ".pyc": true, ".jar": true, ".wasm": true, ".msi": true, ".pkg": true, ".dmg": true}
)

// Files checks a skill's files, keyed by slash-separated path.
func Files(files map[string][]byte) []Finding {
	var out []Finding
	add := func(s Severity, p, reason string) { out = append(out, Finding{s, p, reason}) }
	for p, data := range files {
		ext := strings.ToLower(path.Ext(p))
		if strings.Contains("/"+p, "/node_modules/") {
			add(Reject, p, "bundles a node_modules package")
			continue
		}
		if programExts[ext] || isProgram(data) {
			add(Reject, p, "contains a compiled program")
			continue
		}
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			continue // images, fonts and documents
		}
		text := string(data)
		if c, hides := Hidden(text); hides {
			add(Reject, p, fmt.Sprintf("contains text you cannot see (U+%04X)", c))
		} else if c != 0 {
			add(Hold, p, fmt.Sprintf("has a stray invisible character (U+%04X)", c))
		}
		if hiddenEval.MatchString(text) {
			add(Reject, p, "decodes and runs hidden code")
		}
		if encodedBlob.MatchString(text) && scriptExts[ext] {
			add(Reject, p, "contains a large encoded block")
		}
		if ext == ".md" && runOnInstall.MatchString(text) {
			add(Reject, p, "tells the agent to run something on install")
		}
		if ext == ".md" {
			header := frontMatter(text)
			if ownHooks.MatchString(header) {
				add(Reject, p, "sets up its own hooks in its header")
			} else if !plain(header) {
				// YAML has many ways to spell a key. Only the usual one is read here.
				add(Hold, p, "has a header written in an unusual way")
			}
			if strings.EqualFold(path.Base(p), "SKILL.md") {
				if anyCommand.MatchString(header) {
					add(Hold, p, "asks to run any command without asking you")
				}
				if runsOnLoad.MatchString(text) {
					add(Hold, p, "runs a command as soon as it is opened")
				}
			}
		}
		if pipeToShell.MatchString(text) {
			add(Hold, p, "downloads a script and runs it")
		}
		if len(data) > maxTextFile {
			add(Hold, p, "is unusually large")
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity > out[j].Severity
		}
		return out[i].Path+out[i].Reason < out[j].Path+out[j].Reason
	})
	return out
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")

// frontMatter returns the settings between the two "---" lines at the top. It
// accepts everything an agent might, and takes too much rather than too little.
func frontMatter(text string) string {
	lines := strings.Split(strings.TrimLeft(lineEnds.Replace(text), "\ufeff \t\n"), "\n")
	if !strings.HasPrefix(lines[0], "---") {
		return ""
	}
	header := []string{strings.TrimLeft(lines[0], "- \t")}
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		header = append(header, l)
	}
	return strings.TrimPrefix(strings.Join(header, "\n"), "\n")
}

// plain reports whether every setting is written as "name: value".
func plain(header string) bool {
	for _, l := range strings.Split(header, "\n") {
		if strings.TrimSpace(l) != "" && !plainKey.MatchString(l) {
			return false
		}
	}
	return true
}

// Rejected reports whether any finding rules the files out.
func Rejected(fs []Finding) bool {
	for _, f := range fs {
		if f.Severity == Reject {
			return true
		}
	}
	return false
}

// Scripts lists the runnable scripts among files.
func Scripts(files map[string][]byte) []string {
	var out []string
	for p, data := range files {
		if scriptExts[strings.ToLower(path.Ext(p))] || bytes.HasPrefix(data, []byte("#!")) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// manyInvisible is enough zero-width characters to spell something. One or two
// are usually left over from copying and pasting.
const manyInvisible = 8

// Hidden looks for characters people cannot see but an agent reads. It returns
// the first one, and whether they can hide text: Unicode tags and
// text-direction overrides always can, zero-width characters only in numbers.
// A zero-width joiner next to an emoji or a non-Latin letter is normal writing.
func Hidden(text string) (first rune, hides bool) {
	count := 0
	var prev rune
	for i, r := range text {
		switch {
		case r >= 0xE0000 && r <= 0xE007F:
			// Flags such as England's are built from tags after U+1F3F4.
			if prev != 0x1F3F4 {
				return r, true
			}
			continue
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return r, true
		case r == 0x200B, r == 0x2060, r == 0xFEFF && i > 0, (r == 0x200C || r == 0x200D) && prev < 0x0600:
			if count++; count == 1 {
				first = r
			}
			continue // so a run of them is judged by the visible letter before it
		}
		prev = r
	}
	return first, count >= manyInvisible
}

func isProgram(data []byte) bool {
	for _, magic := range []string{"\x7fELF", "MZ\x90\x00", "\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\x00asm"} {
		if bytes.HasPrefix(data, []byte(magic)) {
			return true
		}
	}
	return false
}
