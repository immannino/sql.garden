package main

import (
	"strings"
	"testing"
)

func TestRunQueryKeepsNaNAndInfinity(t *testing.T) {
	a := newTestApp(t)
	got := a.toolRunQuery(bg, `SELECT 'nan'::DOUBLE AS a, '-inf'::FLOAT AS b, ['inf'::DOUBLE] AS c, {'d': 'nan'::DOUBLE} AS e, 1.5::DOUBLE AS f`)
	for _, want := range []string{`"a":"NaN"`, `"b":"-Inf"`, `"c":["+Inf"]`, `"e":{"d":"NaN"}`, `"f":1.5`} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s missing from %q", want, got)
		}
	}
}
