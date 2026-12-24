package params

import (
	"database/sql"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	_ "github.com/marcboeker/go-duckdb"
)

type testCase struct {
	Name    string            `json:"name"`
	SQL     string            `json:"sql"`
	Values  map[string]string `json:"values"`
	Dialect Dialect           `json:"dialect"`
	Out     string            `json:"out"`
	Error   string            `json:"error"`
	Params  []string          `json:"params"`
}

// The app runs the same cases (params.test.ts).
func TestCases(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []testCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Params != nil {
				names := []string{}
				for _, p := range List(c.SQL) {
					names = append(names, p.Name)
				}
				if !slices.Equal(names, c.Params) {
					t.Errorf("variables = %v, want %v", names, c.Params)
				}
			}
			out, err := Bind(c.SQL, c.Values, c.Dialect)
			switch {
			case c.Error != "":
				if err == nil || !strings.Contains(err.Error(), c.Error) {
					t.Errorf("error = %v, want %q", err, c.Error)
				}
			case err != nil:
				t.Error(err)
			case out != c.Out:
				t.Errorf("got  %q\nwant %q", out, c.Out)
			}
		})
	}
}

// Whatever the value, DuckDB reads it back as that one string.
func TestValuesSurviveDuckDB(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, v := range []string{"'", "''", `\`, `\'`, "a'; DROP TABLE t; --", "/*", "$$", "@x", "line\nbreak", "é 🎉"} {
		q, err := Bind("SELECT @v AS v", map[string]string{"v": v}, DuckDB)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := db.QueryRow(q).Scan(&got); err != nil {
			t.Fatalf("%q → %s: %v", v, q, err)
		}
		if got != v {
			t.Errorf("%q came back as %q", v, got)
		}
	}
}
