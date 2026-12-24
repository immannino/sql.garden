package workspace

import "testing"

// A `-- param:` line right after the headers belongs to the SQL.
func TestParamCommentStaysInSQL(t *testing.T) {
	for _, file := range []string{
		"-- id: a\n-- param: n int = 1\nSELECT @n\n",
		"-- id: a\n--\n-- param: n int = 1\nSELECT @n\n",
	} {
		node, err := decodeNodeFile("query", []byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if node["sql"] != "-- param: n int = 1\nSELECT @n" {
			t.Errorf("sql = %q", node["sql"])
		}
		content := map[string]any{"id": node["id"], "sql": node["sql"]}
		out, err := encodeNodeFile("query", kinds["query"], content)
		if err != nil {
			t.Fatal(err)
		}
		again, err := decodeNodeFile("query", out)
		if err != nil || again["sql"] != node["sql"] {
			t.Errorf("round trip: %q %v", again["sql"], err)
		}
	}
}
