package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/coverage"
	"github.com/Conscious-Repository/bean/internal/pack"
)

type coverageReport struct {
	Format        string             `json:"format"`
	Cohort        string             `json:"cohort"`
	Selection     coverage.Selection `json:"selection"`
	Total         int                `json:"total"`
	Counts        map[string]int     `json:"counts"`
	SourceCovered int                `json:"source_covered"`
	Rows          []coverage.Row     `json:"rows"`
	// Means says what a percentile is, also to a program that reads this.
	Means string `json:"percentile_means"`
}

func cmdCoverage(s *core.Store, args []string) {
	fs := flag.NewFlagSet("coverage", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("sources", "", "local source selection")
	assets := fs.String("assets", "", "folder of digest-named files")
	cohort := fs.String("cohort", "", "cohort for this replay")
	report := fs.String("report", "", "optional original lab report SHA-256")
	machine := fs.Bool("json", false, "write machine-readable replay")
	list := fs.Bool("list", false, "verify selected sources and list their packs, guides and cohorts (needs no log)")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) > 0 {
		usage()
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if !given["sources"] {
		usage()
	}
	if *path == "" {
		badArg(errors.New("-sources names a source selection file" + emptyValue))
	}
	if given["assets"] && *assets == "" {
		badArg(errors.New("-assets names a folder of digest-named files" + emptyValue))
	}
	if given["cohort"] && *cohort == "" {
		badArg(errors.New("-cohort names a cohort of the selected packs" + emptyValue))
	}
	if given["report"] && *report == "" {
		badArg(errors.New("-report takes a lowercase original report SHA-256" + emptyValue))
	}
	if *list && (given["cohort"] || given["report"] || *machine) {
		badArg(errors.New("-list verifies the selected sources and prints their menu: do not pass -cohort, -report or -json with it"))
	}
	if *report != "" && !pack.IsDigest(*report) {
		badArg(errors.New("-report takes a lowercase original report SHA-256"))
	}
	if *assets == "" {
		*assets = filepath.Dir(*path)
	}
	sources, err := coverage.Load(*path, *assets)
	if err != nil {
		fail(err)
	}
	if *list {
		printCoverageSources(*path, sources)
		return
	}
	if err := sources.CheckCohort(*cohort); err != nil {
		badArg(err)
	}
	if !hasLog(s) {
		fail(core.ErrNotInitialized)
	}
	records, l, err := s.List(core.Filter{Type: "lab.*"})
	if err != nil {
		fail(err)
	}
	if l.ID == "" {
		fail(core.ErrNotInitialized)
	}
	if warnFrozen(l) {
		os.Exit(4)
	}
	result := coverageReport{Format: "bean-coverage/1", Cohort: *cohort, Selection: sources.Selection, Means: percentileMeans,
		Counts: map[string]int{"placed": 0, "unmatched_numeric": 0, "bounded": 0, "unreported": 0, "text": 0, "other": 0}, Rows: []coverage.Row{}}
	for _, r := range records {
		if r.Subject != l.ID || r.Type == "lab.report" || r.Value["blob"] != nil {
			continue
		}
		if *report != "" && r.Context["report_sha256"] != *report {
			continue
		}
		row, err := sources.Replay(r, *cohort)
		if err != nil {
			fail(err)
		}
		result.Rows = append(result.Rows, row)
		result.Counts[row.Status]++
		if len(row.Matches) > 0 || len(row.References) > 0 {
			result.SourceCovered++
		}
	}
	result.Total = len(result.Rows)
	if *report != "" && result.Total == 0 {
		fail(errors.New("no current lab readings for this report digest"))
	}
	if *machine {
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			fail(err)
		}
		return
	}
	fmt.Printf("%d current lab readings. %d placed, %d other numeric, %d bounded, %d unreported, %d text, %d other. %d with a survey or assay source.\n",
		result.Total, result.Counts["placed"], result.Counts["unmatched_numeric"], result.Counts["bounded"], result.Counts["unreported"], result.Counts["text"], result.Counts["other"], result.SourceCovered)
	// A percentile is read with its caveats, as in bean compare. A line
	// names each by number, and the list follows the rows, each text once.
	// Several packs and guides can be in one replay. So a text that is not
	// bean's own is a quote, with the SHA-256 of the file that states it.
	// A quote is cut, so that one text of a guide cannot bury the caveats.
	var notes []string
	mark := func(text string) string {
		i := slices.Index(notes, text)
		if i < 0 {
			i = len(notes)
			notes = append(notes, text)
		}
		return fmt.Sprintf("[%d]", i+1)
	}
	quote := quoted
	placed := false
	for _, r := range result.Rows {
		parts := []string{safe(r.ID)}
		if test, _ := r.Facts["context.test"].(string); test != "" {
			parts = append(parts, safe(test))
		}
		parts = append(parts, safe(r.Type))
		if val := formatCoverageValue(r.Value); val != "" {
			parts = append(parts, safe(val))
		}
		fmt.Printf("\n%s  (%s)\n", strings.Join(parts, "  "), r.Status)
		for _, m := range r.Matches {
			fmt.Printf("  %s in %s: percentile %g, n=%d (median %g, 25th-75th %g-%g), by the pack %s, which names its source as %s\n",
				safe(m.Measure), safe(m.Cohort), m.Percentile, m.N, m.P50, m.P25, m.P75, m.SHA256, quote(m.Survey))
			var evidence []string
			for _, k := range slices.Sorted(maps.Keys(m.Evidence.Required)) {
				v := m.Evidence.Required[k]
				if v == nil {
					evidence = append(evidence, k+" omitted")
				} else {
					evidence = append(evidence, fmt.Sprintf("%s=%q", k, v))
				}
			}
			fmt.Println("  Matched", safe(strings.Join(evidence, ", ")))
			if m.Review != "" {
				fmt.Println("  Review that your selection names:", quote(m.Review))
			}
			// A placement always has a caveat: that the person chose the cohort.
			var marks []string
			for i, text := range m.Caveats {
				if i < m.FromPack {
					text = fmt.Sprintf("the pack %s says: %s", m.SHA256, quote(text))
				}
				marks = append(marks, mark(text))
			}
			placed = true
			fmt.Println("  Caveats", strings.Join(marks, " "))
		}
		if len(r.Matches) == 0 {
			fmt.Println(" ", safe(r.Reason))
			if r.Status == "unmatched_numeric" {
				for _, d := range r.Declines {
					if len(d.Rules) == 0 {
						fmt.Println(" ", d.SHA256, safe(d.Reason))
						continue
					}
					for _, rule := range d.Rules {
						var fields []string
						for _, k := range rule.Different {
							want := rule.Required[k]
							if want == nil {
								fields = append(fields, k+" must be omitted")
								continue
							}
							got, ok := r.Facts[k]
							if !ok {
								fields = append(fields, fmt.Sprintf("%s needs %q (missing)", k, want))
							} else {
								fields = append(fields, fmt.Sprintf("%s needs %q (observed %v)", k, want, got))
							}
						}
						fmt.Printf("  %s %s: %s\n", d.SHA256, safe(rule.Measure), safe(strings.Join(fields, ", ")))
					}
				}
			}
		}
		// An assay guide is a file that someone published. The publisher's
		// name is the file's own word, and so are the title and the address.
		for _, ref := range r.References {
			fmt.Printf("  Lab documentation in the guide %s, which names its publisher as %s: %s %s\n", ref.SHA256, quote(ref.Publisher), quote(ref.Title), quote(ref.URL))
			fmt.Println("    The guide's words:", mark(fmt.Sprintf("the guide %s says: %s", ref.SHA256, quote(ref.Limit))))
		}
	}
	if len(notes) == 0 {
		return
	}
	fmt.Println()
	if placed {
		fmt.Println(percentileMeans)
		fmt.Println("Read each percentile with the caveats that its Caveats line names. A guide's words are no caveat of a percentile.")
	}
	fmt.Println("The lines above name these by number:")
	for i, text := range notes {
		fmt.Printf("  [%d] %s\n", i+1, text)
	}
}

func formatCoverageValue(v map[string]any) string {
	unit, _ := v["unit"].(string)
	if n, ok := v["n"].(float64); ok {
		s := strconv.FormatFloat(n, 'f', -1, 64)
		if unit != "" {
			return s + " " + unit
		}
		return s
	}
	if s, ok := v["s"].(string); ok && s != "" {
		if unit != "" {
			return s + " " + unit
		}
		return s
	}
	return ""
}

func printCoverageSources(path string, sources *coverage.Sources) {
	packs, guides := sources.Summaries()
	fmt.Printf("Verified %d packs and %d guides from %s:\n", len(packs), len(guides), safe(path))
	for _, p := range packs {
		fmt.Printf("  pack  %s  %s (%d measures, %d cohorts)\n", p.SHA256, quoted(p.Title), p.Measures, p.Cohorts)
	}
	for _, g := range guides {
		fmt.Printf("  guide %s  publisher %s (%d entries)\n", g.SHA256, quoted(g.Publisher), g.Entries)
	}
	if cohorts := sources.Cohorts(); len(cohorts) > 0 {
		fmt.Printf("Cohorts for -cohort: %s\n", strings.Join(cohorts, ", "))
	}
}
