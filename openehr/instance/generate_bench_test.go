package instance_test

// generate_bench_test.go: the cost of generating an instance, which every
// composition builder pays when it starts from a skeleton: on
// Demonstration.v1, a large corpus template, and on vital_signs, a common
// clinical one, under both policies. The OPT is read and compiled before
// the timer starts; the clock is fixed and the uids come from a counter, so
// every iteration does the same work. Under RandomFill each iteration
// draws from a fresh source of one seed, so it draws the same values.

import (
	mrand "math/rand/v2"
	"strconv"
	"testing"
	"time"

	"github.com/cadasto/openehr-sdk-go/internal/templatecompile"
	"github.com/cadasto/openehr-sdk-go/openehr/instance"
	"github.com/cadasto/openehr-sdk-go/openehr/rm"
	"github.com/cadasto/openehr-sdk-go/testkit/fixtures"
)

// BenchmarkGenerate measures Generate on Demonstration.v1 and vital_signs,
// under Large and Medium, with the example fill and with the random fill.
func BenchmarkGenerate(b *testing.B) {
	now := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, id := range []string{"Demonstration.v1", "vital_signs"} {
		opt, err := readOPTFile(fixtures.TemplateOpt(id))
		if err != nil {
			b.Fatalf("parse %s: %v", id, err)
		}
		c, err := templatecompile.Compile(opt)
		if err != nil {
			b.Fatalf("compile %s: %v", id, err)
		}
		for _, policy := range []instance.Policy{instance.Large, instance.Medium} {
			for _, fill := range []instance.ValueFill{instance.ExampleFill, instance.RandomFill} {
				name := id + "/" + policy.String()
				if fill == instance.RandomFill {
					name += "/" + fill.String()
				}
				b.Run(name, func(b *testing.B) {
					uid := 0
					opts := instance.Options{
						Policy:    policy,
						ValueFill: fill,
						Territory: "NL",
						Composer:  testComposer(),
						Now:       now,
						UIDSource: func() *rm.HierObjectID {
							uid++
							return &rm.HierObjectID{Value: "uid-" + strconv.Itoa(uid)}
						},
					}
					b.ReportAllocs()
					for b.Loop() {
						if fill == instance.RandomFill {
							opts.ValueSource = mrand.NewPCG(1, 2)
						}
						if _, err := instance.Generate(b.Context(), c, opts); err != nil {
							b.Fatalf("Generate %s (%s, %s): %v", id, policy, fill, err)
						}
					}
				})
			}
		}
	}
}
