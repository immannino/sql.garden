package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"sql.garden/internal/workspace"
	"sql.garden/sampledata"
)

var (
	manifestKeys = map[string]bool{
		"version":     true,
		"title":       true,
		"description": true,
		"author":      true,
		"license":     true,
		"tags":        true,
		"webData":     true,
	}

	webDataKeys = map[string]bool{
		"table":  true,
		"url":    true,
		"format": true,
		"sample": true,
	}

	webDataFormats = map[string]bool{
		"csv":     true,
		"json":    true,
		"parquet": true,
	}

	canvasTopKeys = map[string]bool{
		"tables":  true,
		"nodes":   true,
		"explore": true,
		"order":   true,
		"views":   true,
	}

	canvasTableKeys  = structJSONKeys(reflect.TypeOf(sampledata.Table{}))
	canvasActionKeys = structJSONKeys(reflect.TypeOf(workspace.CanvasAction{}))
	canvasColumnKeys = structJSONKeys(reflect.TypeOf(workspace.CanvasColumn{}))

	allowedNodeKinds = map[string]bool{
		"query":    true,
		"chart":    true,
		"markdown": true,
		"section":  true,
		"test":     true,
		"exercise": true,
		"data":     true,
	}

	assertModes = map[string]bool{
		"no_rows":       true,
		"scalar_equals": true,
		"row_count":     true,
	}

	operators = map[string]bool{
		"==": true,
		">=": true,
		"<=": true,
		">":  true,
		"<":  true,
	}
)

func structJSONKeys(t reflect.Type) map[string]bool {
	keys := make(map[string]bool, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name != "" {
			keys[name] = true
		}
	}
	return keys
}

// decodeJSONObject parses raw as a single JSON object with no trailing data.
func decodeJSONObject(raw []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after JSON object")
	}
	if obj == nil {
		return nil, fmt.Errorf("must be a JSON object")
	}
	return obj, nil
}

func sortedKeys(m map[string]json.RawMessage) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func checkUnknownKeys(file, prefix string, obj map[string]json.RawMessage, allowed map[string]bool) []Problem {
	var probs []Problem
	for _, k := range sortedKeys(obj) {
		if !allowed[k] {
			msg := fmt.Sprintf("unknown field %q", k)
			if prefix != "" {
				msg = prefix + ": " + msg
			}
			probs = append(probs, Problem{File: file, Message: msg})
		}
	}
	return probs
}

func parseManifest(raw []byte) (Manifest, bool, []Problem) {
	const file = "template.json"
	obj, err := decodeJSONObject(raw)
	if err != nil {
		return Manifest{}, false, []Problem{{File: file, Message: fmt.Sprintf("invalid JSON: %v", err)}}
	}

	var (
		m     Manifest
		probs []Problem
	)
	add := func(format string, a ...any) {
		probs = append(probs, Problem{File: file, Message: fmt.Sprintf(format, a...)})
	}

	probs = append(probs, checkUnknownKeys(file, "", obj, manifestKeys)...)

	// version: integer 1
	if vRaw, ok := obj["version"]; !ok || isJSONNull(vRaw) {
		add("version is required and must be %d", FormatVersion)
	} else {
		var v int
		if err := json.Unmarshal(vRaw, &v); err != nil || v != FormatVersion {
			add("version must be %d", FormatVersion)
		} else {
			m.Version = v
		}
	}

	// Required strings: title, description, author, license
	readRequiredString := func(field string, maxLen int) string {
		r, ok := obj[field]
		if !ok || isJSONNull(r) {
			add("%s is required", field)
			return ""
		}
		var s string
		if err := json.Unmarshal(r, &s); err != nil {
			add("%s must be a string", field)
			return ""
		}
		if strings.TrimSpace(s) == "" {
			add("%s must not be empty", field)
			return ""
		}
		if maxLen > 0 {
			if n := utf8.RuneCountInString(s); n > maxLen {
				add("%s is %d characters (max %d)", field, n, maxLen)
			}
		}
		return s
	}

	m.Title = readRequiredString("title", MaxTitleLen)
	m.Description = readRequiredString("description", MaxDescLen)
	m.Author = readRequiredString("author", 0)
	m.License = readRequiredString("license", 0)

	// tags: optional 0-8 lowercase strings
	if tRaw, ok := obj["tags"]; ok && !isJSONNull(tRaw) {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(tRaw, &rawItems); err != nil {
			add("tags must be an array of strings")
		} else {
			if len(rawItems) > MaxTags {
				add("tags has %d items (max %d)", len(rawItems), MaxTags)
			}
			for i, item := range rawItems {
				var tag string
				if isJSONNull(item) || json.Unmarshal(item, &tag) != nil {
					add("tags[%d] must be a string", i)
					continue
				}
				switch {
				case strings.TrimSpace(tag) == "":
					add("tags[%d] must not be empty", i)
				case strings.TrimSpace(tag) != tag:
					add("tags[%d] (%q) must not have leading or trailing whitespace", i, tag)
				case tag != strings.ToLower(tag):
					add("tags[%d] (%q) must be lowercase", i, tag)
				}
				m.Tags = append(m.Tags, tag)
			}
		}
	}

	// webData: optional array of {table, url, format, sample}
	if wRaw, ok := obj["webData"]; ok && !isJSONNull(wRaw) {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(wRaw, &rawItems); err != nil {
			add("webData must be an array of objects")
		} else {
			for i, item := range rawItems {
				prefix := fmt.Sprintf("webData[%d]", i)
				itemObj, err := decodeJSONObject(item)
				if err != nil {
					add("%s: must be a JSON object", prefix)
					continue
				}
				probs = append(probs, checkUnknownKeys(file, prefix, itemObj, webDataKeys)...)

				var wd WebData
				readWebStr := func(field string, required bool) (string, bool) {
					r, ok := itemObj[field]
					if !ok || isJSONNull(r) {
						if required {
							add("%s.%s is required", prefix, field)
						}
						return "", false
					}
					var s string
					if err := json.Unmarshal(r, &s); err != nil {
						add("%s.%s must be a string", prefix, field)
						return "", true
					}
					if required && strings.TrimSpace(s) == "" {
						add("%s.%s must not be empty", prefix, field)
					}
					return s, false
				}

				wd.Table, _ = readWebStr("table", true)
				wd.URL, _ = readWebStr("url", true)
				wd.Format, _ = readWebStr("format", true)
				wd.Sample, wd.sampleTypeError = readWebStr("sample", false) // missing/bad sample checked via checkTableCSV

				if strings.TrimSpace(wd.URL) != "" {
					for _, msg := range ValidateWebDataURL(wd.URL) {
						add("%s.url: %s", prefix, msg)
					}
				}
				if wd.Format != "" && !webDataFormats[wd.Format] {
					add("%s.format must be csv, json, or parquet (got %q)", prefix, wd.Format)
				}

				m.WebData = append(m.WebData, wd)
			}
		}
	}

	return m, true, probs
}

func parseCanvas(raw []byte) (sampledata.CanvasFile, []workspace.CanvasAction, bool, []Problem) {
	const file = "canvas.json"
	obj, err := decodeJSONObject(raw)
	if err != nil {
		return sampledata.CanvasFile{}, nil, false, []Problem{{File: file, Message: fmt.Sprintf("invalid JSON: %v", err)}}
	}

	var (
		cf         sampledata.CanvasFile
		validNodes []workspace.CanvasAction
		probs      []Problem
	)
	add := func(format string, a ...any) {
		probs = append(probs, Problem{File: file, Message: fmt.Sprintf(format, a...)})
	}

	probs = append(probs, checkUnknownKeys(file, "", obj, canvasTopKeys)...)

	// order: optional array of card ids
	if oRaw, ok := obj["order"]; ok && !isJSONNull(oRaw) {
		if err := json.Unmarshal(oRaw, &cf.Order); err != nil {
			add("order must be an array of card ids")
		}
	}

	// tables: optional array of Table
	if tRaw, ok := obj["tables"]; ok && !isJSONNull(tRaw) {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(tRaw, &rawItems); err != nil {
			add("tables must be an array")
		} else {
			for i, item := range rawItems {
				prefix := fmt.Sprintf("tables[%d]", i)
				itemObj, err := decodeJSONObject(item)
				if err != nil {
					add("%s: must be a JSON object", prefix)
					continue
				}
				probs = append(probs, checkUnknownKeys(file, prefix, itemObj, canvasTableKeys)...)
				var tbl sampledata.Table
				if err := json.Unmarshal(item, &tbl); err != nil {
					add("%s: %v", prefix, err)
					continue
				}
				cf.Tables = append(cf.Tables, tbl)
			}
		}
	}

	// nodes: required array of CanvasAction
	if nRaw, ok := obj["nodes"]; !ok {
		add("nodes is required")
	} else if isJSONNull(nRaw) {
		add("nodes must be an array")
	} else {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(nRaw, &rawItems); err != nil {
			add("nodes must be an array")
		} else {
			for i, item := range rawItems {
				prefix := fmt.Sprintf("nodes[%d]", i)
				itemObj, err := decodeJSONObject(item)
				if err != nil {
					add("%s: must be a JSON object", prefix)
					continue
				}
				probs = append(probs, checkUnknownKeys(file, prefix, itemObj, canvasActionKeys)...)
				if colsRaw, hasCols := itemObj["columns"]; hasCols && !isJSONNull(colsRaw) {
					var rawCols []json.RawMessage
					if json.Unmarshal(colsRaw, &rawCols) == nil {
						for ci, cRaw := range rawCols {
							if cObj, err := decodeJSONObject(cRaw); err == nil {
								probs = append(probs, checkUnknownKeys(file, fmt.Sprintf("%s.columns[%d]", prefix, ci), cObj, canvasColumnKeys)...)
							}
						}
					}
				}

				var act workspace.CanvasAction
				if err := json.Unmarshal(item, &act); err != nil {
					add("%s: %v", prefix, err)
					continue
				}
				cf.Nodes = append(cf.Nodes, act)

				switch {
				case act.Type == "":
					add("%s: type is required", prefix)
				case act.Type == "ingest":
					add("%s: node kind %q is not allowed in templates", actionLabel(i, act), act.Type)
				case !allowedNodeKinds[act.Type]:
					add("%s: unsupported node kind %q (allowed: query, chart, markdown, section, test, exercise, data)", actionLabel(i, act), act.Type)
				default:
					validNodes = append(validNodes, act)
				}
			}
		}
	}

	if vRaw, ok := obj["views"]; ok && !isJSONNull(vRaw) {
		views, more := parseViews(vRaw, cf.Tables, validNodes)
		cf.Views, probs = views, append(probs, more...)
	}

	if eRaw, ok := obj["explore"]; ok && !isJSONNull(eRaw) {
		tabs, more := parseExplore(eRaw, validNodes)
		cf.Explore, probs = tabs, append(probs, more...)
	}

	return cf, validNodes, true, probs
}

func validateCanvasNodes(tables []sampledata.Table, nodes []workspace.CanvasAction) []Problem {
	const file = "canvas.json"
	var probs []Problem
	add := func(format string, a ...any) {
		probs = append(probs, Problem{File: file, Message: fmt.Sprintf(format, a...)})
	}

	nodeIDs := map[string]bool{}
	for i, t := range tables {
		if t.NodeID == "" {
			continue
		}
		if nodeIDs[t.NodeID] {
			add("tables[%d]: duplicate nodeId %q", i, t.NodeID)
		}
		nodeIDs[t.NodeID] = true
	}
	for i, a := range nodes {
		if a.NodeID == "" {
			continue
		}
		if nodeIDs[a.NodeID] {
			add("%s: duplicate nodeId %q", actionLabel(i, a), a.NodeID)
		}
		nodeIDs[a.NodeID] = true
	}

	for i, a := range nodes {
		label := actionLabel(i, a)
		switch a.Type {
		case "query":
			if strings.TrimSpace(a.SQL) == "" {
				add("%s: sql is required", label)
			}

		case "chart":
			if a.SourceID != "" {
				if !nodeIDs[a.SourceID] {
					add("%s: sourceId %q does not match any node on this canvas", label, a.SourceID)
				}
			} else if strings.TrimSpace(a.SQL) == "" {
				add("%s: chart must specify either sourceId or sql", label)
			}

		case "data":
			if a.SourceID != "" && !nodeIDs[a.SourceID] {
				add("%s: sourceId %q does not match any node on this canvas", label, a.SourceID)
			}

		case "test":
			if strings.TrimSpace(a.SQL) == "" {
				add("%s: sql is required", label)
			}
			if a.AssertionMode != "" && !assertModes[a.AssertionMode] {
				add("%s: assertionMode must be no_rows, scalar_equals, or row_count (got %q)", label, a.AssertionMode)
			}
			if a.Operator != "" && !operators[a.Operator] {
				add("%s: operator must be ==, >=, <=, >, or < (got %q)", label, a.Operator)
			}

		case "exercise":
			if a.NextID != "" && !nodeIDs[a.NextID] {
				add("%s: nextId %q does not match any node on this canvas", label, a.NextID)
			}
			for ci, chk := range a.Checks {
				if chk == nil {
					add("%s: checks[%d] must be an object", label, ci)
					continue
				}
				if rawRef, exists := chk["referenceSql"]; exists && rawRef != nil {
					if _, ok := rawRef.(string); !ok {
						add("%s: checks[%d].referenceSql must be a string", label, ci)
					}
				}
				if kind, _ := chk["kind"].(string); kind == "set_match" {
					if ref, _ := chk["referenceSql"].(string); strings.TrimSpace(ref) == "" {
						add("%s: checks[%d]: set_match check requires referenceSql", label, ci)
					}
				}
			}
		}
	}

	return probs
}

// ValidateWebDataURL checks that raw is an https URL with a DNS host name,
// with no IP address, localhost, credentials, or port.
func ValidateWebDataURL(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{"url is required"}
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return []string{"url must not contain whitespace"}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return []string{fmt.Sprintf("invalid url: %v", err)}
	}

	var errs []string
	if u.Scheme != "https" {
		errs = append(errs, fmt.Sprintf("must use https (got %q)", u.Scheme))
	}
	if u.User != nil {
		errs = append(errs, "must not include credentials")
	}

	hasPort := u.Port() != "" ||
		(!strings.HasPrefix(u.Host, "[") && strings.Contains(u.Host, ":")) ||
		(strings.HasPrefix(u.Host, "[") && strings.HasSuffix(u.Host, "]:"))
	if hasPort {
		errs = append(errs, "must not include a port")
	}

	host := u.Hostname()
	switch {
	case host == "":
		errs = append(errs, "must include a host name")
	case isIPAddress(host):
		errs = append(errs, "must use a host name, not an IP address")
	case isLocalhost(host):
		errs = append(errs, "must not use localhost")
	case !isValidHostname(host):
		errs = append(errs, fmt.Sprintf("invalid host name %q", host))
	}

	return errs
}

func isIPAddress(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if net.ParseIP(host) != nil {
		return true
	}
	// Reject legacy numeric IP forms such as 2130706433, 0x7f000001, 0177.0.0.1.
	trimmed := strings.TrimSuffix(host, ".")
	parts := strings.Split(trimmed, ".")
	if len(parts) >= 1 && len(parts) <= 4 {
		allNum := true
		for _, p := range parts {
			if p == "" {
				allNum = false
				break
			}
			if _, err := strconv.ParseUint(p, 0, 64); err != nil {
				allNum = false
				break
			}
		}
		if allNum {
			return true
		}
	}
	return false
}

func isLocalhost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	return h == "localhost" || strings.HasSuffix(h, ".localhost")
}

func isValidHostname(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	if h == "" || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	labels := strings.Split(h, ".")
	for _, l := range labels {
		if len(l) == 0 || len(l) > 63 {
			return false
		}
		if l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}
	// TLD must not be all digits (RFC 3696).
	tld := labels[len(labels)-1]
	allDigits := true
	for i := 0; i < len(tld); i++ {
		if tld[i] < '0' || tld[i] > '9' {
			allDigits = false
			break
		}
	}
	return !allDigits
}

// validateCSVFilename checks that p is a bare .csv filename directly inside
// the template folder (not empty, not absolute, no "..", no path separators).
func validateCSVFilename(p string) string {
	if strings.TrimSpace(p) == "" {
		return "CSV file name is required"
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || hasWindowsDrive(p) {
		return fmt.Sprintf("%q must be a relative file name, not an absolute path", p)
	}
	if p == ".." || strings.Contains(p, "..") {
		return fmt.Sprintf("%q must not contain \"..\"", p)
	}
	if strings.ContainsAny(p, `/\`) {
		return fmt.Sprintf("%q must be directly in the template folder (no subfolders)", p)
	}
	if p == "." {
		return fmt.Sprintf("%q is not a valid file name", p)
	}
	if !strings.HasSuffix(strings.ToLower(p), ".csv") {
		return fmt.Sprintf("%q must be a .csv file", p)
	}
	return ""
}

func hasWindowsDrive(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func actionLabel(i int, a workspace.CanvasAction) string {
	kind := a.Type
	if kind == "" {
		kind = "node"
	}
	switch {
	case a.Name != "" && a.NodeID != "":
		return fmt.Sprintf("%s %q (%s)", kind, a.Name, a.NodeID)
	case a.Name != "":
		return fmt.Sprintf("%s %q", kind, a.Name)
	case a.NodeID != "":
		return fmt.Sprintf("%s (%s)", kind, a.NodeID)
	default:
		return fmt.Sprintf("nodes[%d]", i)
	}
}

func workspaceNodeLabel(n workspace.Node) string {
	kind, _ := n["kind"].(string)
	name, _ := n["name"].(string)
	id, _ := n["id"].(string)
	switch {
	case name != "" && id != "":
		return fmt.Sprintf("%s %q (%s)", kind, name, id)
	case name != "":
		return fmt.Sprintf("%s %q", kind, name)
	case id != "":
		return fmt.Sprintf("%s (%s)", kind, id)
	default:
		return kind
	}
}

func testFailureDetail(spec workspace.TestSpec, rows [][]any) string {
	switch spec.Mode {
	case "no_rows":
		return fmt.Sprintf("returned %d row(s), expected none", len(rows))
	case "row_count":
		return fmt.Sprintf("%d row(s), expected %s %s", len(rows), spec.Operator, strconv.FormatFloat(spec.Expected, 'f', -1, 64))
	case "scalar_equals":
		if len(rows) == 0 || len(rows[0]) == 0 {
			return "no rows, expected a value"
		}
		return fmt.Sprintf("first cell %v, expected %s %s", rows[0][0], spec.Operator, strconv.FormatFloat(spec.Expected, 'f', -1, 64))
	default:
		return fmt.Sprintf("unknown assertion %q", spec.Mode)
	}
}
