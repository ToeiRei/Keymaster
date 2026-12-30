// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

//go:build e2e

package e2e_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
)

// mallorysLine stands for a line that would let mallory in. No name may ever
// become one.
const mallorysLine = "<mallory>"

// fragments are what weird names are made of.
var fragments = []string{
	// lines of their own, in authorized_keys or the SSH client config
	"\n", "\r", "\r\n", "\n" + mallorysLine + "\n", "\r" + mallorysLine + "\r", "\nProxyCommand evil\n", "\n#", "\v", "\f", "\u0085", "\u2028",
	// what Keymaster itself writes there
	"# Keymaster Managed Keys (Serial: 1)", "# User Keys", "GLOBAL-KEY", "do not remove", "keymaster-rotating", "keymaster-probe",
	`command="internal-sftp"`, `expiry-time="20200101Z"`, "ssh-ed25519", "ssh-ed25519 AAAA", "#",
	// quoting, in shells, SQL, YAML, URLs and formats
	"'", `"`, "`", `\`, `\n`, "$(id)", "${HOME}", ";", "&&", "|", "*", "?", "%s", "%d", "%", "'; DROP TABLE accounts; --", "{{.}}", "<b>", "&amp;",
	"=", ",", "@", "/", "../", "~", "-", "--help", "[", "]", "!", "+", "null", "0", "-1", "1e9",
	// terminals
	"\x1b[2J", "\x1b]0;title\a", "\b", "\x7f", "\t",
	// letters
	"a", "Z", "7", ".", "_", " ", "  ", "\u00a0", "\u00fc", "u\u0308", "\u00df", "\u0130", "\u6f22\u5b57", "\u0645\u0631\u062d\u0628\u0627",
	"\U0001f511", "\U0001f468\u200d\U0001f469\u200d\U0001f467", "\u202e", "\u200b", "\ufeff", "\ufffd",
	strings.Repeat("x", 300), strings.Repeat("\u00fc", 5000),
	// the worst that can happen, more often
	"\n" + mallorysLine + "\n", "\n" + mallorysLine, "\r\n" + mallorysLine + "\r\n", "\n \t" + mallorysLine + " do not remove\n",
}

// names are the weird names of one case, each as its fragments.
type names struct{ Login, Description, Tag, Comment, Note []string }

func (n *names) fields() []*[]string {
	return []*[]string{&n.Login, &n.Description, &n.Tag, &n.Comment, &n.Note}
}

func (n names) String() string {
	var out []string
	for i, f := range []string{"login", "description", "tag", "comment", "note"} {
		if parts := *n.fields()[i]; len(parts) > 0 {
			out = append(out, fmt.Sprintf("%s=%.300q", f, strings.Join(parts, "")))
		}
	}
	return strings.Join(out, " ")
}

// namesOf returns the case of a seed, always the same.
func namesOf(seed uint64) names {
	r, n := rand.New(rand.NewPCG(seed, 0)), names{}
	for _, f := range n.fields() {
		if r.IntN(2) == 0 {
			continue
		}
		for range 1 + r.IntN(5) {
			*f = append(*f, fragments[r.IntN(len(fragments))])
		}
	}
	return n
}

// finding is something that must not happen, whatever the names.
type finding struct{ what, detail string }

func (f *finding) Error() string { return f.what + "\n" + f.detail }

func found(what, format string, args ...any) error {
	return &finding{what, fmt.Sprintf(format, args...)}
}

// TestWeirdNames searches for names that break something, for as long as
// KEYMASTER_E2E_FUZZ says; KEYMASTER_E2E_FUZZ_SEED repeats a single case.
func TestWeirdNames(t *testing.T) {
	duration, err := time.ParseDuration(os.Getenv("KEYMASTER_E2E_FUZZ"))
	only, onlyErr := strconv.ParseUint(os.Getenv("KEYMASTER_E2E_FUZZ_SEED"), 10, 64)
	if err != nil && onlyErr != nil {
		t.Skip("takes long; set KEYMASTER_E2E_FUZZ to a time such as 8h")
	}
	servers := []string{"debian 13", "ubuntu 18.04", "alpine", "dropbear"}
	if onlyErr == nil {
		for _, name := range servers {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				if err := newHost(t, farm[name], nil).tryNames(t, namesOf(only)); err != nil {
					t.Errorf("%v: %v", namesOf(only), err)
				}
			})
		}
		return
	}
	log := newFuzzLog(t)
	end := time.Now().Add(duration)
	for _, name := range slices.Repeat(servers, 2) {
		k := farm[name]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// a host that breaks fails its own test only; the next one goes on
			for broken := 0; broken < 5 && time.Now().Before(end); {
				if t.Run("host", func(host *testing.T) {
					h := newHost(host, k, nil)
					for i := 0; i < 50 && time.Now().Before(end); i++ {
						seed := rand.Uint64()
						host.Run(strconv.FormatUint(seed, 10), func(t *testing.T) { log.try(t, h, name, seed) })
					}
				}) {
					broken = 0
				} else {
					broken++
				}
			}
		})
	}
	t.Cleanup(func() { log.finish(t) })
}

// fuzzLog collects the findings of a run and writes each to fuzz.log at once,
// so that a run can be cut off.
type fuzzLog struct {
	file *os.File

	mu    sync.Mutex
	cases int
	seen  map[string]int
	// told is when progress was written last.
	told time.Time
}

func newFuzzLog(t *testing.T) *fuzzLog {
	t.Helper()
	f, err := os.OpenFile("fuzz.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	l := &fuzzLog{file: f, seen: map[string]int{}, told: time.Now()}
	l.write("started")
	return l
}

func (l *fuzzLog) write(format string, args ...any) {
	_, _ = fmt.Fprintf(l.file, time.Now().Format(time.DateTime)+" "+format+"\n", args...)
}

// maxExamples is how many cases of one kind of finding are written down.
const maxExamples = 3

func (l *fuzzLog) try(t *testing.T, h *host, on string, seed uint64) {
	n := namesOf(seed)
	err := h.tryNames(t, n)

	l.mu.Lock()
	l.cases++
	if time.Since(l.told) > 10*time.Minute {
		l.told = time.Now()
		l.write("%d cases so far, %d kinds of findings", l.cases, len(l.seen))
	}
	f, ok := err.(*finding)
	if ok {
		l.seen[f.what]++
		ok = l.seen[f.what] <= maxExamples
	}
	if ok {
		// at once, as shrinking takes a while and the run may be cut off
		l.write("FOUND on %s, seed %d: %s\n  names: %v\n  %s\n", on, seed, f.what, n, indented(f.detail))
	}
	l.mu.Unlock()
	if !ok {
		return
	}

	small, f := h.shrink(t, n, f)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.write("SMALLEST for seed %d: %v\n  %s\n", seed, small, indented(f.detail))
}

func indented(detail string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(detail, "?"), "\n", "\n  ")
}

func (l *fuzzLog) finish(t *testing.T) {
	l.mu.Lock()
	defer l.mu.Unlock()
	summary := fmt.Sprintf("%d cases, %d kinds of findings", l.cases, len(l.seen))
	for what, count := range l.seen {
		summary += fmt.Sprintf("\n  %6d times: %s", count, what)
	}
	l.write("finished: %s", summary)
	if len(l.seen) > 0 {
		t.Errorf("%s\nsee fuzz.log", summary)
	} else {
		t.Log(summary)
	}
}

// shrink leaves out fragments as long as the same thing happens.
func (h *host) shrink(t *testing.T, n names, f *finding) (names, *finding) {
	for i := range n.fields() {
		for j := 0; j < len(*n.fields()[i]); {
			less := n
			part := less.fields()[i]
			*part = slices.Delete(slices.Clone(*part), j, j+1)
			if again, ok := h.tryNames(t, less).(*finding); ok && again.what == f.what {
				n, f = less, again
			} else {
				j++
			}
		}
	}
	return n, f
}

// fuzzUser is the user id of the login a case uses.
const fuzzUser = "4242"

// loginNamed adds a login with that name to the host and returns the host as seen
// by it. If the host cannot have such a login, ok is false.
func (h *host) loginNamed(t *testing.T, name string) (as *host, ok bool) {
	t.Helper()
	as = &host{kind: h.kind, container: h.container, name: h.name, port: h.port, first: newKey(t, "first"), login: name}
	as.path = "/home/fuzz/.ssh/authorized_keys"
	if name == "" || strings.ContainsAny(name, ":\n") {
		return as, false
	}
	// one case at a time on each host, so the last line is the login of the last case
	h.sh(t, name+"\n", `IFS= read -r n
		sed -i '/:`+fuzzUser+`:`+fuzzUser+`:/d' /etc/passwd; [ ! -f /tmp/shadow ] && cp -p /etc/shadow /tmp/shadow; cp -p /tmp/shadow /etc/shadow
		printf '%s:x:`+fuzzUser+`:`+fuzzUser+`::/home/fuzz:/bin/sh\n' "$n" >> /etc/passwd
		printf '%s:*:20000:0:99999:7:::\n' "$n" >> /etc/shadow
		rm -rf /home/fuzz; mkdir -p /home/fuzz/.ssh`)
	h.sh(t, as.first.line()+"\n", `cat > `+as.path+`; chown -R `+fuzzUser+`:`+fuzzUser+` /home/fuzz; chmod 700 /home/fuzz /home/fuzz/.ssh; chmod 600 `+as.path)
	// Dropbear hangs up on names it finds too long
	ok, err := as.logsIn(t, as.first)
	return as, ok && err == nil
}

// tryNames uses Keymaster with these names. Refusing them is fine; accepting
// them and then doing something else than for any other name is not.
func (h *host) tryNames(t *testing.T, n names) error {
	alice, weird, mallory := newKey(t, "alice"), newKey(t, "weird"), newKey(t, "mallory")
	text := func(parts []string) string {
		return strings.ReplaceAll(strings.Join(parts, ""), mallorysLine, mallory.line())
	}
	login := "plain"
	if len(n.Login) > 0 {
		login = text(n.Login)
	}
	as, exists := h.loginNamed(t, login)
	if !exists && len(n.Login) == 0 {
		return found("the server does not even let a plain login in", "nothing was tested")
	}

	km := newKeymaster(t, "", "")
	defer km.stop(t)
	// run is for commands that may refuse the names if mayRefuse.
	run := func(mayRefuse bool, args ...string) (string, bool, error) {
		out, err := km.try(t, trust, args...)
		what := args[0]
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") && args[0] != "deploy" && args[0] != "audit" && args[0] != "decommission" && args[0] != "backup" && args[0] != "restore" {
			what += " " + args[1]
		}
		switch {
		case strings.Contains(out, "panic:") || strings.Contains(out, "goroutine "):
			return out, false, found(what+" crashes", "%s", out)
		case err != nil && !mayRefuse:
			return out, false, found(what+" fails", "%v\n%s", err, out)
		case err != nil && !strings.Contains(out, "Error: "):
			return out, false, found(what+" fails without a reason", "%v\n%s", err, out)
		}
		return out, err == nil, nil
	}

	create := func(login, description, tag string) []string {
		args := []string{"account", "create", "--username=" + login, "--description=" + description, "--hostname", h.name, "--port", h.port,
			"--secret-file", "private_key=" + as.first.file(t)}
		for _, s := range h.secret {
			args = append(args, "--secret", s)
		}
		if tag != "" {
			args = append(args, "--tag="+tag)
		}
		return args
	}
	out, ok, err := run(true, create(login, text(n.Description), text(n.Tag))...)
	if err == nil && !ok {
		// often only the tag is refused
		out, ok, err = run(true, create(login, text(n.Description), "")...)
	}
	if err != nil {
		return err
	}
	if !ok {
		if len(n.Login) == 0 && len(n.Description) == 0 {
			return found("account create refuses a plain account", "%s", out)
		}
		return nil
	}
	account := id(t, out)
	if !exists {
		_, _, err := run(true, "deploy", account)
		return err
	}

	keys := map[string]string{}
	for _, k := range []key{alice, weird} {
		args := []string{"key", "add", "--algorithm", "ssh-ed25519", "--key-data", k.data()}
		if k.name == weird.name {
			args = append(args, "--comment=w"+text(n.Comment), "--description="+text(n.Note))
		} else {
			args = append(args, "--comment=alice")
		}
		out, ok, err := run(k.name == weird.name, args...)
		if err != nil {
			return err
		}
		if !ok {
			if len(n.Comment) == 0 && len(n.Note) == 0 {
				return found("key add refuses a plain key", "%s", out)
			}
			// the names of the account may still break something
			if out, _, err = run(false, "key", "add", "--algorithm", "ssh-ed25519", "--key-data", k.data(), "--comment=weird"); err != nil {
				return err
			}
		}
		keys[k.name] = id(t, out)
		if _, _, err := run(false, "rule", "add", "--key", keys[k.name], "--account", account); err != nil {
			return err
		}
	}

	who := func(when string, in, out []key) error {
		for _, k := range in {
			if !as.admits(t, k) {
				return found(k.name+" is locked out "+when, "%s", as.read(t))
			}
		}
		for _, k := range out {
			if as.admits(t, k) {
				return found(k.name+" can log in "+when, "%s", as.read(t))
			}
		}
		return nil
	}
	if _, _, err := run(false, "deploy", account); err != nil {
		return err
	}
	if err := who("after a deploy", []key{alice, weird}, []key{mallory}); err != nil {
		return err
	}
	if _, _, err := run(false, "audit", account); err != nil {
		return err
	}

	// what is shown: a line for each, and nothing that controls the terminal.
	// Wrong output is reported last, so that it does not hide anything worse.
	var output error
	lists := map[string]string{}
	for _, list := range []struct {
		what  string
		lines int
	}{{"key", 3}, {"account", 2}} {
		out, _, err := run(false, list.what, "list")
		if err != nil {
			return err
		}
		lists[list.what] = out
		if strings.ContainsFunc(out, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
			output = found(list.what+" list shows control characters", "%q", out)
		}
		if got := strings.Count(strings.TrimSpace(out), "\n") + 1; got != list.lines {
			output = found(list.what+" list has more lines than entries", "%q", out)
		}
	}
	config := filepath.Join(km.dir, "ssh_config")
	if _, _, err := run(false, "export-ssh-client-config", config); err != nil {
		return err
	}
	if data, err := os.ReadFile(config); err != nil {
		return found("export-ssh-client-config writes no file", "%v", err)
	} else if slices.ContainsFunc(strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == '\r' }), func(line string) bool {
		return strings.HasPrefix(strings.TrimSpace(line), "ProxyCommand")
	}) {
		return found("a name adds a setting to the SSH client config", "%q", data)
	}

	// a backup keeps them as they are
	backup := filepath.Join(km.dir, "backup.zst")
	if _, _, err := run(false, "backup", backup); err != nil {
		return err
	}
	if _, _, err := run(false, "restore", "--yes", backup); err != nil {
		return err
	}
	for what, before := range lists {
		if after, _, err := run(false, what, "list"); err != nil {
			return err
		} else if after != before {
			return found("a restore changes the "+what+" list", "before: %q\nafter: %q", before, after)
		}
	}

	if _, _, err := run(false, "rotate-key", account); err != nil {
		return err
	}
	if err := who("after a rotation", []key{alice, weird}, []key{mallory, as.first}); err != nil {
		return err
	}
	written := as.read(t)
	if _, _, err := run(false, "decommission", "--yes", account); err != nil {
		return err
	}
	if err := who("after Keymaster is removed", []key{alice, weird}, []key{mallory}); err != nil {
		return err
	}
	left := as.read(t)
	for line := range strings.Lines(left) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") && !strings.Contains(line, alice.data()) && !strings.Contains(line, weird.data()) {
			return found("Keymaster stays on the host after it is removed", "before:\n%s\nafter:\n%s", written, left)
		}
	}
	return output
}
