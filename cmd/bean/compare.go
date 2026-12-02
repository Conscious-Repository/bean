package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/nhanes"
	"github.com/Conscious-Repository/bean/internal/pack"
	"github.com/Conscious-Repository/bean/internal/xpt"
	"unicode/utf8"
)

// bean compare sets a reading against public reference data: where the
// value lies among the people of an NHANES cohort that the person states,
// by sex and age and by any further rule over the survey's variables
// (ethnicity, body measures, a day's food). It is not part of the core: it
// reads records, and with -save it appends ordinary signed claims.
// docs/COMPARE.md has the method.
//
// It describes a position in a sample. It does not diagnose, flag or advise.

const (
	// compareType is the type of a saved comparison, and compareSystem its
	// source.system.
	compareType   = "comparison.percentile"
	compareSystem = "bean-compare"
)

// The caveats of a comparison with NHANES. Every one has the first three.
// The texts are part of the saved claim, and tools/compare/reproduce.py
// holds the same texts: a test keeps the two equal.
const (
	caveatMethod     = nhanes.CaveatLab
	caveatPopulation = nhanes.CaveatPopulation
	caveatCohort     = pack.CaveatCohort
	caveatTopAge     = nhanes.CaveatTopAge
	caveatSmall      = pack.CaveatSmall
	caveatUnknown    = nhanes.CaveatUnknown
	caveatAuthor     = pack.CaveatAuthor
)

// comparison is one row of the output.
type comparison struct {
	reading *core.Record
	analyte nhanes.Analyte
	// refused says in a few words why there is no result, and help in
	// sentences what to do about it, when there is something to do.
	refused  string
	help     []string
	unmapped bool   // bean has no reference data for the type
	by       string // who signed the reading, when not the person
	result   nhanes.Result
	caveats  []string
	stated   int        // with a pack: how many of the caveats, from the first, the pack states
	files    []*refFile // the analyte's file, the demographics file, then each rule's file
	measure  string     // with a pack: the id of the pack's measure
	against  string     // with a pack: the reading's type and unit, and the measure's label
	// With a pack and no -cohort: the row's own cohort, and how many of
	// the stated caveats, the last ones, are that cohort's.
	cohort        string
	cohortCaveats int
}

// refFile is a kept NHANES file.
type refFile struct {
	record   *core.Record
	dataset  string
	digest   string
	onRecord bool // its SHA-256 is the one on record
	file     *xpt.File
}

func cmdCompare(s *core.Store, args []string) {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sex := fs.String("sex", "", "male or female")
	age := fs.String("age", "", "age range in years, for example 30-39")
	unknown := fs.Bool("unknown-files", false, "also use a kept file whose SHA-256 is not the one on record")
	var where multiFlag
	fs.Var(&where, "where", "a further rule, <DATASET>.<VARIABLE>=<value> or =<from>-<to>; may repeat")
	typ := fs.String("type", "", "compare every current reading of this type, or prefix ending in *")
	save := fs.Bool("save", false, "keep each comparison as a signed record")
	packPath := fs.String("pack", "", "compare with a reference pack: a file")
	packCohort := fs.String("cohort", "", "with -pack: a cohort of the pack's menu")
	unknownPack := fs.Bool("unknown-pack", false, "with -pack: also compare with a pack that bean has no record of")
	var acceptPacks multiFlag
	fs.Var(&acceptPacks, "accept-pack", "with -pack: use a pack that bean has no record of when its SHA-256 is this one")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		usage()
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	// Empty -pack or -cohort, as from an unset shell variable, must not
	// silently change mode (e.g., to NHANES files or person.sex/person.birth).
	if given["pack"] && *packPath == "" {
		badArg(errors.New("-pack names a pack file" + emptyValue))
	}
	if given["cohort"] && *packCohort == "" {
		badArg(errors.New("-cohort names a cohort of the pack's menu" + emptyValue))
	}
	// An empty -accept-pack, as from a variable that is not set, must not
	// read as no flag.
	accepted := len(acceptPacks) > 0
	acceptPack := ""
	if accepted {
		acceptPack = acceptPacks[0]
	}
	if *packPath != "" {
		if *sex != "" || *age != "" || len(where) > 0 || *unknown {
			badArg(errors.New("with -pack, name a cohort of the pack's menu with -cohort: -sex, -age, -where and -unknown-files are for the files"))
		}
		// The value names one pack: a typo must not read as a pack that
		// differs. One flag is enough, and two would leave one unused.
		// So a second value is an error of use too (DECISIONS 354).
		if len(acceptPacks) > 1 {
			badArg(errors.New("-accept-pack names the one pack of -pack: pass it once"))
		}
		if accepted && !pack.IsDigest(acceptPack) {
			badArg(fmt.Errorf("-accept-pack takes the SHA-256 of a pack: 64 hex digits in lower case, with no prefix, not %q", acceptPack))
		}
		if accepted && *unknownPack {
			badArg(errors.New("pass -accept-pack or -unknown-pack, not both"))
		}
		comparePack(s, *packPath, *packCohort, *typ, pos, *save, *unknownPack, acceptPack)
		return
	}
	if *packCohort != "" || *unknownPack || accepted {
		badArg(errors.New("-cohort, -accept-pack and -unknown-pack go with -pack: give the file of the pack with -pack"))
	}
	if (len(pos) == 0) == (*typ == "") {
		usage()
	}
	cohort, err := parseCohort(*sex, *age, where)
	if err != nil {
		badArg(err)
	}
	if !hasLog(s) {
		fail(core.ErrNotInitialized)
	}
	readings, l := compareReadings(s, *typ, pos)
	files := map[string]*refFile{}
	labels := l.PairedLabels()
	var rows []comparison
	for _, r := range readings {
		c := compareOne(s, l, files, *unknown, r, cohort)
		// A reading that someone else signed is marked as in bean ls, and
		// the comparison says so: the person did not write its value.
		if c.by = byText(r, l.ID, labels); c.by != "" && c.refused == "" {
			c.caveats = append(c.caveats, caveatAuthor)
		}
		rows = append(rows, c)
	}
	printComparisons(os.Stdout, rows, fmt.Sprintf("Compared with NHANES %s: %s.", nhanes.Years, cohort), comparable(), *typ == "", false)
	var claims []map[string]any
	for _, c := range rows {
		if c.refused == "" {
			claims = append(claims, comparisonRecord(c, cohort))
		}
	}
	saveComparisons(s, l, claims, *save, "the public files")
}

// claimKey is what makes two saved comparisons the same claim: everything
// that a comparison states. A claim with the same inputs and another
// value, or about one record more, is another claim: it is not deleted as
// one that was saved twice, and a check of it shows that it does not
// compute.
func claimKey(raw map[string]any) string {
	times, _ := raw["times"].(map[string]any)
	return string(core.Canonical(map[string]any{
		"type": raw["type"], "value": raw["value"], "refs": raw["refs"], "observed": times["observed"], "context": raw["context"],
	}))
}

// compareReadings returns the readings to compare: every current reading
// of a type, or the records named by id.
func compareReadings(s *core.Store, typ string, pos []string) ([]*core.Record, *core.Loaded) {
	// A comparison whose reading was corrected or deleted meanwhile, on
	// this machine or another, goes before anything is shown.
	sweepComparisons(s)
	recs, l, err := s.List(core.Filter{Type: typ})
	if err != nil {
		fail(err)
	}
	if l.ID == "" {
		fail(core.ErrNotInitialized)
	}
	var readings []*core.Record
	if typ != "" {
		for _, r := range recs {
			if r.Subject == l.ID && !strings.HasPrefix(r.Type, "comparison.") && r.Type != nhanes.FileType && r.Value["blob"] == nil {
				readings = append(readings, r)
			}
		}
		if len(readings) == 0 {
			fail(fmt.Errorf("no current reading of type %s. Add one first with bean add <type> <value> -unit <unit>, for example: bean add lab.cholesterol-total 187 -unit mg/dL. bean ls shows what the log holds", typ))
		}
	}
	for _, id := range pos {
		r, err := l.Resolve(id)
		if err != nil {
			fail(err)
		}
		if !l.Current(r.ID) || r.Subject != l.ID {
			fail(fmt.Errorf("%s is not a current record about you: it is %s", r.ID, l.Status(r.ID)))
		}
		readings = append(readings, r)
	}
	return readings, l
}

// endComparisons stops after the table when the log is frozen, or when no
// reading was compared.
func endComparisons(l *core.Loaded, compared int) {
	if warnFrozen(l) {
		os.Exit(4)
	}
	if compared == 0 {
		fail(errors.New("nothing could be compared"))
	}
}

// saveComparisons ends a comparison: it stops if nothing was compared, and
// with save it signs each claim that the log does not hold yet. with names
// what, together with a claim, gives the reading's value away.
func saveComparisons(s *core.Store, l *core.Loaded, claims []map[string]any, save bool, with string) {
	endComparisons(l, len(claims))
	if !save {
		fmt.Println("Not saved. Pass -save to keep these comparisons as signed records.")
		return
	}
	// The same inputs give the same claim, so one that the log already holds
	// is not saved twice. A comparison carries no import ref: it is not an
	// import, and a deleted one may be saved again when the person asks.
	have := map[string]bool{}
	for id, r := range l.Report.Records {
		if r.Type == compareType && r.Author == l.ID && l.Current(id) {
			have[claimKey(r.Raw)] = true
		}
	}
	var in bytes.Buffer
	already := 0
	for _, rec := range claims {
		if key := claimKey(rec); have[key] {
			already++
			continue
		} else {
			have[key] = true
		}
		in.Write(core.Canonical(rec))
		in.WriteByte('\n')
	}
	res, err := s.Append(&in)
	if err != nil {
		fail(err)
	}
	for _, id := range res.IDs {
		fmt.Println("saved", id)
	}
	if res.Added > 0 {
		fmt.Printf("Each saved comparison states the cohort you chose and, with %s, gives the reading's value away, in a record anyone with the log or a share of it can read.\n", with)
	}
	fmt.Printf("added %d, already there %d\n", res.Added, already)
	// Another save at the same moment may have added the same claim.
	if res.Added > 0 {
		sweepComparisons(s)
	}
}

// parseCohort reads -sex, -age and each -where. Sex and age are required:
// bean does not know them, and never guesses a cohort.
func parseCohort(sex, age string, where []string) (nhanes.Cohort, error) {
	var c nhanes.Cohort
	if sex == "" || age == "" {
		return c, errors.New("not comparable without a cohort: give -sex male|female and -age <from>-<to>, for example -sex female -age 30-39")
	}
	lo, hi, ok := strings.Cut(age, "-")
	ageMin, err1 := strconv.Atoi(lo)
	ageMax, err2 := strconv.Atoi(hi)
	if !ok || err1 != nil || err2 != nil || lo != strconv.Itoa(ageMin) || hi != strconv.Itoa(ageMax) {
		return c, fmt.Errorf("bad -age %q: use a range of years, <from>-<to>. For someone of 35, try 30-39", age)
	}
	c, err := nhanes.NewCohort(sex, ageMin, ageMax)
	if err != nil {
		return c, err
	}
	for _, w := range where {
		m := wherePattern.FindStringSubmatch(w)
		if m == nil {
			return c, fmt.Errorf("bad -where %q: use <DATASET>.<VARIABLE>=<value> or =<from>-<to>, for example BMX_J.BMXBMI=20-27", w)
		}
		r := nhanes.Rule{Dataset: m[1], Variable: m[2]}
		r.Min, _ = strconv.ParseFloat(m[3], 64)
		r.Max = r.Min
		if m[4] != "" {
			r.Max, _ = strconv.ParseFloat(m[4], 64)
		}
		c.Rules = append(c.Rules, r)
	}
	return c, c.Check()
}

// wherePattern is a rule: a data set, a variable, and a number or a range
// of two numbers. NHANES has no negative values a rule would name.
var wherePattern = regexp.MustCompile(`^([A-Z][A-Z0-9_]{0,7})\.([A-Z][A-Z0-9_]{0,7})=([0-9]{1,9}(?:\.[0-9]{1,6})?)(?:-([0-9]{1,9}(?:\.[0-9]{1,6})?))?$`)

// compareOne compares one reading, or says why not. files caches the
// reference files by data set.
func compareOne(s *core.Store, l *core.Loaded, files map[string]*refFile, allowUnknown bool, r *core.Record, cohort nhanes.Cohort) comparison {
	c := comparison{reading: r}
	v, isNumber := r.Value["n"].(float64)
	unit, _ := r.Value["unit"].(string)
	a, ok, units := nhanes.AnalyteFor(r.Type, unit)
	switch {
	case len(units) == 0:
		c.refused, c.unmapped = "no reference data for this type", true
		return c
	case !isNumber:
		c.refused = "the reading is not a number"
		return c
	case !ok:
		c.refused = fmt.Sprintf("the reading is in %q, and bean compares this type only in %s", unit, strings.Join(units, " or "))
		return c
	}
	c.analyte = a
	// Every file it needs, so that one run names all that are missing.
	parsed := map[string]*xpt.File{}
	var missing, help []string
	for _, name := range append([]string{a.Dataset, nhanes.Demo}, cohort.Datasets()...) {
		if parsed[name] != nil || slices.Contains(missing, name) {
			continue
		}
		f, why := referenceFile(s, l, files, allowUnknown, name)
		if f == nil {
			missing, help = append(missing, name), append(help, why)
			continue
		}
		parsed[name] = f.file
		c.files = append(c.files, f)
	}
	if len(missing) > 0 {
		c.refused, c.help = "needs "+strings.Join(missing, ", "), help
		return c
	}
	res, err := nhanes.Compare(parsed, a, cohort, v)
	c.result = res
	if errors.Is(err, nhanes.ErrSmall) {
		c.refused = fmt.Sprintf("fewer than %d people", nhanes.MinN)
		c.help = []string{fmt.Sprintf("bean gives no number for a cohort of fewer than %d people. Widen a range or drop a rule.", nhanes.MinN)}
		return c
	}
	if err != nil {
		c.refused = err.Error()
		return c
	}
	c.caveats = []string{caveatMethod, caveatPopulation, caveatCohort}
	if cohort.TopAge() {
		c.caveats = append(c.caveats, caveatTopAge)
	}
	for _, d := range cohort.Datasets() {
		if text := nhanes.CohortFiles[d].Reason; text != "" {
			c.caveats = append(c.caveats, text)
		}
	}
	if res.N < nhanes.SmallN {
		c.caveats = append(c.caveats, fmt.Sprintf(caveatSmall, nhanes.SmallN))
	}
	for _, f := range c.files {
		if !f.onRecord {
			c.caveats = append(c.caveats, fmt.Sprintf(caveatUnknown, f.dataset))
		}
	}
	return c
}

// referenceFile finds the person's kept copy of an NHANES file, reads it
// back, checks it against the SHA-256 in its record, and parses it. It
// takes the copy whose SHA-256 is the one on record. Another copy may be a
// download that was cut short, which reads as a smaller file and gives
// another number: it is used only with -unknown-files, and only when it is
// the one such copy. Without a file it returns what to do.
func referenceFile(s *core.Store, l *core.Loaded, files map[string]*refFile, allowUnknown bool, dataset string) (*refFile, string) {
	if f := files[dataset]; f != nil {
		return f, ""
	}
	var known, others []*core.Record
	for _, id := range slices.Sorted(maps.Keys(l.Report.Records)) {
		r := l.Report.Records[id]
		if r.Type != nhanes.FileType || r.Source.System != nhanes.System || r.Author != l.ID || r.Subject != l.ID || !l.Current(id) || r.Context["dataset"] != dataset {
			continue
		}
		if r.Context["sha256"] == nhanes.Known[dataset] {
			known = append(known, r)
		} else {
			others = append(others, r)
		}
	}
	get := fmt.Sprintf("Download %s%s.xpt and run bean import nhanes on it.", nhanes.URL, dataset)
	var r *core.Record
	switch {
	case len(known) > 0:
		r = known[0]
	case len(others) == 0:
		return nil, "The log does not keep " + dataset + ". " + get
	case !allowUnknown:
		return nil, fmt.Sprintf("The kept copy of %s is not the file on record (its SHA-256 is %v): it may be cut short or changed. %s Or pass -unknown-files to use this copy.", dataset, others[0].Context["sha256"], get)
	case len(others) > 1:
		return nil, fmt.Sprintf("The log keeps %d copies of %s that are not the file on record, and bean cannot choose.", len(others), dataset)
	default:
		r = others[0]
	}
	blob, _ := r.Value["blob"].(string)
	digest, _ := r.Context["sha256"].(string)
	data, err := s.GetBlob(blob)
	if err != nil {
		return nil, fmt.Sprintf("The kept copy of %s cannot be read: %s", dataset, err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != digest {
		return nil, "The kept copy of " + dataset + " no longer matches its record."
	}
	x, err := xpt.Parse(data)
	if err != nil || x.Dataset != dataset {
		return nil, fmt.Sprintf("The kept copy of %s does not read as that file (%v).", dataset, err)
	}
	f := &refFile{record: r, dataset: dataset, digest: digest, onRecord: digest == nhanes.Known[dataset], file: x}
	files[dataset] = f
	return f, ""
}

// readingGone reports a reading that the person corrected or deleted: one
// that a record supersedes, a tombstone names, or this copy hides. A reading
// that only became a duplicate of another copy's same reading is not gone,
// and one this copy has never seen may not have arrived yet.
func readingGone(l *core.Loaded, deleted map[string]bool, id string) bool {
	return deleted[id] || l.Hidden[id] || len(l.Report.Superseded[id]) > 0 || l.Report.KeptSuperseded[id]
}

// deletedByPerson returns the target of each of the person's tombstones. A
// target that is already erased is in no other list.
func deletedByPerson(l *core.Loaded) map[string]bool {
	deleted := map[string]bool{}
	for _, r := range l.Report.Records {
		if r.Type == "bean.tombstone" && r.Author == l.ID && r.Subject == l.ID && (l.Report.Valid[r.ID] || l.Report.Held[r.ID]) {
			for _, target := range r.Targets("purges") {
				deleted[target] = true
			}
		}
	}
	return deleted
}

// staleComparison reports a saved comparison whose reading is gone.
func staleComparison(l *core.Loaded, deleted map[string]bool, r *core.Record) bool {
	reading, _ := r.Context["reading"].(string)
	return strings.HasPrefix(r.Type, "comparison.") && readingGone(l, deleted, reading)
}

// sweepComparisons deletes the person's saved comparisons whose reading is
// no longer current: corrected, or deleted. A comparison is derived from one
// reading, and its result gives that reading's value away to anyone with the
// public files, so it must not outlive it. The deletion is a record, so
// every copy and every reader obeys it. It can be computed again from the
// reading that replaced it. A comparison whose reading this copy has never
// seen is left alone: the reading may not have arrived yet. It also keeps
// one of each comparison that was saved more than once.
func sweepComparisons(s *core.Store) {
	l, err := s.Load()
	if err != nil || l.ID == "" || l.Local == nil || l.IsTooNew() || l.IsFrozen() {
		return
	}
	deleted := deletedByPerson(l)
	// The same claim saved twice is kept once, under its lowest id. Two
	// saves at one moment each see a log without the other's record, and
	// two copies that each saved it meet at a sync.
	var stale, twice []string
	seen := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(l.Report.Records)) {
		r := l.Report.Records[id]
		if r.Author != l.ID || r.Subject != l.ID || !l.Current(id) || !strings.HasPrefix(r.Type, "comparison.") {
			continue
		}
		if staleComparison(l, deleted, r) {
			stale = append(stale, id)
		} else if key := claimKey(r.Raw); seen[key] {
			twice = append(twice, id)
		} else {
			seen[key] = true
		}
	}
	if len(stale) > 0 {
		n, err := s.PurgeMany(stale, "its reading was corrected or deleted")
		if n > 0 {
			fmt.Fprintf(os.Stderr, "bean: deleted %d saved comparisons: their readings were corrected or deleted. Run bean compare again for the current readings\n", n)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "bean: a comparison of a reading that is gone could not be deleted: %s\n", safe(err.Error()))
		}
	}
	if len(twice) > 0 {
		n, err := s.PurgeMany(twice, "the same comparison is saved once")
		if n > 0 {
			fmt.Fprintf(os.Stderr, "bean: deleted %d saved comparisons that were saved twice; one of each stays\n", n)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "bean: a comparison that was saved twice could not be deleted: %s\n", safe(err.Error()))
		}
	}
}

// comparable lists the types that have reference data, each with the units
// a reading may be in, from the table of tests.
func comparable() string {
	var order []string
	units := map[string][]string{}
	for _, a := range nhanes.Analytes {
		if units[a.Type] == nil {
			order = append(order, a.Type)
		}
		units[a.Type] = append(units[a.Type], a.Unit)
	}
	for i, typ := range order {
		order[i] = typ + " (" + strings.Join(units[typ], " or ") + ")"
	}
	return strings.Join(order, ", ")
}

// quoted returns a text that a file states, as a quote. The file is a pack
// or a guide, and bean did not write its words. A backslash and a quote mark
// are escaped, so that no text ends its own quote. Other characters are
// written out as safe writes them. A quote is cut at 400 bytes, the most
// that a text of a pack holds: a guide has no such limit.
func quoted(text string) string {
	cut := ""
	if len(text) > 400 {
		n := 400
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text, cut = text[:n], " (cut at 400 bytes)"
	}
	return `"` + safe(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(text)) + `"` + cut
}

// percentileMeans is the line under every table of percentiles. bean
// says where a value lies, and never whether it is healthy.
const percentileMeans = "PERCENTILE is the weighted share of the cohort with a lower value, plus half of those with the same value. It says where a value lies in this sample, not whether it is healthy."

// printComparisons writes one row per reading: a result, or a few words on
// why there is none. What to do about a missing result, and the caveats, are
// said once below the table. Unless all is set, the readings of a type that
// bean has no reference data for are only named: with -type they are most of
// a lab report. With ownCohort each row shows the cohort that it was set
// against: the rows of one run can then differ in it. It returns the number
// of readings compared.
func printComparisons(w io.Writer, rows []comparison, head, known string, all, ownCohort bool) int {
	for _, line := range strings.Split(head, "\n") {
		fmt.Fprintln(w, safe(line))
	}
	// The table is shown only when it has a row.
	var table bytes.Buffer
	shown, compared := 0, 0
	tw := tabwriter.NewWriter(&table, 0, 0, 2, ' ', 0)
	// The COHORT column is there only when each row has its own.
	cohortHead := ""
	if ownCohort {
		cohortHead = "COHORT\t"
	}
	cohortCell := func(c comparison) string {
		switch {
		case !ownCohort:
			return ""
		case c.cohort == "":
			return "-\t"
		}
		return c.cohort + "\t"
	}
	fmt.Fprintln(tw, "DATE\tREADING\tVALUE\t"+cohortHead+"PERCENTILE\tLOWER\tSAME\tMIDDLE HALF\tMEDIAN\tN\tNOTE\tID")
	var caveats, help, unmapped, against []string
	once := func(list *[]string, text string) {
		if text != "" && !slices.Contains(*list, text) {
			*list = append(*list, text)
		}
	}
	// One draw's readings sit together: by the time they were taken, then
	// by type. The order of rows is left as it was given.
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b comparison) int {
		return cmp.Or(strings.Compare(observedStart(a.reading), observedStart(b.reading)), strings.Compare(a.reading.Type, b.reading.Type))
	})
	for _, c := range rows {
		r := c.reading
		when := safe(whenText(r))
		value := safe(strings.TrimSpace(valueText(r) + "  " + c.by))
		switch {
		case c.unmapped && !all:
			once(&unmapped, r.Type)
		case c.refused != "":
			n := "-"
			if c.result.N > 0 {
				n = strconv.Itoa(c.result.N)
			}
			shown++
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s-\t-\t-\t-\t-\t%s\tnot comparable: %s\t%s\n", when, r.Type, value, cohortCell(c), n, safe(c.refused), r.ID[7:19])
			for _, text := range c.help {
				once(&help, text)
			}
		default:
			compared++
			res := c.result
			var note []string
			if res.N < nhanes.SmallN {
				note = append(note, "small cohort")
			}
			for _, f := range c.files {
				if !f.onRecord {
					once(&note, "file not on record")
				}
			}
			// What the pack states is not bean's word, also when the words are bean's.
			if slices.Contains(c.caveats[c.stated:], pack.CaveatNotOnRecord) {
				note = append(note, "pack NOT on record")
			}
			shown++
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s%s\t%s%%\t%s%%\t%s to %s\t%s\t%d\t%s\t%s\n", when, r.Type, value, cohortCell(c),
				nhanes.Num(res.Percentile), nhanes.Num(res.Below), nhanes.Num(res.Equal), nhanes.Num(res.P25), nhanes.Num(res.P75), nhanes.Num(res.P50), res.N, strings.Join(note, ", "), r.ID[7:19])
			for i, text := range c.caveats {
				switch {
				case ownCohort && i < c.stated && i >= c.stated-c.cohortCaveats:
					// The rows differ in cohort, so a cohort's caveat names it.
					text = "the pack says of " + c.cohort + ": " + quoted(text)
				case i < c.stated:
					text = "the pack says: " + quoted(text)
				}
				once(&caveats, text)
			}
			once(&against, c.against)
		}
	}
	tw.Flush()
	if shown > 0 {
		w.Write(table.Bytes())
	}
	if len(rows) == 1 {
		fmt.Fprintf(w, "Compared %d of 1 selected reading.\n", compared)
	} else {
		fmt.Fprintf(w, "Compared %d of %d selected readings.\n", compared, len(rows))
	}
	// Which measure a reading is set against is the pack's claim, so it is
	// shown.
	if len(against) > 0 {
		fmt.Fprintln(w, "The pack sets each reading against one of its measures:")
		for _, text := range against {
			fmt.Fprintln(w, "  - "+safe(text))
		}
	}
	for _, text := range help {
		fmt.Fprintln(w, safe(text))
	}
	if len(unmapped) > 0 {
		slices.Sort(unmapped)
		types := "types"
		if len(unmapped) == 1 {
			types = "type"
		}
		fmt.Fprintf(w, "No reference data for %d other %s: %s.\n", len(unmapped), types, strings.Join(unmapped, ", "))
		// A type typed by hand may be one letter off a type bean compares.
		fmt.Fprintf(w, "These types have reference data, each in this unit: %s.\n", safe(known))
	}
	if len(caveats) > 0 {
		fmt.Fprintln(w, percentileMeans)
		fmt.Fprintln(w, "Read each number with these caveats:")
		for _, text := range caveats {
			fmt.Fprintln(w, "  - "+text)
		}
	}
	return compared
}

// comparisonRecord is the claim that -save signs: the result, what it was
// computed from, and how. It names the reading by id, a hash that pins its
// value. It does not copy the value, but the result gives it away to anyone
// with the files, so sweepComparisons keeps a comparison from outliving its
// reading. It holds nothing that a second implementation cannot check.
func comparisonRecord(c comparison, cohort nhanes.Cohort) map[string]any {
	refs := []any{map[string]any{"rel": "about", "id": c.reading.ID}}
	var files, caveats, rules []any
	for _, f := range c.files {
		refs = append(refs, map[string]any{"rel": "about", "id": f.record.ID})
		files = append(files, map[string]any{"dataset": f.dataset, "sha256": f.digest})
	}
	for _, text := range c.caveats {
		caveats = append(caveats, text)
	}
	// Each rule with the label its file gives the variable, so the claim
	// says in words what was selected.
	for _, r := range cohort.Rules {
		label := ""
		for _, f := range c.files {
			if v, ok := f.file.Variable(r.Variable); ok && f.dataset == r.Dataset {
				label = v.Label
			}
		}
		rules = append(rules, map[string]any{"dataset": r.Dataset, "variable": r.Variable, "label": label, "min": r.Min, "max": r.Max})
	}
	wd, wv := cohort.Weight()
	lv, _ := c.files[0].file.Variable(c.analyte.Variable)
	res := c.result
	return map[string]any{
		"type":   compareType,
		"value":  map[string]any{"n": res.Percentile, "unit": "{percentile}"},
		"times":  map[string]any{"observed": c.reading.Raw["times"].(map[string]any)["observed"]},
		"refs":   refs,
		"source": map[string]any{"system": compareSystem, "adapter": core.Adapter, "ref": nil},
		"context": map[string]any{
			"caveats": caveats,
			"reading": c.reading.ID,
			"reference": map[string]any{
				"system": nhanes.System, "cycle": nhanes.Years,
				"dataset": c.analyte.Dataset, "variable": c.analyte.Variable, "label": lv.Label,
				"weight": map[string]any{"dataset": wd, "variable": wv},
				"files":  files,
			},
			"cohort": map[string]any{"text": cohort.String(), "rules": rules},
			"method": map[string]any{"id": nhanes.MethodID, "version": nhanes.MethodVersion},
			"result": map[string]any{
				"n": float64(res.N), "percentile": res.Percentile, "below": res.Below, "equal": res.Equal,
				"p25": res.P25, "p50": res.P50, "p75": res.P75,
			},
		},
	}
}

// observedStart is a key that sorts readings by when they were taken: the
// observed start in UTC, or as written when it is not a full time. A reading
// with no time sorts first.
func observedStart(r *core.Record) string {
	obs, _ := r.Observed.(map[string]any)
	start, _ := obs["start"].(string)
	if t, err := time.Parse(time.RFC3339Nano, start); err == nil {
		return t.UTC().Format(time.RFC3339Nano)
	}
	return start
}
