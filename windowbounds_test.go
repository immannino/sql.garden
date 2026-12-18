package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"sql.garden/internal/appstate"
)

func TestOnScreen(t *testing.T) {
	laptop := &application.Screen{Bounds: application.Rect{X: 0, Y: 0, Width: 1512, Height: 982}}
	right := &application.Screen{Bounds: application.Rect{X: 1512, Y: 0, Width: 2560, Height: 1440}}
	both := []*application.Screen{laptop, right}
	for _, c := range []struct {
		name    string
		b       windowBounds
		screens []*application.Screen
		want    bool
	}{
		{"on the laptop", windowBounds{X: 100, Y: 100, Width: 1200, Height: 800}, both, true},
		{"on the external display", windowBounds{X: 2000, Y: 200, Width: 1400, Height: 900}, both, true},
		{"display unplugged", windowBounds{X: 2000, Y: 200, Width: 1400, Height: 900}, []*application.Screen{laptop}, false},
		{"just a sliver showing", windowBounds{X: 1450, Y: 100, Width: 1400, Height: 900}, []*application.Screen{laptop}, false},
		{"no screen info", windowBounds{X: 9000, Y: 9000, Width: 800, Height: 600}, nil, true},
	} {
		if got := onScreen(c.b, c.screens); got != c.want {
			t.Errorf("%s: onScreen = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSavedBoundsBecomeWindowOptions(t *testing.T) {
	p, err := appstate.Open(t.TempDir(), appstate.NewMemSecrets())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	_ = p.SetSetting(settingWindowBounds, `{
		"/ws/sales": {"X": 40, "Y": 60, "Width": 1100, "Height": 700},
		"/ws/ops":   {"X": 5000, "Y": 60, "Width": 900, "Height": 600, "Maximised": true},
		"app":       {"X": 0, "Y": 0, "Width": 0, "Height": 0}
	}`)
	a := &App{persist: p}
	screens := []*application.Screen{{Bounds: application.Rect{Width: 1512, Height: 982}}}

	var o application.WebviewWindowOptions
	a.applyBoundsOptions(&o, "/ws/sales", screens)
	if o.Width != 1100 || o.Height != 700 || o.InitialPosition != application.WindowXY || o.X != 40 || o.Y != 60 {
		t.Fatalf("sales: %+v", o)
	}
	o = application.WebviewWindowOptions{Width: 1400, Height: 900}
	max := a.applyBoundsOptions(&o, "/ws/ops", screens)
	if o.Width != 900 || o.InitialPosition != application.WindowCentered || !max || o.StartState != application.WindowStateNormal {
		t.Fatalf("ops (off screen, maximised): %+v", o)
	}
	o = application.WebviewWindowOptions{Width: 1400, Height: 900}
	a.applyBoundsOptions(&o, "app", screens)
	a.applyBoundsOptions(&o, "/ws/unknown", screens)
	if o.Width != 1400 || o.Height != 900 || o.InitialPosition != application.WindowCentered {
		t.Fatalf("no or empty bounds should leave the defaults: %+v", o)
	}
}

func TestNearlySame(t *testing.T) {
	a := windowBounds{X: 56, Y: 61, Width: 1399, Height: 899}
	if !nearlySame(a, windowBounds{X: 56, Y: 61, Width: 1398, Height: 898}) {
		t.Fatal("1px smaller should count as the same")
	}
	if nearlySame(a, windowBounds{X: 56, Y: 61, Width: 1390, Height: 899}) || nearlySame(a, windowBounds{X: 56, Y: 61, Width: 1399, Height: 899, Maximised: true}) {
		t.Fatal("real changes must count")
	}
}
