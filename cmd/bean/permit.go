package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/bundle"
	"github.com/Conscious-Repository/bean/internal/pack"
)

// A standing permission (DECISIONS 370, docs/SHARE.md "A standing
// permission"). The person states once to whom later results go, and
// which: an address, type patterns and a start. bean prepares each later
// share from it. The person reads each package and answers, and an
// assistant delivers the file. The terms are a file of local/permits
// (core/permit.go). What went under a permission is each share record of
// the log whose context.series is its series: the log is the list.

func cmdPermit(s *core.Store, args []string) {
	if len(args) == 0 {
		usage()
	}
	switch args[0] {
	case "make":
		permitMake(s, args[1:])
	case "show":
		permitShow(s, args[1:])
	case "stop":
		permitStop(s, args[1:])
	default:
		usage()
	}
}

// findPermit returns the permissions whose label is label, compared
// without regard to case. Two files with one label are an editor's work.
func findPermit(permits []*core.Permit, label string) []*core.Permit {
	var found, trusted []*core.Permit
	for _, p := range permits {
		if p.Terms != nil && strings.EqualFold(p.Terms.Label, label) {
			found = append(found, p)
			if p.Problem == "" && !p.Unverified {
				trusted = append(trusted, p)
			}
		}
	}
	// A copy whose tag fails does not hide the person's own file: its label
	// is no word of theirs.
	if len(found) > 1 && len(trusted) == 1 {
		return trusted
	}
	return found
}

// untrusted names the files of local/permits whose terms do not pass their
// tag. The label in such a file may not be its own, so an absent label is
// said with them, and a series stops one.
func untrusted(permits []*core.Permit) string {
	var names []string
	for _, p := range permits {
		if p.Terms != nil && (p.Problem != "" || p.Unverified) {
			names = append(names, p.Series)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "the terms of local/permits/" + strings.Join(names, ", ") + " do not pass their tag, so the label in a file may not be its own. bean permit stop <series> stops one"
}

// unreadableFile names a file of local/permits that does not read at all,
// or "". Its label is not known: a label that no file has may be its own.
func unreadableFile(permits []*core.Permit) string {
	for _, p := range permits {
		if p.Terms == nil {
			return fmt.Sprintf("local/permits/%s does not read (%s), so bean cannot tell whose it is, or see its folder: a package of it may still wait there. Send nothing from that folder. Move the file out of local/permits: until then bean permit make waits, for every label", p.Series, p.Problem)
		}
	}
	return ""
}

func readPermits(s *core.Store) []*core.Permit {
	permits, err := s.ReadPermits()
	if err != nil {
		fail(err)
	}
	return permits
}

// seriesShares returns the person's share records of a series in the log,
// oldest first.
func seriesShares(l *core.Loaded, series string) []*core.Record {
	var out []*core.Record
	for id, r := range l.Report.Records {
		if r.Type != bundle.ShareType || r.Author != l.ID || r.Subject != l.ID || !l.Report.Valid[id] || !l.Visible(id) {
			continue
		}
		if s, _ := r.Context["series"].(string); s == series {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		wi, wj := core.When(out[i]), core.When(out[j])
		if !wi.Equal(wj) {
			return wi.Before(wj)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// listedBy is what context.records of a share lists.
func listedBy(r *core.Record) []string {
	var ids []string
	list, _ := r.Context["records"].([]any)
	for _, x := range list {
		// A share record that bean did not write can list anything: only
		// a whole record id counts.
		if id, ok := x.(string); ok && core.IsID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// observedText is the observed start of a record as it is written: a time
// with its offset.
func observedText(r *core.Record) string {
	obs, _ := r.Observed.(map[string]any)
	s, _ := obs["start"].(string)
	return s
}

// observedTime is the observed start of a record. The import time never
// stands in for it.
func observedTime(r *core.Record) (time.Time, bool) {
	obs, ok := r.Observed.(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	s, _ := obs["start"].(string)
	return core.ParseTime(s)
}

// permitPick is what the terms of a permission pick in the log. It is a
// function of the terms and the log, and writes nothing: bean permit show,
// bean import and bean share -permit all call it.
type permitPick struct {
	shares    []*core.Record    // the shares of the series in the log, oldest first
	held      map[string]string // a record id -> the share of the series that lists it
	covered   []*core.Record    // covered today, also when a share of the series lists it
	waiting   []*core.Record    // covered, and in no share of the series: oldest first
	undated   []*core.Record    // matches a pattern, and has no observed start
	keepsFile int               // covered, and keeps a file
	before    int               // of a covered type, observed before the start
}

// pickForPermit picks the records that a permission covers. A record is
// covered when it is current and about the person, the person or a paired
// agent signed it, its type matches a pattern, and its observed start is
// at or after the start of the terms. A person.sex or person.birth record
// is covered only when a pattern names that type in full. Nothing comes
// along: a record that a picked record is about goes only when it is
// picked itself, or named.
func pickForPermit(l *core.Loaded, deleted map[string]bool, t *core.PermitTerms, series string) permitPick {
	pk := permitPick{held: map[string]string{}}
	pk.shares = seriesShares(l, series)
	for _, sh := range pk.shares {
		for _, id := range listedBy(sh) {
			if pk.held[id] == "" {
				pk.held[id] = sh.ID
			}
		}
	}
	since, ok := core.ParseTime(t.Since)
	if !ok {
		return pk
	}
	mine := l.FileLabels()
	for _, id := range slices.Sorted(maps.Keys(l.Report.Records)) {
		r := l.Report.Records[id]
		if notShareable(l, deleted, r) != "" || (r.Author != l.ID && mine[r.Author] == "") || !matchesAny(t.Types, r.Type) {
			continue
		}
		if (r.Type == pack.SexType || r.Type == pack.BirthType) && !slices.Contains(t.Types, r.Type) {
			continue
		}
		start, dated := observedTime(r)
		switch {
		case dated && start.Before(since):
			pk.before++
		case pk.held[id] != "":
			pk.covered = append(pk.covered, r)
		case len(r.Blobs) > 0:
			pk.keepsFile++
		case !dated:
			pk.undated = append(pk.undated, r)
		default:
			pk.covered = append(pk.covered, r)
			pk.waiting = append(pk.waiting, r)
		}
	}
	sort.SliceStable(pk.waiting, func(i, j int) bool {
		wi, _ := observedTime(pk.waiting[i])
		wj, _ := observedTime(pk.waiting[j])
		return wi.Before(wj)
	})
	return pk
}

// coveredByTerms reports a record that the terms cover by its type and
// time: -again names again only what the terms of today cover.
func coveredByTerms(r *core.Record, t *core.PermitTerms) bool {
	since, ok := core.ParseTime(t.Since)
	start, dated := observedTime(r)
	if !ok || !dated || start.Before(since) || !matchesAny(t.Types, r.Type) {
		return false
	}
	return (r.Type != pack.SexType && r.Type != pack.BirthType) || slices.Contains(t.Types, r.Type)
}

func matchesAny(patterns []string, typ string) bool {
	for _, p := range patterns {
		if core.MatchesType(p, typ) {
			return true
		}
	}
	return false
}

// notSharedLine names a record that does not go, with its reason, and no
// value: its type, the start of its id, who signed it, and its import.
func notSharedLine(l *core.Loaded, r *core.Record, why string) string {
	return fmt.Sprintf("  not shared: %s %s, signed by %s, imported %s: %s", r.Type, r.ID[7:19], signerText(l, r), r.Imported, why)
}

func signerText(l *core.Loaded, r *core.Record) string {
	if r.Author == l.ID {
		return "you"
	}
	if label := l.FileLabels()[r.Author]; label != "" {
		return "agent " + core.ShownLabel(label)
	}
	return "another key"
}

// aboutNotShared names each record that a going record is about, and that
// does not go with it: nothing comes along under a permission.
func aboutNotShared(l *core.Loaded, deleted map[string]bool, going map[string]*core.Record, held map[string]string) ([]string, []recordView) {
	var lines []string
	var views []recordView
	seen := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(going)) {
		for _, target := range going[id].Targets("about") {
			if going[target] != nil || held[target] != "" || seen[target] {
				continue
			}
			seen[target] = true
			t := l.Report.Records[target]
			if t == nil {
				why := fmt.Sprintf("%s is about it, and it is not in this log", id[7:19])
				lines = append(lines, fmt.Sprintf("  not shared: %s, which %s is about: it is not in this log", target[7:19], id[7:19]))
				views = append(views, recordView{ID: target, Reason: why})
				continue
			}
			why := fmt.Sprintf("%s is about it, and no pattern of the permission picks it. Name it by its id to share it", id[7:19])
			if ns := notShareable(l, deleted, t); ns != "" {
				why = fmt.Sprintf("%s is about it, and it cannot be shared: %s", id[7:19], ns)
			}
			lines = append(lines, notSharedLine(l, t, why))
			views = append(views, recordView{ID: t.ID, Type: t.Type, Signer: signerText(l, t), Reason: why})
		}
	}
	return lines, views
}

// undatedLines name each covered record that has no observed start.
func undatedLines(l *core.Loaded, pk permitPick) []string {
	var lines []string
	for _, r := range pk.undated {
		lines = append(lines, notSharedLine(l, r, "it has no observed time, so no start covers it. Name it by its id to share it"))
	}
	return lines
}

// permitFolder checks the folder of a permission: it is there, it is a
// folder, and it lies outside the log.
func permitFolder(out string) error {
	info, err := os.Stat(out)
	if err != nil {
		return fmt.Errorf("the folder %s is not there: a permission needs an existing folder outside the log", out)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", out)
	}
	// A file in the folder is what bean writes: so a folder that is a link
	// into the log is inside it too.
	if insideLog(out) || insideLog(filepath.Join(out, "x.bean")) {
		return fmt.Errorf("%s is inside your log: a package goes somewhere else", out)
	}
	return nil
}

// shellWord quotes a label for a command line.
func shellWord(s string) string {
	if !strings.ContainsAny(s, " '") {
		return s
	}
	if !strings.Contains(s, "'") {
		return "'" + s + "'"
	}
	return `"` + s + `"`
}

// permitKeyLines are the lines of the review of a seal to an address,
// under a permission: the address words were checked once, at make.
func permitKeyLines(made string) []string {
	lines := slices.Clone(forKeyLines)
	for i, line := range lines {
		if line == forKeyGateLine {
			lines[i] = "The tag of the terms shows only that your personal key signed them. The time written in them is " + made + ". A stop that an editor removed, or a file that came back from a backup, can leave it unchanged. bean did not ask for the address words now. The reader checks with your identity words alone, which an older share of yours passes too."
		}
	}
	return lines
}

var permitGate = gateWords{"bean permit make", "the reader", "the reader's", "The reader"}

func permitMake(s *core.Store, args []string) {
	fs := flag.NewFlagSet("permit make", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	forFlag := fs.String("for", "", "the reader's address")
	label := fs.String("label", "", "your name for the reader")
	var types multiFlag
	fs.Var(&types, "type", "a type, or a prefix that ends in *; may repeat")
	since := fs.String("since", "", "the start: a record is covered when its observed start is at or after it")
	outFlag := fs.String("out", "", "the folder where bean writes each package")
	cont := fs.String("continue", "", "on a new machine: go on with the series of this share")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) != 0 {
		usage()
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	rejectEmpty(fs, map[string]string{
		"for":      "-for takes the reader's address",
		"label":    "-label takes your name for the reader",
		"since":    "-since takes the start: a time or a date",
		"out":      "-out names the folder for the packages",
		"continue": "-continue takes the id of a share of the series",
	})
	rejectEmptySlice(types, "-type names a record type, or a prefix ending in *")
	switch {
	case !given["for"] || !given["label"] || len(types) == 0 || !given["out"]:
		usage()
	case !given["since"]:
		badArg(errors.New("-since is required: a permission covers records from a start, and never a whole history by an omission"))
	}
	if err := core.CheckLabel(*label); err != nil {
		badArg(err)
	}
	if core.IsSeries(*label) {
		badArg(errors.New("-label takes a name that is not 32 hex digits: such a name reads as a series at bean permit stop"))
	}
	if strings.HasPrefix(*label, "-") {
		badArg(errors.New("-label takes a name that does not start with -: such a name would read as a flag of bean permit stop and show"))
	}
	if len(types) > core.MaxPermitTypes {
		badArg(fmt.Errorf("-type is given %d times: a permission takes at most %d patterns. Prefixes such as lab.* cover many types", len(types), core.MaxPermitTypes))
	}
	for i, p := range types {
		switch {
		case p == "*":
			badArg(errors.New("-type '*' alone is refused: it would pick every type, also one that an importer made up. Name the types, or prefixes such as lab.*"))
		case !core.IsTypePattern(p):
			badArg(fmt.Errorf("-type %q is not a type, or a prefix ending in *", p))
		case slices.Contains(types[:i], p):
			badArg(fmt.Errorf("-type %q is given twice", p))
		}
	}
	start, err := parseBound(*since)
	if err != nil {
		badArg(err)
	}
	to, err := bundle.ParseAddress(*forFlag)
	if err != nil {
		fail(fmt.Errorf("nothing was written: %w", err))
	}
	if !bundle.IsHybrid(to) {
		fail(errors.New("nothing was written: a standing permission needs a hybrid address. Ask the reader for a new address from bean 0.8.13 or later"))
	}
	out, err := filepath.Abs(*outFlag)
	if err != nil {
		fail(err)
	}
	terms := core.PermitTerms{Label: *label, Address: to.String(), Types: types, Since: start.Format(time.RFC3339Nano), Out: out}
	l, err := s.Load()
	if err != nil {
		fail(err)
	}
	if l.ID == "" || l.Local == nil {
		fail(errors.New("only the person makes a permission: this copy has no personal key"))
	}
	if l.IsFrozen() {
		warnFrozen(l)
		os.Exit(4)
	}
	if err := permitFolder(out); err != nil {
		fail(fmt.Errorf("nothing was written: %w", err))
	}
	if err := core.CheckTerms(terms); err != nil {
		fail(fmt.Errorf("nothing was written: these terms do not read back: %w", err))
	}
	permits := readPermits(s)
	for _, p := range permits {
		if p.Terms == nil {
			fail(fmt.Errorf("nothing was written: local/permits/%s cannot be read (%s), so bean cannot tell whose it is. Move it out of local/permits, then run bean permit make again", p.Series, p.Problem))
		}
	}
	// One label is one reader on this machine. The same label and address
	// add new terms to that series: so the person changes or resumes one.
	series, last := "", ""
	var prev *core.Permit
	var cont0 *core.Record
	switch found := findPermit(permits, *label); {
	case len(found) > 1:
		fail(fmt.Errorf("nothing was written: two permissions have the label %s. Stop them, or move one out of local/permits", *label))
	case len(found) == 1 && found[0].Terms.Address != terms.Address && (found[0].Problem != "" || found[0].Unverified):
		fail(fmt.Errorf("nothing was written: the file of your permission for %s, local/permits/%s, does not pass its tag, and names another address. bean does not sign over it. Run bean permit stop %s if it is not stopped, then move it out of local/permits, or choose another label", found[0].Terms.Label, found[0].Series, found[0].Series))
	case len(found) == 1 && found[0].Terms.Address != terms.Address:
		fail(fmt.Errorf("nothing was written: %s is your label for another address, also when that permission is stopped. Choose another label, or move local/permits/%s out of local/permits", found[0].Terms.Label, found[0].Series))
	case len(found) == 1:
		series, last, prev = found[0].Series, found[0].Last, found[0]
	}
	// Each permission has a folder of its own: a folder is the queue of one
	// reader, and its packages are named only by their share ids.
	for _, p := range permits {
		if p.Series != series && slices.ContainsFunc(append(slices.Clone(p.Outs), p.KeptOuts...), func(o string) bool { return core.FoldersOverlap(o, out) }) {
			fail(fmt.Errorf("nothing was written: %s is a folder of your permission for %s, holds one, or lies inside one, also when that permission is stopped. Give each permission a folder of its own, or move local/permits/%s and its kept files out of local/permits", out, p.Terms.Label, p.Series))
		}
	}
	deleted := deletedByPerson(l)
	if given["continue"] {
		r, err := l.Resolve(*cont)
		if err != nil {
			fail(err)
		}
		cs, _ := r.Context["series"].(string)
		switch {
		case r.Type != bundle.ShareType || r.Author != l.ID || !l.Report.Valid[r.ID]:
			fail(fmt.Errorf("nothing was written: %s is not a share of yours", r.ID[7:19]))
		case !core.IsSeries(cs):
			fail(fmt.Errorf("nothing was written: %s is a share under no permission", r.ID[7:19]))
		case series != "" && series != cs:
			fail(fmt.Errorf("nothing was written: %s goes on with another series than the one of %s", *label, r.ID[7:19]))
		}
		for _, p := range permits {
			if p.Series == cs && !strings.EqualFold(p.Terms.Label, *label) {
				fail(fmt.Errorf("nothing was written: the series of %s goes on under your label %s", r.ID[7:19], p.Terms.Label))
			}
		}
		series, cont0 = cs, r
	}
	if series == "" {
		series = core.NewSeries()
	}
	stdin := bufio.NewReader(os.Stdin)
	if !isTerminal(os.Stdin) || !isTerminal(os.Stderr) {
		fail(errors.New("nothing was written: bean permit make needs a terminal. Run it yourself: it asks for the address words, and you read what the permission means"))
	}
	askAddressWords(to, "", false, stdin, permitGate)
	// An answer typed before the person saw the terms does not count.
	flushInput(os.Stdin.Fd())
	stdin = bufio.NewReader(os.Stdin)
	w := os.Stderr
	fmt.Fprintf(w, "A standing permission for %s:\n", terms.Label)
	fmt.Fprintf(w, "  sealed to the address whose words passed the gate: %s\n", terms.Address)
	fmt.Fprintf(w, "  records of the types %s\n", strings.Join(terms.Types, ", "))
	fmt.Fprintf(w, "  whose observed time is at or after %s\n", terms.Since)
	fmt.Fprintf(w, "  each package written into %s\n", safe(terms.Out))
	if prev != nil {
		// A change of the terms shows what it changes.
		was := prev.Terms
		if prev.Problem != "" || prev.Unverified {
			// The lines of the file are not checked: bean names what they say.
			fmt.Fprintf(w, "The file of this permission does not pass its tag under your key of today: after a change of key, or an edit. bean signs none of its lines: it keeps the file beside the new one, and starts the new file with these terms. A stop still looks in its folders.\n")
			fmt.Fprintf(w, "Its last terms say, unchecked: types %s, from %s, into %s, made %s. Its lines named these folders: %s.\n", strings.Join(was.Types, ", "), was.Since, safe(was.Out), prev.Made, safe(strings.Join(prev.Outs, ", ")))
		} else {
			fmt.Fprintf(w, "These terms replace your terms of %s, which were: types %s, from %s, into %s. That permission is %s.\n", prev.Made, strings.Join(was.Types, ", "), was.Since, safe(was.Out), prev.State())
		}
		if prev.Stopped {
			fmt.Fprintf(w, "You stopped this permission on %s. These terms resume it.\n", strings.TrimPrefix(prev.Last, "stop\t"))
		}
		if wider(was, &terms) {
			fmt.Fprintln(w, "These terms cover more than before: more types, or an earlier start.")
		}
		if was.Label != terms.Label {
			fmt.Fprintf(w, "The label changes from %s to %s.\n", was.Label, terms.Label)
		}
	}
	if cont0 != nil {
		n := len(listedBy(cont0))
		note, _ := cont0.Context["note"].(string)
		if note != "" {
			note = ", with a note in that record: " + safe(note)
		}
		fmt.Fprintf(w, "It goes on with the series of the share %s, made %s, which listed %d records%s. bean cannot tell to whom that share went: check that it was this reader. What that series lists already does not go to this reader again. Stop the permission on the old machine: each machine makes its own packages.\n", cont0.ID[7:19], whenText(cont0), n, note)
	}
	for _, line := range permitMeaning {
		fmt.Fprintln(w, line)
	}
	pk := pickForPermit(l, deleted, &terms, series)
	byType, went := map[string]int{}, map[string]int{}
	for _, r := range pk.covered {
		byType[r.Type]++
		if pk.held[r.ID] != "" {
			went[r.Type]++
		}
	}
	if len(byType) == 0 {
		fmt.Fprintln(w, "Today these terms cover no current record.")
	} else {
		fmt.Fprintln(w, "Today these terms cover these current records. No value is shown:")
		for _, typ := range slices.Sorted(maps.Keys(byType)) {
			fmt.Fprintf(w, "  %s: %d, of which %d a share of this permission lists already\n", typ, byType[typ], went[typ])
		}
	}
	if n := len(pk.undated); n > 0 {
		fmt.Fprintf(w, "  %d more match a pattern and have no observed time. They go only when you name them.\n", n)
	}
	if pk.before > 0 {
		fmt.Fprintf(w, "  %d more of these types were observed before the start, and do not go. A reading with only a day is placed at the start of that day in its own zone.\n", pk.before)
	}
	outs := []string{terms.Out}
	// With no file here, a share of the series was made elsewhere: on
	// another machine, before -continue. None is named as gone.
	first := s.Now().UTC().Format(time.RFC3339)
	if prev != nil {
		outs = append(append(slices.Clone(prev.Outs), prev.KeptOuts...), terms.Out)
		first = prev.First
	}
	for _, line := range undelivered(pk.shares, outs, terms.Label, first, settledBy(l, deleted, &terms)) {
		fmt.Fprintln(w, line)
	}
	// A package made under the terms of before still waits: new terms do
	// not recall it.
	if prev != nil {
		for _, sh := range pk.shares {
			if state, path := fileState(outs, sh.ID); state == "waiting" {
				key := ""
				if sh.Kid != l.Local.Signer.Public() {
					key = " It was signed by a key that you replaced: if that key was stolen, send nothing of it."
				}
				fmt.Fprintf(w, "  The package of share %s, made %s under the terms of before, still waits in %s. These terms do not recall it: bean permit stop moves it aside.%s\n", sh.ID[7:19], whenText(sh), safe(path), key)
			}
		}
	}
	if last == "" && !given["continue"] {
		for _, line := range orphanSeries(l, permits) {
			fmt.Fprintln(w, line)
		}
	}
	fmt.Fprint(w, "Make this permission? [y/N] ")
	if !confirmed(stdin) {
		fail(errors.New("nothing was written: no permission was made"))
	}
	fresh := prev != nil && (prev.Problem != "" || prev.Unverified)
	kept, err := s.AddPermitTerms(series, last, terms, fresh)
	if err != nil {
		fail(fmt.Errorf("nothing was written: %w", err))
	}
	if kept != "" {
		fmt.Printf("the old file is kept, unchecked, as %s\n", kept)
	}
	fmt.Printf("in force: your permission for %s, series %s\n", terms.Label, series)
	fmt.Printf("Run bean share -permit %s after an import to read what waits, and decide.\n", shellWord(terms.Label))
}

// permitMeaning is what bean says before it asks, at bean permit make.
var permitMeaning = []string{
	"What this means:",
	"  It sends nothing by itself. Each later share shows you its list, and asks.",
	"  Results of these types that come later go into that list, also ones that you did not foresee. You read each before it leaves.",
	"  It saves you the address, its eight words and the choice of records. You gave the words once, now.",
	"  It is a file on this machine. A new laptop does not have it. Make it again there, with -continue and the id of the last share.",
	"  A reader who opened a package holds a copy for good. A stop ends the next share, not the last one.",
	"  Records that an agent you paired signed are covered too. The review names each agent.",
	"  It holds while your key stays. After a change of key, make it again.",
	"  A stop is a line in a file of this machine. An editor, or an older backup of the file, can take it back, and bring back terms that you replaced.",
	"  It has no end date. It holds until you stop it.",
	"  The reader checks each package with your identity words alone. That check passes any share that you ever signed: an older one, one for another reader, and one of a key that you retired.",
	"  A terminal is no wall: a program that runs as you can answer here, and at each share. The rules for an assistant are words.",
}

// wider reports terms that cover more than the terms of before: a pattern
// that no pattern of before matched, or an earlier start.
func wider(was, now *core.PermitTerms) bool {
	a, _ := core.ParseTime(was.Since)
	b, _ := core.ParseTime(now.Since)
	if b.Before(a) {
		return true
	}
	for _, p := range now.Types {
		covered := false
		for _, q := range was.Types {
			covered = covered || p == q || (strings.HasSuffix(q, "*") && strings.HasPrefix(strings.TrimSuffix(p, "*"), strings.TrimSuffix(q, "*")))
		}
		if !covered {
			return true
		}
	}
	return false
}

// orphanSeries names each series of the log that has no terms on this
// machine, with its last share: the person may want -continue.
// seriesWithoutTerms counts the series of the log that have no terms on
// this machine: after a restore or a migrate, the permissions did not come.
func seriesWithoutTerms(s *core.Store) int {
	l, err := s.Load()
	if err != nil {
		return 0
	}
	permits, _ := s.ReadPermits()
	n := 0
	for _, line := range orphanSeries(l, permits) {
		if strings.HasPrefix(line, "  sha256:") {
			n++
		}
	}
	return n
}

func orphanSeries(l *core.Loaded, permits []*core.Permit) []string {
	here := map[string]bool{}
	for _, p := range permits {
		here[p.Series] = true
	}
	last := map[string]*core.Record{}
	for id, r := range l.Report.Records {
		cs, _ := r.Context["series"].(string)
		if r.Type != bundle.ShareType || r.Author != l.ID || !l.Report.Valid[id] || !l.Visible(id) || !core.IsSeries(cs) || here[cs] {
			continue
		}
		if p := last[cs]; p == nil || core.When(p).Before(core.When(r)) || (core.When(p).Equal(core.When(r)) && p.ID < r.ID) {
			last[cs] = r
		}
	}
	if len(last) == 0 {
		return nil
	}
	lines := []string{"Your log holds shares under permissions that are not on this machine. To go on with one, answer n and run make again with -continue <id>. The last share of each:"}
	for _, cs := range slices.Sorted(maps.Keys(last)) {
		note, _ := last[cs].Context["note"].(string)
		if note != "" {
			note = ", note: " + safe(note)
		}
		lines = append(lines, fmt.Sprintf("  %s, made %s, %d records%s", last[cs].ID, whenText(last[cs]), len(listedBy(last[cs])), note))
	}
	return append(lines, "Without -continue, this is a new series: each covered record goes again.")
}

// permitView is what bean permit show prints of one permission.
type permitView struct {
	State     string       `json:"state"`
	Label     string       `json:"label,omitempty"`
	Series    string       `json:"series,omitempty"`
	Problem   string       `json:"problem,omitempty"`
	Warnings  []string     `json:"warnings"`
	Made      string       `json:"made,omitempty"`
	Address   string       `json:"address,omitempty"`
	Types     []string     `json:"types,omitempty"`
	Since     string       `json:"since,omitempty"`
	Out       string       `json:"out,omitempty"`
	Shares    []shareView  `json:"shares"`
	Waiting   []recordView `json:"waiting"`
	NotShared []recordView `json:"not_shared"`
	KeepsFile int          `json:"keeps_file"`
	Stray     []string     `json:"stray"`
	Orphans   []string     `json:"orphans"`
	// Lost names each share with no package on this machine, and how to
	// make it again. It can have been sent, and deleted since.
	Lost []string `json:"lost"`
}

type shareView struct {
	ID      string `json:"id"`
	Made    string `json:"made"`
	Records int    `json:"records"`
	File    string `json:"file"`
	Path    string `json:"path,omitempty"`
}

type recordView struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Signer string `json:"signer,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// fileState says where the package of a share is: waiting in the folder,
// in sent or in stopped, not whole, or not there.
func fileState(outs []string, id string) (string, string) {
	name := strings.TrimPrefix(id, "sha256:") + ".bean"
	for _, out := range outs {
		for _, c := range []struct{ state, path string }{
			{"waiting", filepath.Join(out, name)},
			{"sent", filepath.Join(out, "sent", name)},
			{"stopped", filepath.Join(out, "stopped", name)},
			{"not-whole", filepath.Join(out, name+".part")},
		} {
			if info, err := os.Lstat(c.path); err == nil && info.Mode().IsRegular() {
				return c.state, c.path
			}
		}
	}
	return "not-there", ""
}

// orphanPackages are the ids of the packages that wait in a folder of a
// permission and whose share record is not in the log: deleted with bean
// purge, or never there. A stop moves them too, and show names them.
func orphanPackages(l *core.Loaded, outs []string) []string {
	var ids []string
	for _, out := range outs {
		entries, _ := os.ReadDir(out)
		for _, e := range entries {
			hex, ok := strings.CutSuffix(e.Name(), ".bean")
			id := "sha256:" + hex
			if !ok || !core.IsID(id) || !e.Type().IsRegular() || slices.Contains(ids, id) {
				continue
			}
			if r := l.Report.Records[id]; r == nil || r.Type != bundle.ShareType || r.Author != l.ID || !l.Report.Valid[id] || !l.Visible(id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// fileOut is the folder among outs that holds the package of id.
func fileOut(outs []string, id string) string {
	for _, out := range outs {
		if _, err := os.Lstat(filepath.Join(out, strings.TrimPrefix(id, "sha256:")+".bean")); err == nil {
			return out
		}
	}
	return ""
}

// undelivered names each share of the series whose package bean cannot
// find waiting or sent. Its records count as gone all the same: a share
// record lists them. bean knows what it sealed, and not what was sent.
//
// settled reports a record that no package needs to carry again: no longer
// current, or outside the terms of today. A share all of whose records are
// carried by another package, or settled, is not named. An empty
// againLabel means that -again cannot seal to this address.
func undelivered(shares []*core.Record, outs []string, againLabel, first string, settled func(string) bool) []string {
	var lines []string
	from, _ := time.Parse(time.RFC3339, first)
	// The state of each package once, and the records that a package that
	// waits or was sent holds: a share each of whose records one of those
	// lists was made again with -again.
	state := map[string]string{}
	delivered := map[string]bool{}
	for _, sh := range shares {
		st, _ := fileState(outs, sh.ID)
		state[sh.ID] = st
		if st == "waiting" || st == "sent" {
			for _, id := range listedBy(sh) {
				delivered[id] = true
			}
		}
	}
	for _, sh := range shares {
		// A share made before the first terms of this file was made under
		// another file: on another machine, before -continue. Its package
		// is there, if anywhere.
		if made, err := time.Parse(time.RFC3339, sh.Imported); first != "" && err == nil && made.Before(from) {
			continue
		}
		if st := state[sh.ID]; st == "waiting" || st == "sent" {
			continue
		}
		ids := listedBy(sh)
		mended := len(ids) > 0
		for _, id := range ids {
			mended = mended && (delivered[id] || settled(id))
		}
		if mended {
			continue // -again made it again
		}
		line := fmt.Sprintf("  The share %s, made %s, has no package waiting or in sent: its file is %s. Its %d records count as gone.", sh.ID[7:19], whenText(sh), state[sh.ID], len(ids))
		if againLabel == "" {
			line += " Before replacing the permission, check context.records with bean show " + sh.ID
		} else {
			line += fmt.Sprintf(" To make it again: bean share -permit %s -again %s", shellWord(againLabel), sh.ID[7:19])
		}
		lines = append(lines, line)
	}
	return lines
}

// settledBy reports a record that no package needs to carry again: it is
// no longer current or shareable, or the terms no longer cover it.
func settledBy(l *core.Loaded, deleted map[string]bool, t *core.PermitTerms) func(string) bool {
	return func(id string) bool {
		r := l.Report.Records[id]
		return r == nil || notShareable(l, deleted, r) != "" || !coveredByTerms(r, t)
	}
}

func viewPermit(l *core.Loaded, deleted map[string]bool, p *core.Permit) permitView {
	v := permitView{State: p.State(), Series: p.Series, Problem: p.Problem, Shares: []shareView{}, Waiting: []recordView{}, NotShared: []recordView{}, Stray: []string{}, Orphans: []string{}, Warnings: []string{}, Lost: []string{}}
	// On a frozen identity bean seals nothing: no permission is in force.
	if v.State == "in-force" && l.IsFrozen() {
		v.State, v.Problem = "unreadable", "your identity is frozen, and bean seals nothing under a permission. bean verify says more"
	}
	if p.Terms == nil {
		return v
	}
	// The label and terms of a file whose tag fails are no word of the
	// person's, but text that any hand that writes local/ chose: only the
	// series shows (DECISIONS 370).
	trusted := p.Problem == "" && !p.Unverified
	if trusted {
		t := p.Terms
		v.Label, v.Made = t.Label, p.Made
		v.Address, v.Types, v.Since, v.Out = t.Address, t.Types, t.Since, t.Out
	}
	if p.Unverified {
		v.Problem = "it is stopped, and its last terms do not pass their tag under your key of today, so they are not shown"
	}
	// The packages are named for each permission whose file reads, also one
	// that is not in force: a package that still waits must be seen.
	ids := map[string]bool{}
	for _, sh := range seriesShares(l, p.Series) {
		// The folders of the checked file count. A package that only a
		// kept, unchecked file points to is shown apart (DECISIONS 370).
		state, path := fileState(p.Outs, sh.ID)
		if state == "not-there" {
			// A package that left needs no check: one in the sent of a
			// kept folder counts as sent.
			if kstate, kpath := fileState(p.KeptOuts, sh.ID); kstate == "sent" || kstate == "stopped" {
				state, path = kstate, kpath
			} else if kstate != "not-there" {
				state, path = "unchecked-folder", kpath
			}
		}
		v.Shares = append(v.Shares, shareView{ID: sh.ID, Made: observedText(sh), Records: len(listedBy(sh)), File: state, Path: path})
		ids[strings.TrimPrefix(sh.ID, "sha256:")] = true
	}
	// A part whose name is no share of the series: a kill after bean made
	// the empty file and before the record. Nothing of it left.
	for _, out := range append(slices.Clone(p.Outs), p.KeptOuts...) {
		entries, _ := os.ReadDir(out)
		for _, e := range entries {
			// Only a name that bean makes is printed: any other name is
			// text that someone put in front of an assistant.
			if hex, ok := strings.CutSuffix(e.Name(), ".bean.part"); ok && !ids[hex] && core.IsID("sha256:"+hex) {
				v.Stray = append(v.Stray, filepath.Join(out, e.Name()))
			}
		}
	}
	for _, id := range orphanPackages(l, p.Outs) {
		v.Orphans = append(v.Orphans, filepath.Join(fileOut(p.Outs, id), strings.TrimPrefix(id, "sha256:")+".bean"))
	}
	warn := func(w string) {
		if !slices.Contains(v.Warnings, w) {
			v.Warnings = append(v.Warnings, w)
		}
	}
	if len(v.Orphans) > 0 {
		warn("a package whose share record is not in your log is in the folder. Send nothing of it")
	}
	if len(v.Stray) > 0 {
		warn("a part with no share record is in the folder. Delete it, and send nothing of it")
	}
	for _, sh := range v.Shares {
		if sh.File == "unchecked-folder" {
			warn("a package of this permission is in a folder that only a kept, unchecked file names. Send nothing of it until the person has looked: bean permit stop moves it aside")
		}
		// A part beside a whole package: a remove that failed after the link.
		for _, out := range append(slices.Clone(p.Outs), p.KeptOuts...) {
			if sh.File != "not-whole" && fileIsPlain(filepath.Join(out, strings.TrimPrefix(sh.ID, "sha256:")+".bean.part")) {
				warn("a part of a package of this permission is in its folder: it can open with the reader's key. Send nothing of it: delete it")
			}
		}
		if sh.File == "not-whole" {
			warn("a part of a package of this permission is in its folder: it can open with the reader's key. Send nothing of it: delete it")
		}
	}
	if v.State != "in-force" {
		// A package of a permission that is not in force must not wait:
		// a kill, a hand, or a change of key can leave one.
		for _, sh := range v.Shares {
			if sh.File == "waiting" {
				warn("a package of this permission still waits in its folder, and the permission is not in force. Send nothing of it: bean permit stop moves it aside")
			}
		}
		return v
	}
	t := p.Terms
	againLabel := t.Label
	if to, err := bundle.ParseAddress(t.Address); err != nil || !bundle.IsHybrid(to) {
		againLabel = ""
		warn("this permission needs a new hybrid address. Send nothing from its folder. See step 8 of UPGRADING.md")
	}
	if err := permitFolder(t.Out); err != nil {
		warn("its folder is not there, or is no folder: bean share -permit refuses until it is")
	}
	// A share with no package, and none made again: a package that was
	// lost, or a share record that came from elsewhere. Its records count
	// as gone either way.
	// A package made under earlier terms is not recalled by the terms of
	// today: it holds what they covered.
	if made, err := time.Parse(time.RFC3339, p.Made); err == nil {
		for _, sh := range seriesShares(l, p.Series) {
			imported, ierr := time.Parse(time.RFC3339, sh.Imported)
			if state, _ := fileState(p.Outs, sh.ID); ierr == nil && state == "waiting" && imported.Before(made) {
				warn("a package made under earlier terms still waits. The terms of today do not recall it: send it only when the person says so. If it went already, move it into sent, beside it. bean permit stop moves it aside")
			}
		}
	}
	for _, sh := range seriesShares(l, p.Series) {
		state, _ := fileState(append(slices.Clone(p.Outs), p.KeptOuts...), sh.ID)
		if state == "waiting" && l.Local != nil && sh.Kid != l.Local.Signer.Public() {
			warn("a package that waits was signed by a key that you replaced. If that key was stolen, send nothing of it: bean permit stop moves it aside")
		}
	}
	// A package that a stop moved aside is the person's own act: not this.
	outs := p.Outs
	var lost []*core.Record
	for _, sh := range seriesShares(l, p.Series) {
		kstate, _ := fileState(p.KeptOuts, sh.ID)
		if state, _ := fileState(outs, sh.ID); state != "stopped" && kstate == "not-there" {
			lost = append(lost, sh)
		}
	}
	// A share made before the first terms of this file is of another file:
	// on another machine, before -continue. A share record can carry any
	// time, so one that came from elsewhere can hide here (DECISIONS 370).
	// A share with no package is named, and is no warning: a package that
	// left and was deleted since is one too, and an assistant must not be
	// stopped for good by it. The person decides whether to make it again.
	for _, line := range undelivered(lost, outs, againLabel, p.First, settledBy(l, deleted, t)) {
		v.Lost = append(v.Lost, strings.TrimSpace(line))
	}
	pk := pickForPermit(l, deleted, t, p.Series)
	going := map[string]*core.Record{}
	for _, r := range pk.waiting {
		v.Waiting = append(v.Waiting, recordView{ID: r.ID, Type: r.Type, Signer: signerText(l, r)})
		going[r.ID] = r
	}
	for _, r := range pk.undated {
		v.NotShared = append(v.NotShared, recordView{ID: r.ID, Type: r.Type, Signer: signerText(l, r), Reason: "it has no observed time"})
	}
	_, about := aboutNotShared(l, deleted, going, pk.held)
	v.NotShared = append(v.NotShared, about...)
	v.KeepsFile = pk.keepsFile
	return v
}

func printView(v permitView) {
	fmt.Println(v.State)
	if v.Label != "" {
		fmt.Println("label " + v.Label)
	}
	if v.Series != "" {
		fmt.Println("series " + v.Series)
	}
	if v.Problem != "" {
		fmt.Println("why " + v.Problem)
	}
	for _, w := range v.Warnings {
		fmt.Println("warning " + w)
	}
	if v.Address != "" {
		fmt.Println("address " + v.Address)
		fmt.Println("types " + strings.Join(v.Types, " "))
		fmt.Println("since " + v.Since)
		fmt.Println("out " + safe(v.Out))
		fmt.Println("made " + v.Made)
	}
	for _, sh := range v.Shares {
		fmt.Printf("share %s made %s records %d file %s %s\n", sh.ID, sh.Made, sh.Records, sh.File, safe(sh.Path))
	}
	for _, p := range v.Stray {
		fmt.Printf("stray %s: a part with no share in the log. Nothing of it left: delete it\n", safe(p))
	}
	for _, p := range v.Orphans {
		fmt.Printf("orphan %s: a package whose share record is not in your log. Do not send it\n", safe(p))
	}
	for _, line := range v.Lost {
		fmt.Printf("lost %s If it was sent and deleted since, nothing is to be done.\n", line)
	}
	for _, r := range v.Waiting {
		fmt.Printf("waits %s %s %s\n", r.ID, r.Type, r.Signer)
	}
	for _, r := range v.NotShared {
		if r.ID == "" {
			fmt.Printf("not shared: %s\n", r.Reason)
		} else {
			fmt.Printf("not shared: %s %s %s: %s\n", r.ID, r.Type, r.Signer, r.Reason)
		}
	}
	if v.KeepsFile > 0 {
		fmt.Printf("not shared: %d records that keep a file. A file goes under no permission\n", v.KeepsFile)
	}
}

func permitShow(s *core.Store, args []string) {
	fs := flag.NewFlagSet("permit show", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "print one JSON object")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) > 1 {
		usage()
	}
	permits := readPermits(s)
	l, err := s.Load()
	if err != nil {
		fail(err)
	}
	deleted := deletedByPerson(l)
	emit := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Println(string(data))
	}
	if len(pos) == 0 {
		views := []permitView{}
		for _, p := range permits {
			views = append(views, viewPermit(l, deleted, p))
		}
		if *asJSON {
			emit(views)
			return
		}
		for i, v := range views {
			if i > 0 {
				fmt.Println()
			}
			printView(v)
		}
		if len(views) == 0 {
			fmt.Fprintln(os.Stderr, "bean: no permission on this machine")
		}
		return
	}
	var v permitView
	switch found := findPermit(permits, pos[0]); len(found) {
	case 0:
		v = permitView{State: "absent", Label: pos[0], Shares: []shareView{}, Waiting: []recordView{}, NotShared: []recordView{}, Stray: []string{}, Orphans: []string{}, Warnings: []string{}, Lost: []string{}}
		if why := unreadableFile(permits); why != "" {
			v.State, v.Problem = "unreadable", why
		} else {
			v.Problem = untrusted(permits)
		}
	case 1:
		v = viewPermit(l, deleted, found[0])
	default:
		v = permitView{State: "unreadable", Label: pos[0], Problem: "two permissions have this label", Shares: []shareView{}, Waiting: []recordView{}, NotShared: []recordView{}, Stray: []string{}, Orphans: []string{}, Warnings: []string{}, Lost: []string{}}
	}
	if *asJSON {
		emit(v)
	} else {
		printView(v)
	}
	if v.State != "in-force" {
		os.Exit(1)
	}
}

func permitStop(s *core.Store, args []string) {
	if len(args) == 2 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		usage()
	}
	permits := readPermits(s)
	found := findPermit(permits, args[0])
	// A series names one file: so a permission whose label cannot be
	// trusted, or does not read, can still be stopped.
	for _, p := range permits {
		if p.Series == args[0] && p.Terms != nil {
			found = []*core.Permit{p}
		}
	}
	if why := unreadableFile(permits); len(found) == 0 && why != "" {
		fail(errors.New("nothing was stopped: " + why))
	}
	if len(found) == 0 {
		fmt.Println("absent")
		fmt.Fprintf(os.Stderr, "bean: no permission has the label %s\n", args[0])
		if why := untrusted(permits); why != "" {
			fmt.Fprintf(os.Stderr, "bean: %s\n", why)
		}
		os.Exit(1)
	}
	for _, p := range found {
		res, err := s.StopPermit(p.Series, func(l *core.Loaded, outs []string) []string {
			var ids []string
			for _, r := range seriesShares(l, p.Series) {
				ids = append(ids, r.ID)
			}
			// A package with no share record moves only from the folders
			// of a file that passes its tag: an edited line names no folder.
			if p.Problem == "" && !p.Unverified {
				ids = append(ids, orphanPackages(l, outs)...)
			}
			return ids
		})
		if err != nil {
			fail(err)
		}
		if p.Problem == "" && !p.Unverified {
			fmt.Printf("stopped: your permission for %s, series %s\n", p.Terms.Label, p.Series)
		} else {
			fmt.Printf("stopped: the permission of series %s, whose terms do not pass their tag\n", p.Series)
			fmt.Println("bean looked only in the folders that the file names, which may not be the real ones: look in yours.")
		}
		folders := append(slices.Clone(p.Outs), p.KeptOuts...)
		for _, out := range folders {
			if info, err := os.Stat(out); err != nil || !info.IsDir() {
				fmt.Printf("the folder %s is not there: bean moved nothing from it. A package can still wait there when it comes back.\n", safe(out))
			}
		}
		fmt.Printf("%d waiting packages moved into the folder stopped beside them, in %s. bean deleted nothing.\n", res.Moved, safe(strings.Join(folders, ", ")))
		for _, out := range folders {
			entries, _ := os.ReadDir(out)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".bean.part") {
					fmt.Printf("a part of a package is still in %s: it can open with the reader's key. Send nothing of it: delete it.\n", safe(filepath.Join(out, e.Name())))
				}
			}
		}
		if l, err := s.Load(); err == nil {
			shares := seriesShares(l, p.Series)
			if n := len(shares); n > 0 {
				fmt.Printf("The series has %d shares in your log. The last was made %s. bean does not know which were sent.\n", n, whenText(shares[n-1]))
			}
		}
	}
	fmt.Println("A stop cannot reach what left. A package that a host still holds can be fetched until the host deletes it: take it back with your delivery tool. A reader who fetched a package keeps it.")
	fmt.Println("The share records stay in your log: they are your record of what you shared.")
}

func fileIsPlain(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// permitWaitLines are the lines that bean import ends with: one for each
// permission in force under which records wait, and one for each that is
// unreadable. With no permission, there are none.
func permitWaitLines(s *core.Store) []string {
	permits, err := s.ReadPermits()
	if err != nil || len(permits) == 0 {
		return nil
	}
	l, err := s.Load()
	if err != nil {
		return nil
	}
	// On a frozen identity bean import writes nothing and never comes here.
	deleted := deletedByPerson(l)
	var lines []string
	for _, p := range permits {
		switch {
		case p.Terms == nil:
			lines = append(lines, "a file of local/permits does not read: run bean permit show")
			continue
		case p.State() == "unreadable":
			// After a change of key, or an edit: the person learns it now,
			// and not only at the next share.
			// Its label is no word of the person's: bean names the series.
			lines = append(lines, fmt.Sprintf("the permission of series %s is not in force: it is unreadable. Run bean permit show", p.Series))
			continue
		case !p.InForce():
			continue
		}
		if to, err := bundle.ParseAddress(p.Terms.Address); err != nil || !bundle.IsHybrid(to) {
			lines = append(lines, fmt.Sprintf("your permission for %s needs a new hybrid address. See step 8 of UPGRADING.md", p.Terms.Label))
			continue
		}
		pk := pickForPermit(l, deleted, p.Terms, p.Series)
		if n := len(pk.waiting); n > 0 {
			lines = append(lines, fmt.Sprintf("%d records wait under your permission for %s: run bean share -permit %s to read them and decide", n, p.Terms.Label, shellWord(p.Terms.Label)))
		}
	}
	return lines
}

// maxPermitIDs is how many listed ids fit one share record, beside the
// proof and the note.
func maxPermitIDs(proof int, note string) int {
	const perID = len(`"sha256:",`) + 64
	budget := core.MaxRecordSize - 8192 - len(note) - proof*perID
	return max(1, budget/perID)
}

// cmdSharePermit is bean share -permit: it shares what waits under a
// permission, and the records that the person names. The address, the
// types, the start and the folder come from the terms. It asks for no
// address words: they passed the gate at bean permit make, and the tag of
// the terms stands in their place. A terminal must be there: -yes does
// not go with -permit.
func cmdSharePermit(s *core.Store, label, again, note string, pos []string, given map[string]bool) {
	for name := range given {
		switch name {
		case "permit", "again", "note":
		case "yes":
			badArg(errors.New("-yes does not go with -permit: you read each package before it leaves"))
		default:
			badArg(fmt.Errorf("-permit takes ids, -note and -again, and no -%s: the permission holds the rest", name))
		}
	}
	rejectEmptySlice([]string{label}, "-permit takes the label of a permission")
	if given["again"] {
		rejectEmptySlice([]string{again}, "-again takes the id of an earlier share of the permission")
	}
	sweepComparisons(s)
	l, err := s.Load()
	if err != nil {
		fail(err)
	}
	if l.ID == "" || l.Local == nil {
		fail(errors.New("only the person shares: this copy has no personal key"))
	}
	// The order: a frozen identity, then a missing folder, then terms that
	// are not in force.
	if l.IsFrozen() {
		warnFrozen(l)
		os.Exit(4)
	}
	var p *core.Permit
	permits := readPermits(s)
	switch found := findPermit(permits, label); len(found) {
	case 0:
		if why := unreadableFile(permits); why != "" {
			fail(errors.New("nothing was shared: " + why))
		}
		fail(fmt.Errorf("nothing was shared: no permission has the label %s. bean permit show lists them", label))
	case 1:
		p = found[0]
	default:
		fail(fmt.Errorf("nothing was shared: two permissions have the label %s", label))
	}
	t := p.Terms
	// Terms that do not pass their tag are not trusted for a folder either.
	if p.Problem != "" || p.Unverified {
		why := p.Problem
		if p.Unverified {
			why = "it is stopped, and its terms do not pass their tag"
		}
		fail(fmt.Errorf("nothing was shared: the permission of series %s is not in force: %s", p.Series, why))
	}
	if err := permitFolder(t.Out); err != nil {
		fail(fmt.Errorf("nothing was shared: %w", err))
	}
	to, err := bundle.ParseAddress(t.Address)
	if !p.InForce() {
		next := "Make it again to resume it"
		if !bundle.IsHybrid(to) {
			next = "Use a new address, label and folder. See step 8 of UPGRADING.md"
		}
		fail(fmt.Errorf("nothing was shared: your permission for %s is not in force: it is stopped. %s", t.Label, next))
	}
	if err != nil {
		fail(fmt.Errorf("nothing was shared: the address of the permission does not read: %w", err))
	}
	if !bundle.IsHybrid(to) {
		fail(fmt.Errorf("nothing was shared: the permission for %s names an address of the old kind, and a standing permission never seals that way. Ask the reader for a new address. Then see step 8 of UPGRADING.md", t.Label))
	}
	deleted := deletedByPerson(l)
	pk := pickForPermit(l, deleted, t, p.Series)
	// What the person named, and what an earlier share of this series
	// listed. A named record goes on the path of a share by id.
	named := map[string]*core.Record{}
	origin := map[string]string{} // why a named record is in the list
	var leftOut []string
	name := func(r *core.Record) {
		if why := notShareable(l, deleted, r); why != "" {
			fail(fmt.Errorf("nothing was shared: %s cannot be shared: %s", r.ID[7:19], why))
		}
		if len(r.Blobs) > 0 {
			fail(fmt.Errorf("nothing was shared: %s keeps a file, and a file goes under no permission. Share it with bean share and its id", r.ID[7:19]))
		}
		named[r.ID] = r
		origin[r.ID] = "you named it"
	}
	for _, id := range pos {
		r, err := l.Resolve(id)
		if err != nil {
			fail(err)
		}
		name(r)
	}
	if given["again"] {
		r, err := l.Resolve(again)
		if err != nil {
			fail(err)
		}
		if cs, _ := r.Context["series"].(string); r.Type != bundle.ShareType || r.Author != l.ID || cs != p.Series {
			fail(fmt.Errorf("nothing was shared: -again takes a share of your permission for %s, and %s is not one", t.Label, r.ID[7:19]))
		}
		if state, path := fileState(p.Outs, r.ID); state == "waiting" || state == "sent" {
			fail(fmt.Errorf("nothing was shared: the package of %s is there, %s: send that file again, and make no new one", r.ID[7:19], path))
		}
		for _, id := range listedBy(r) {
			rec := l.Report.Records[id]
			switch {
			case rec == nil:
				leftOut = append(leftOut, fmt.Sprintf("  not shared: %s of that share: it is not in this log", id[7:19]))
			case notShareable(l, deleted, rec) != "":
				leftOut = append(leftOut, notSharedLine(l, rec, "that share listed it, and it cannot be shared now: "+notShareable(l, deleted, rec)))
			case len(rec.Blobs) > 0:
				leftOut = append(leftOut, notSharedLine(l, rec, "it keeps a file, and a file goes under no permission"))
			case !coveredByTerms(rec, t):
				leftOut = append(leftOut, notSharedLine(l, rec, "it is outside the terms of today. Name it by its id to share it"))
			case rec.Author != l.ID && l.FileLabels()[rec.Author] == "":
				leftOut = append(leftOut, notSharedLine(l, rec, "a key that is no paired agent of yours signed it. Name it by its id to share it"))
			default:
				named[id] = rec
				origin[id] = "again, from " + r.ID[7:19]
			}
		}
	}
	leftOut = append(leftOut, undelivered(pk.shares, p.Outs, t.Label, p.First, settledBy(l, deleted, t))...)
	// The oldest that fit one share record go now. The rest wait.
	going := maps.Clone(named)
	var all []*core.Record
	for _, r := range pk.waiting {
		if named[r.ID] == nil {
			all = append(all, r)
		}
	}
	proofAll, _ := shareProof(l, append(slices.Collect(maps.Values(named)), all...))
	room := max(0, maxPermitIDs(len(proofAll), note)-len(named))
	later := 0
	if len(all) > room {
		all, later = all[:room], len(all)-room
	}
	for _, r := range all {
		going[r.ID] = r
	}
	if len(going) == 0 {
		fmt.Printf("nothing new for %s: no record waits under the permission, and you named none\n", t.Label)
		for _, line := range append(leftOut, undatedLines(l, pk)...) {
			fmt.Println(strings.TrimSpace(line))
		}
		return
	}
	if !isTerminal(os.Stdin) || !isTerminal(os.Stderr) {
		fail(errors.New("nothing was shared: bean share -permit needs a terminal. Run it yourself: you read each package before it leaves, and -yes does not go with -permit"))
	}
	leftOut = append(leftOut, undatedLines(l, pk)...)
	aboutLines, _ := aboutNotShared(l, deleted, going, pk.held)
	leftOut = append(leftOut, aboutLines...)
	if pk.keepsFile > 0 {
		leftOut = append(leftOut, fmt.Sprintf("  not shared: %d records of these types that keep a file. A file goes under no permission: share such a record with bean share and its id.", pk.keepsFile))
	}
	if later > 0 {
		leftOut = append(leftOut, fmt.Sprintf("  not shared now: %d more records, which do not fit one share record. They wait for the next run.", later))
	}
	shared := slices.Collect(maps.Values(going))
	sort.Slice(shared, func(i, j int) bool {
		wi, wj := core.When(shared[i]), core.When(shared[j])
		if !wi.Equal(wj) {
			return wi.Before(wj)
		}
		return shared[i].ID < shared[j].ID
	})
	marks := map[string]string{}
	// A record that the person named, or that -again names, can lie outside
	// the terms that the review states: its row says why it is there.
	for id, why := range origin {
		marks[id] = "  (" + why + ")"
	}
	for _, r := range shared {
		for _, target := range r.Targets("supersedes") {
			if pk.held[target] != "" {
				marks[r.ID] = "  (corrects " + target[7:19] + ", which went under this permission)"
			}
		}
	}
	proof, pairings := shareProof(l, shared)
	// An answer typed before the person saw the list does not count: the
	// review is their one look at each field.
	flushInput(os.Stdin.Fd())
	stdin := bufio.NewReader(os.Stdin)
	w := os.Stderr
	fmt.Fprintf(w, "Under your permission for %s: records of the types %s, observed at or after %s.\n", t.Label, strings.Join(t.Types, ", "), t.Since)
	fmt.Fprintf(w, "The address words of its address, for you to know: %s\n", bundle.AddressWords(t.Address))
	counts, agents := map[string]int{}, map[string]int{}
	for _, r := range shared {
		counts[r.Type]++
		if r.Author != l.ID {
			agents[signerText(l, r)]++
		}
	}
	var parts []string
	for _, typ := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%s %d", typ, counts[typ]))
	}
	fmt.Fprintf(w, "By type: %s.\n", strings.Join(parts, ", "))
	for _, who := range slices.Sorted(maps.Keys(agents)) {
		fmt.Fprintf(w, "Signed by %s: %d of them.\n", who, agents[who])
	}
	c := shareChoice{deleted: deleted, chosen: going, broughtBy: map[string]string{}, leftOut: leftOut, shared: shared, distinct: map[string]bool{}, proof: proof, pairings: pairings, marks: marks,
		keyLines: permitKeyLines(p.Made),
		hint:     "To leave a record out, answer n: nothing goes, and it all waits for the next run. To keep a record from waiting: make the permission again with narrower types or a later start, delete the record, or unpair the agent that signed it. Or stop the permission."}
	before := map[string]bool{}
	for _, sh := range pk.shares {
		before[sh.ID] = true
	}
	paired := l.FileLabels() // the agents paired when the person saw the list
	// A signal before the share record goes in ends bean, and removes the
	// empty file. From then on it waits: the share runs to its end.
	var mu sync.Mutex
	begun, partPath := false, ""
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, importSignals...)
	defer signal.Stop(sig)
	go func() {
		got := <-sig
		mu.Lock()
		if begun {
			mu.Unlock()
			// The share record is in the log: bean writes the package to
			// its end. A second signal ends bean all the same, as for a
			// write that hangs, and can leave a part of the package.
			fmt.Fprintf(os.Stderr, "\nbean: %s: the share record is in your log, and bean finishes the share. A second signal ends bean, and can leave a part of the package: bean permit show names it.\n", got)
			signal.Stop(sig)
			return
		}
		if partPath != "" {
			os.Remove(partPath)
		}
		fmt.Fprintf(os.Stderr, "\nbean: stopped by %s; nothing was shared\n", got)
		code := 1
		if n, ok := got.(syscall.Signal); ok {
			code = 128 + int(n)
		}
		os.Exit(code)
	}()
	begin := func() {
		mu.Lock()
		begun = true
		mu.Unlock()
	}
	l = reviewShare(s, l, c, t.Out, false, true, true, false, note, stdin)
	var ids, proofIDs []any
	for _, r := range shared {
		ids = append(ids, r.ID)
	}
	for _, r := range proof {
		proofIDs = append(proofIDs, r.ID)
	}
	ctx := map[string]any{"records": ids, "proof": proofIDs, "seal": bundle.SealRecipient, "wrap": bundle.WrapName(to), "series": p.Series}
	if note != "" {
		ctx["note"] = note
	}
	line := shareRecordLine(s, len(shared), ctx)
	if len(line) > core.MaxRecordSize-4096 {
		fail(fmt.Errorf("nothing was shared: %d records are too many for one share", len(shared)))
	}
	shareID, shareBytes, err := s.SignPartial(line)
	if err != nil {
		fail(err)
	}
	final := filepath.Join(t.Out, strings.TrimPrefix(shareID, "sha256:")+".bean")
	bundleFiles := map[string][]byte{core.PathOf(shareID): shareBytes, "README.txt": []byte(bundleReadme)}
	for _, r := range append(slices.Clone(shared), proof...) {
		bundleFiles[core.PathOf(r.ID)] = r.Bytes
	}
	data, err := sealPackageTo(final, bundleFiles, to, false, func(in bundle.Input) bool { return bundle.Check(in).OK })
	if err != nil {
		fail(fmt.Errorf("nothing was shared: %w", err))
	}
	mu.Lock()
	partPath = final + ".part"
	part, err := os.OpenFile(partPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		partPath = "" // not ours to remove
	}
	mu.Unlock()
	if err != nil {
		fail(fmt.Errorf("nothing was shared: %w", err))
	}
	check := func(now *core.Loaded) error {
		// What the person deleted, and the agents that they unpaired, while
		// they decided: read again.
		deleted := deletedByPerson(now)
		mine := now.FileLabels()
		for _, sh := range seriesShares(now, p.Series) {
			if !before[sh.ID] {
				return errors.New("another share under this permission was made while you decided")
			}
		}
		for _, r := range shared {
			if rec := now.Report.Records[r.ID]; rec == nil || notShareable(now, deleted, rec) != "" {
				return fmt.Errorf("%s changed while you decided", r.ID[7:19])
			}
			if paired[r.Author] != "" && mine[r.Author] == "" && named[r.ID] == nil {
				return fmt.Errorf("you unpaired the agent that signed %s while you decided", r.ID[7:19])
			}
		}
		return nil
	}
	err = s.FinishPermitShare(p.Series, p.Last, check, begin, shareID, shareBytes, part, data, final)
	var after *core.PermitWriteError
	switch {
	case errors.As(err, &after) && after.InPlace:
		fail(fmt.Errorf("the package is in place, %s, and the share record is in your log: %s. Its folder may not be synced to the disk", final, after.Err))
	case errors.Is(err, core.ErrNameTaken):
		os.Remove(partPath)
		fail(fmt.Errorf("%s. Your log holds the share record, %s, and bean wrote no package. Send nothing of that file: delete it, then make the package with bean share -permit %s -again %s", after.Err, shareID, shellWord(t.Label), shareID[7:19]))
	case errors.As(err, &after):
		gone := "bean removed the file"
		if os.Remove(partPath) != nil {
			gone = "bean could not remove it: delete " + partPath
		}
		fail(fmt.Errorf("the package was not written whole: %s. Your log holds its share record, %s. A part of such a file can open with the reader's key, and %s. To make the package again, run bean share -permit %s -again %s", after.Err, shareID, gone, shellWord(t.Label), shareID[7:19]))
	case errors.Is(err, core.ErrPermitChanged) && s.ReadPermit(p.Series).Stopped:
		part.Close()
		os.Remove(partPath)
		fail(fmt.Errorf("nothing was shared: the permission for %s was stopped while you decided", t.Label))
	case err != nil:
		part.Close()
		os.Remove(partPath)
		fail(fmt.Errorf("nothing was shared: %w", err))
	}
	fmt.Printf("shared %d records in %s\n", len(shared), final)
	fmt.Printf("share record %s\n", shareID)
	fmt.Println(bundle.WrapLine(bundle.WrapName(to)))
	if later > 0 {
		fmt.Printf("%d more records wait: run bean share -permit %s again\n", later, shellWord(t.Label))
	}
	fmt.Println("The package waits in the folder of the permission. Its name is the id of its share record: your delivery tool sends it. After the tool says that it went, your assistant moves it into sent, beside it.")
	fmt.Println("\nYour identity words, which are not a secret. Give them to the reader yourself, by another way than the package or the assistant that carries it:\n  " + core.IDWords(l.ID))
	fmt.Println("Your identity id in full, which -signer also takes, and which no other identity shares:\n  " + l.ID)
	fmt.Println("The key that signed, which the reader's check shows:\n  " + l.Local.Signer.Public() + "\nTell the reader to note it once, by another way than the package or the assistant that carries it. A package that another key signed means that you changed your key, or that someone holds an old one: then the reader asks you. If you change your key because it was stolen, tell the reader the new key by another way: until then a package of the stolen key looks right to them.")
	fmt.Println("The reader checks the package with bean check-bundle -key <their key file> -signer \"<your identity words>\" <the file>, with no share id.")
	fmt.Println("To pin one share, send the reader its whole id yourself, by another way than the package or the assistant that carries it: then -share <id> refuses any other.")
	fmt.Println("That check shows that your identity signed, and not which share it is. It passes any share that you ever signed: an older one, and one for another reader. It also passes one that someone who holds a key that you retired makes today, with values that you never wrote.")
}
