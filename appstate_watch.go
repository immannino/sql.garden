package main

import (
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// eventAppStateChanged tells every window that saved connections or settings
// changed outside the app (sqlgarden connection/config); they reload them.
const eventAppStateChanged = "app-state-changed"

var appStatePoll = time.Second

// watchAppState polls state.db for commits by another process. SQLite's
// data_version moves only for other connections' commits, so the app's own
// writes don't trigger a reload.
func (a *App) watchAppState(stop <-chan struct{}) {
	if a.persist == nil {
		return
	}
	last, err := a.persist.DataVersion()
	if err != nil {
		log.Printf("sql.garden: watching state.db: %v", err)
		return
	}
	var ctxDone <-chan struct{}
	if a.ctx != nil {
		ctxDone = a.ctx.Done()
	}
	t := time.NewTicker(appStatePoll)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ctxDone:
			return
		case <-t.C:
		}
		v, err := a.persist.DataVersion()
		if errors.Is(err, sql.ErrConnDone) || (err != nil && strings.Contains(err.Error(), "database is closed")) {
			return
		}
		if err != nil || v == last {
			continue
		}
		last = v
		a.savedConns.reset()
		if app := application.Get(); app != nil {
			app.Event.Emit(eventAppStateChanged) // every window: settings are app-wide
		}
	}
}
