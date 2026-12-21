package workspace

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The Go layout is a port of frontend/src/lib/sampleLayout.ts: the app lays
// out a sample it loads with the TS one and `sqlgarden init` with this one, so
// their constants and per-sample styles must agree.
func TestSampleLayoutMatchesFrontend(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "sampleLayout.ts"))
	if err != nil {
		t.Fatal(err)
	}
	ts := string(b)
	num := func(name string) float64 {
		m := regexp.MustCompile(`(?m)^(?:export )?const ` + name + `\s*=\s*(\d+)`).FindStringSubmatch(ts)
		if m == nil {
			t.Fatalf("sampleLayout.ts has no %s", name)
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	for name, goVal := range map[string]float64{
		"SECTION_PAD": SectionPad, "SECTION_TOP": SectionTop, "ITEM_GAP": itemGap,
		"SECTION_GAP": sectionGap, "CHART_COLS": chartCols,
	} {
		if v := num(name); v != goVal {
			t.Errorf("%s: sampleLayout.ts has %v, sample_layout.go has %v", name, v, goVal)
		}
	}

	block := regexp.MustCompile(`(?s)export const SAMPLE_LAYOUTS[^=]*=\s*\{(.*?)\}`).FindStringSubmatch(ts)
	if block == nil {
		t.Fatal("sampleLayout.ts has no SAMPLE_LAYOUTS")
	}
	got := map[string]SampleLayoutStyle{}
	for _, m := range regexp.MustCompile(`(\w+):\s*'(\w+)'`).FindAllStringSubmatch(block[1], -1) {
		got[m[1]] = SampleLayoutStyle(m[2])
	}
	if len(got) != len(SampleLayouts) {
		t.Errorf("SAMPLE_LAYOUTS: TS has %v, Go has %v", got, SampleLayouts)
	}
	for id, style := range SampleLayouts {
		if got[id] != style {
			t.Errorf("SAMPLE_LAYOUTS[%s]: TS has %q, Go has %q", id, got[id], style)
		}
	}
}
