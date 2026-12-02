package lint_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aql/lint"
	"github.com/cadasto/openehr-sdk-go/openehr/aql/parse"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
	aqlprobes "github.com/cadasto/openehr-sdk-go/testkit/probes/aql"
)

// BenchmarkLintSuite lints every query of the vendored upstream AQL suite
// corpus (the PROBE-107 input) that parses, once per iteration, with no
// options. The queries are parsed before the timed loop, so the numbers are
// the lint pass alone: one op is one pass over the whole suite. They leave out
// the structured extraction lint triggers through Document.Query, too: each
// Document caches its Query, so only the first iteration builds it.
// BenchmarkLintStringSuite measures the whole path, parse included.
func BenchmarkLintSuite(b *testing.B) {
	c, err := aqlprobes.ReadSuiteCorpus(fixtures.AQLSuitesRoot())
	if err != nil {
		b.Fatalf("ReadSuiteCorpus: %v", err)
	}
	var docs []*parse.Document
	for _, q := range c.Queries {
		doc, err := parse.Parse(q.Query)
		if err != nil {
			continue
		}
		docs = append(docs, doc)
	}
	if len(docs) == 0 {
		b.Fatal("the suite corpus yielded no query that parses")
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, doc := range docs {
			lint.Lint(doc, nil)
		}
	}
	b.ReportMetric(float64(len(docs)), "queries/op")
}

// BenchmarkLintStringSuite parses and lints every query of the suite corpus
// that parses, once per iteration, with no options, as a caller holding query
// text does. Each iteration parses afresh, so it pays for the structured
// extraction that lint asks for through Document.Query, which
// BenchmarkLintSuite counts only in its first iteration. One op is one pass
// over the whole suite.
func BenchmarkLintStringSuite(b *testing.B) {
	c, err := aqlprobes.ReadSuiteCorpus(fixtures.AQLSuitesRoot())
	if err != nil {
		b.Fatalf("ReadSuiteCorpus: %v", err)
	}
	var qs []string
	for _, q := range c.Queries {
		if _, err := parse.Parse(q.Query); err == nil {
			qs = append(qs, q.Query)
		}
	}
	if len(qs) == 0 {
		b.Fatal("the suite corpus yielded no query that parses")
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, q := range qs {
			doc, err := parse.Parse(q)
			if err != nil {
				b.Fatalf("Parse(%q): %v", q, err)
			}
			lint.Lint(doc, nil)
		}
	}
	b.ReportMetric(float64(len(qs)), "queries/op")
}

// BenchmarkLintValid lints one typical query, the lint corpus's valid.aql: a
// single projected path under an archetype-scoped OBSERVATION.
func BenchmarkLintValid(b *testing.B) {
	src, err := os.ReadFile(filepath.Join(fixtures.CorpusRoot(), "aql", "lint", "valid.aql"))
	if err != nil {
		b.Fatalf("read valid.aql: %v", err)
	}
	doc, err := parse.Parse(string(src))
	if err != nil {
		b.Fatalf("Parse(valid.aql): %v", err)
	}
	b.ReportAllocs()
	for b.Loop() {
		lint.Lint(doc, nil)
	}
}
