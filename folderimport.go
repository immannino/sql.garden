package main

// Importing a folder of data files: DuckDB reads them all as one table, or the
// window imports them one at a time.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// maxFolderFiles stops a dropped home directory from being read as a dataset.
const maxFolderFiles = 10000

// DroppedPath describes one dropped or chosen path.
type DroppedPath struct {
	Path  string   `json:"path"`
	IsDir bool     `json:"isDir"`
	Files []string `json:"files"` // a folder's data files, sorted
	// Format is what the folder's files share, or "" when they are mixed and
	// can't be read as one table.
	Format string `json:"format"`
	Error  string `json:"error,omitempty"`
}

// dataFormat names the reader a file needs, or "" if it isn't a data file.
func dataFormat(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".parquet":
		return "parquet"
	case ".csv":
		return "csv"
	case ".tsv":
		return "tsv"
	case ".json":
		return "json"
	case ".jsonl", ".ndjson":
		return "jsonl"
	}
	return ""
}

// scanDataFolder lists the data files under dir. Hidden entries and the markers
// Spark leaves behind (_SUCCESS, _temporary) are skipped, and symlinks are not
// followed.
func scanDataFolder(dir string) (files []string, format string, err error) {
	mixed := false
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil // an unreadable entry doesn't spoil the rest
		}
		name := d.Name()
		if path != dir && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_temporary")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		f := dataFormat(name)
		if !d.Type().IsRegular() || f == "" || strings.HasPrefix(name, "_") {
			return nil
		}
		if len(files) == maxFolderFiles {
			return fmt.Errorf("more than %d data files", maxFolderFiles)
		}
		if len(files) == 0 {
			format = f
		} else if f != format {
			mixed = true
		}
		files = append(files, path)
		return nil
	})
	if mixed {
		format = ""
	}
	return files, format, err
}

// InspectPaths reports which of the paths are folders and what data they hold.
func (a *App) InspectPaths(ctx context.Context, paths []string) ([]DroppedPath, error) {
	if a.locked(ctx) {
		return nil, errTemplateLocked
	}
	out := make([]DroppedPath, 0, len(paths))
	for _, p := range paths {
		d := DroppedPath{Path: p}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			d.IsDir = true
			d.Files, d.Format, err = scanDataFolder(p)
			if err != nil {
				d.Files, d.Error = nil, err.Error()
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// globLiteral makes a path mean only itself to DuckDB, which treats *, ? and [
// in a file name as a pattern.
func globLiteral(path string) string {
	return strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(path)
}

// folderReadFn is the DuckDB call that reads files of one format as one table.
func folderReadFn(files []string, format string) string {
	literal := make([]string, len(files))
	for i, f := range files {
		literal[i] = globLiteral(f)
	}
	return readCall(literal, format)
}

// readCall reads paths or patterns of one format as one table.
func readCall(paths []string, format string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = "'" + escapeSingleQuote(p) + "'"
	}
	list := "[" + strings.Join(quoted, ", ") + "]"
	switch format {
	case "parquet":
		return fmt.Sprintf("read_parquet(%s, union_by_name=true)", list)
	case "json":
		return fmt.Sprintf("read_json_auto(%s, union_by_name=true)", list)
	case "jsonl":
		return fmt.Sprintf("read_json_auto(%s, format='newline_delimited', union_by_name=true)", list)
	case "tsv":
		return fmt.Sprintf("read_csv_auto(%s, delim='\t', union_by_name=true)", list)
	default:
		return fmt.Sprintf("read_csv_auto(%s, union_by_name=true)", list)
	}
}

// ImportFolder reads every data file under dir into one table. Columns are
// matched by name, and key=value subfolders become columns.
func (a *App) ImportFolder(ctx context.Context, dir, tableName string) error {
	if a.locked(ctx) {
		return errTemplateLocked
	}
	files, format, err := scanDataFolder(dir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no Parquet, CSV or JSON files in that folder")
	}
	if format == "" {
		return errors.New("the folder mixes file types, so it can't be read as one table; import the files separately")
	}
	_, err = a.sess(ctx).duck.ExecContext(a.ctx, fmt.Sprintf(
		`CREATE TABLE "%s" AS SELECT * FROM %s`, escapeDoubleQuote(tableName), folderReadFn(files, format)))
	return err
}

// FolderViewSQL is the query that reads a folder where it is, for a view. It
// names patterns, not files, so files added later are read too.
func (a *App) FolderViewSQL(ctx context.Context, dir string) (string, error) {
	if a.locked(ctx) {
		return "", errTemplateLocked
	}
	files, format, err := scanDataFolder(dir)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New("no Parquet, CSV or JSON files in that folder")
	}
	if format == "" {
		return "", errors.New("the folder mixes file types, so it can't be read as one table; import the files separately")
	}
	var patterns []string
	seen := map[string]bool{}
	for _, f := range files {
		ext := filepath.Ext(f)
		if !seen[ext] {
			seen[ext] = true
			// globLiteral is applied here, to the folder alone; the rest is a pattern.
			patterns = append(patterns, filepath.ToSlash(globLiteral(dir))+"/**/*"+ext)
		}
	}
	return "SELECT * FROM " + readCall(patterns, format), nil
}

// OpenDataFolderDialog shows the native folder picker.
func (a *App) OpenDataFolderDialog() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Choose a folder of data files").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
}
