package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"sql.garden/internal/params"
	"sql.garden/internal/workspace"
)

func lsCommand() *cli.Command {
	return &cli.Command{
		Name:      "ls",
		Aliases:   []string{"list"},
		Usage:     "List the workspace's cards and query files, with their ids and variables",
		ArgsUsage: "[folder]",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "canvas", Usage: "only the cards on this canvas `folder`"},
			&cli.StringFlag{Name: "kind", Aliases: []string{"k"}, Usage: "only cards of this `kind`, such as query or test"},
			&cli.BoolFlag{Name: "views", Usage: "list the canvases' named views instead of cards"},
			&cli.BoolFlag{Name: "json", Usage: "print as JSON"},
		},
		Action: lsAction,
	}
}

type card struct {
	Canvas     string         `json:"canvas"`
	Kind       string         `json:"kind"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Connection string         `json:"connection,omitempty"`
	Variables  []params.Param `json:"variables,omitempty"`
}

func lsAction(_ context.Context, cmd *cli.Command) error {
	arg, err := oneArg(cmd)
	if err != nil {
		return err
	}
	dir, err := workspaceDir(cmd, arg)
	if err != nil {
		return err
	}
	st, m, probs, err := workspace.Read(dir)
	if err != nil {
		return exit(exitBroken, "%v", err)
	}
	for _, p := range probs {
		fmt.Fprintln(errw(cmd), p)
	}
	only, kind := cmd.String("canvas"), cmd.String("kind")
	if only != "" && !contains(m.Canvases, only) {
		return exit(exitUsage, "no canvas folder %q (have: %s)", only, strings.Join(m.Canvases, ", "))
	}

	if cmd.Bool("views") {
		return listViews(cmd, st, m.Canvases, only)
	}

	cards := []card{}
	for i, c := range st.Canvases {
		if only != "" && m.Canvases[i] != only {
			continue
		}
		for _, n := range c.Nodes {
			if kind != "" && str(n["kind"]) != kind {
				continue
			}
			cards = append(cards, card{
				Canvas: m.Canvases[i], Kind: str(n["kind"]), ID: str(n["id"]), Name: str(n["name"]),
				Connection: connectionOf(n), Variables: params.List(str(n["sql"])),
			})
		}
	}

	// Query files that aren't on a canvas.
	if only == "" && (kind == "" || kind == "query") {
		queries, _ := workspace.ReadQueries(dir) // Read reported any problems
		for _, q := range queries {
			if slices.ContainsFunc(cards, func(c card) bool { return c.ID == q.Path }) {
				continue
			}
			on := ""
			if q.Dialect == "postgres" {
				on = firstOr(strings.Join(q.Connections, ","), "postgres")
			}
			cards = append(cards, card{Kind: "query", ID: q.Path, Name: q.Name, Connection: on, Variables: params.List(q.SQL)})
		}
	}

	if cmd.Bool("json") {
		enc := json.NewEncoder(out(cmd))
		enc.SetIndent("", "  ")
		return enc.Encode(cards)
	}
	if len(cards) == 0 {
		fmt.Fprintln(errw(cmd), "no cards or query files")
		return nil
	}
	w := tabwriter.NewWriter(out(cmd), 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "CANVAS\tKIND\tNAME\tID\tVARIABLES\tCONNECTION")
	for _, c := range cards {
		var names []string
		for _, p := range c.Variables {
			names = append(names, p.Name)
		}
		// A name comes from a file: keep it on its own row and column.
		name := strings.Join(strings.Fields(c.Name), " ")
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", c.Canvas, c.Kind, name, c.ID, strings.Join(names, ","), c.Connection)
	}
	return w.Flush()
}

type viewRow struct {
	Canvas string   `json:"canvas"`
	Kind   string   `json:"kind"`
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Cards  []string `json:"cards"`
}

func listViews(cmd *cli.Command, st workspace.State, folders []string, only string) error {
	views := []viewRow{}
	for i, c := range st.Canvases {
		if only != "" && folders[i] != only {
			continue
		}
		for _, v := range c.Views {
			views = append(views, viewRow{Canvas: folders[i], Kind: firstOr(v.Kind, "document"), ID: v.ID, Name: v.Name, Cards: v.Cards})
		}
	}
	if cmd.Bool("json") {
		enc := json.NewEncoder(out(cmd))
		enc.SetIndent("", "  ")
		return enc.Encode(views)
	}
	if len(views) == 0 {
		fmt.Fprintln(errw(cmd), "no named views")
		return nil
	}
	w := tabwriter.NewWriter(out(cmd), 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "CANVAS\tKIND\tNAME\tID\tCARDS")
	for _, v := range views {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", v.Canvas, v.Kind, strings.Join(strings.Fields(v.Name), " "), v.ID, len(v.Cards))
	}
	return w.Flush()
}

func firstOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
