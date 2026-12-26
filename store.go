package main

// Files under data/. Every write goes through saveFile: the new content is
// written to a temporary file, flushed, then renamed over the old one, so a
// power cut or a killed container leaves either the old file or the new one,
// never half of one. Writers of the same file take turns.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
)

var (
	fileLocksMu sync.Mutex
	fileLocks   = map[string]*sync.Mutex{}
)

func fileLock(path string) *sync.Mutex {
	fileLocksMu.Lock()
	defer fileLocksMu.Unlock()
	l := fileLocks[path]
	if l == nil {
		l = &sync.Mutex{}
		fileLocks[path] = l
	}
	return l
}

// saveFile replaces path with what build returns. build runs while the file is
// locked, so the content written last is also the newest: a slow writer cannot
// put an older copy back over a newer one. build must take the lock of the data
// it reads, and callers must not hold that lock.
func saveFile(path string, build func() ([]byte, error)) error {
	l := fileLock(path)
	l.Lock()
	defer l.Unlock()
	b, err := build()
	if err == nil {
		err = replaceFile(path, b)
	}
	if err != nil {
		log.Printf("could not save %s: %v", path, err)
	}
	return err
}

// saveJSON is saveFile for data the caller already holds the lock of.
func saveJSON(path string, v any) error {
	return saveFile(path, func() ([]byte, error) { return json.MarshalIndent(v, "", "  ") })
}

func replaceFile(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, tempPrefix+filepath.Base(path)+"-*") // mode 0600
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	// Flush the rename itself. Not every filesystem supports this.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

const tempPrefix = ".tmp-"

// removeStaleTemps deletes temporary files a killed process left in data/.
func removeStaleTemps() {
	old, _ := filepath.Glob(filepath.Join("data", tempPrefix+"*"))
	for _, p := range old {
		_ = os.Remove(p)
	}
}

// loadJSON reads path into v. A file that is there but cannot be parsed is
// moved to <path>.corrupt instead of being overwritten by the next save; v
// must then be thrown away. auth.json does not use this, see readAuthFile.
func loadJSON(path string, v any) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("could not read %s: %v", path, err)
		}
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		log.Printf("%s is damaged (%v), kept as %s.corrupt", path, err, path)
		_ = os.Rename(path, path+".corrupt")
		return false
	}
	return true
}
