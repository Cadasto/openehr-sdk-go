package parse_test

import (
	"testing"

	"github.com/cadasto/openehr-sdk-go/openehr/aql/parse"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
	aqlprobes "github.com/cadasto/openehr-sdk-go/testkit/probes/aql"
)

// suiteQueries reads the vendored upstream AQL suite corpus, the input the
// lint benchmarks read, and returns its query texts. A query the parser
// refuses stays in: refusing it is part of what the benchmarks measure.
func suiteQueries(b *testing.B) []string {
	b.Helper()
	c, err := aqlprobes.ReadSuiteCorpus(fixtures.AQLSuitesRoot())
	if err != nil {
		b.Fatalf("ReadSuiteCorpus: %v", err)
	}
	if len(c.Queries) == 0 {
		b.Fatal("the suite corpus yielded no query")
	}
	qs := make([]string, 0, len(c.Queries))
	for _, q := range c.Queries {
		qs = append(qs, q.Query)
	}
	return qs
}

// BenchmarkParseQuerySuite reads every query of the suite corpus into the
// structured AST through ParseQuery, once per iteration: one op is one pass
// over the whole suite.
func BenchmarkParseQuerySuite(b *testing.B) {
	qs := suiteQueries(b)
	b.ReportAllocs()
	for b.Loop() {
		for _, q := range qs {
			_, _ = parse.ParseQuery(q)
		}
	}
	b.ReportMetric(float64(len(qs)), "queries/op")
}

// BenchmarkParseSuite parses every query of the suite corpus into the flat
// Document view through Parse, once per iteration, without asking for the
// structured AST: one op is one pass over the whole suite.
func BenchmarkParseSuite(b *testing.B) {
	qs := suiteQueries(b)
	b.ReportAllocs()
	for b.Loop() {
		for _, q := range qs {
			_, _ = parse.Parse(q)
		}
	}
	b.ReportMetric(float64(len(qs)), "queries/op")
}
