// Package sampledata embeds the built-in sample datasets (CSVs and canvas.json
// files) so both the desktop app and the sqlgarden CLI read the exact same
// samples.
package sampledata

import (
	"embed"
	"encoding/json"
	"fmt"

	"sql.garden/internal/workspace"
)

// FS holds every built-in sample folder (<id>/canvas.json and its CSVs).
// The "*/*" pattern embeds only the sample subdirectories, never top-level
// .go files in this package.
//
//go:embed */*
var FS embed.FS

// Dataset describes a bundled demo dataset.
type Dataset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Icon        string   `json:"icon"`
	Tables      []string `json:"tables"`
	RowCount    int      `json:"rowCount"`
}

// Datasets is the canonical list of built-in samples, in display order.
var Datasets = []Dataset{
	{
		ID:          "f1",
		Name:        "F1 2023 Season",
		Description: "Driver standings, race results, and team performance across all 22 rounds of the 2023 Formula 1 World Championship.",
		Icon:        "🏎️",
		Tables:      []string{"f1_drivers", "f1_teams", "f1_races", "f1_results"},
		RowCount:    492,
	},
	{
		ID:          "markets",
		Name:        "Stock Markets",
		Description: "Daily OHLCV price data for 10 tickers — AAPL, MSFT, GOOGL, AMZN, TSLA, NVDA and more — from January 2020 through December 2024.",
		Icon:        "📈",
		Tables:      []string{"mkt_companies", "mkt_prices"},
		RowCount:    13050,
	},
	{
		ID:          "economy",
		Name:        "Macroeconomics",
		Description: "Monthly US economic indicators from 2014–2024: GDP growth, unemployment, CPI inflation, Fed funds rate, and S&P 500.",
		Icon:        "🏛️",
		Tables:      []string{"eco_indicators"},
		RowCount:    132,
	},
	{
		ID:          "ecommerce",
		Name:        "E-commerce",
		Description: "A small online store: 10 users, 10 products, 66 orders, and 175 line items across 12 months. Great for exploring JOIN patterns.",
		Icon:        "🛒",
		Tables:      []string{"ec_users", "ec_products", "ec_orders", "ec_items"},
		RowCount:    261,
	},
	{
		ID:          "weather",
		Name:        "Global Weather",
		Description: "Daily high/low temperature, precipitation, and conditions for New York, London, Tokyo, Sydney, and Cairo from 2021–2023.",
		Icon:        "🌤️",
		Tables:      []string{"wx_daily"},
		RowCount:    5475,
	},
	{
		ID:          "finance",
		Name:        "Personal Finance",
		Description: "A year of bank and credit card transactions with rules that sort them into categories: income vs spending, where the money goes, and a test that catches anything no rule matches.",
		Icon:        "💳",
		Tables:      []string{"fin_transactions", "fin_rules"},
		RowCount:    628,
	},
}

// Find looks up a built-in dataset by ID.
func Find(id string) (Dataset, bool) {
	for _, ds := range Datasets {
		if ds.ID == id {
			return ds, true
		}
	}
	return Dataset{}, false
}

// Table is one entry in a sample folder's canvas.json tables array.
type Table struct {
	File   string  `json:"file"`
	Name   string  `json:"name"`
	NodeID string  `json:"nodeId"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

// CanvasFile is the shape of sampledata/<id>/canvas.json.
type CanvasFile struct {
	Tables []Table                  `json:"tables"`
	Nodes  []workspace.CanvasAction `json:"nodes"`
	// Order lists card ids in the order the author arranged them in the sidebar.
	// Read from templates only.
	Order []string `json:"order,omitempty"`
	// Views are the canvas's named documents and dashboards; templates only.
	Views []workspace.View `json:"views,omitempty"`
	// Explore is read from templates only.
	Explore []workspace.ExploreLayout `json:"explore,omitempty"`
}

// CanvasJSON returns the raw bytes of sampledata/<id>/canvas.json so callers
// with their own CanvasAction type (such as the desktop app in package main)
// can unmarshal it directly without a field-by-field copy.
func CanvasJSON(id string) ([]byte, error) {
	return FS.ReadFile(id + "/canvas.json")
}

// ReadCanvas reads and parses sampledata/<id>/canvas.json.
func ReadCanvas(id string) (CanvasFile, error) {
	var sc CanvasFile
	b, err := CanvasJSON(id)
	if err != nil {
		return sc, err
	}
	if err := json.Unmarshal(b, &sc); err != nil {
		return sc, fmt.Errorf("sampledata/%s/canvas.json: %w", id, err)
	}
	return sc, nil
}
