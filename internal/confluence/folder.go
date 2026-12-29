package confluence

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Folder is where exports wait for their import. An empty one means that imports
// on the site are turned off.
type Folder string

// coming is how the names of unfinished uploads start.
const coming = ".upload-"

var (
	errTooLarge = errors.New("the file is too large")
	errNoFile   = errors.New("there is no such file")
)

type exportFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modifiedAt"`
}

// Check says at the start whether the folder can be used.
func (f Folder) Check() error {
	if f == "" {
		return nil
	}
	if _, err := os.ReadDir(string(f)); err != nil {
		return fmt.Errorf("SOPHIDORA_IMPORT_DIR must be a folder: %w", err)
	}
	return nil
}

// files are the zip files in it, newest first.
func (f Folder) files() ([]exportFile, error) {
	all := []exportFile{}
	if f == "" {
		return all, nil
	}
	entries, err := os.ReadDir(string(f))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		// It can go away meanwhile.
		if info, err := e.Info(); err == nil && usable(e.Name()) && info.Mode().IsRegular() {
			all = append(all, exportFile{e.Name(), info.Size(), info.ModTime().UTC()})
		}
	}
	slices.SortFunc(all, func(a, b exportFile) int { return b.Modified.Compare(a.Modified) })
	return all, nil
}

// usable says whether a name is one of a file right in the folder.
func usable(name string) bool {
	return name == filepath.Base(name) && filepath.IsLocal(name) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\\x00") && strings.EqualFold(filepath.Ext(name), ".zip")
}

// path is where a file is. It never leads out of the folder, also not by a link.
func (f Folder) path(name string) (string, error) {
	if f == "" || !usable(name) {
		return "", errNoFile
	}
	path := filepath.Join(string(f), name)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return "", errNoFile
	}
	return path, err
}

// save keeps an upload under this name, or one with a number if it is taken. It
// has its name only when all of it is there.
func (f Folder) save(name string, from io.Reader, most int64) (_ string, err error) {
	file, err := os.CreateTemp(string(f), coming)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	n, err := io.Copy(file, io.LimitReader(from, most+1))
	if err != nil {
		return "", err
	}
	if n > most {
		return "", errTooLarge
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	end := filepath.Ext(name)
	for i := 1; ; i++ {
		as := name
		if i > 1 {
			as = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, end), i, end)
		}
		// Unlike a rename, this never replaces another file.
		err := os.Link(file.Name(), filepath.Join(string(f), as))
		if !errors.Is(err, os.ErrExist) {
			return as, err
		}
	}
}

// clean removes what is left of uploads that a server didn't finish.
func (f Folder) clean() {
	entries, _ := os.ReadDir(string(f))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasPrefix(e.Name(), coming) && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(string(f), e.Name()))
		}
	}
}
