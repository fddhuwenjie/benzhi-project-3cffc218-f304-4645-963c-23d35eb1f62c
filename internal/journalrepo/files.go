package journalrepo

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func atomicJSON(path string, value any, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".chronogate-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if err := syncDirectory(dir); err != nil {
		return err
	}
	ok = true
	return nil
}

func appendJSONLine(path string, value any) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(f)
	if err := encoder.Encode(value); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("同步目录失败: %w", err)
	}
	return nil
}

func readJSON(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.More() {
		return fmt.Errorf("文件包含多余 JSON 内容: %s", path)
	}
	return nil
}

// backupFile captures the on-disk bytes of a file so it can be restored if a
// later step in a multi-file commit fails. Files that do not exist yet are
// represented as an absence of bytes; restoring such a backup removes the
// file, recreating the pre-commit state.
type fileBackup struct {
	path  string
	bytes []byte
}

func backupFile(path string) (fileBackup, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fileBackup{path: path, bytes: nil}, nil
		}
		return fileBackup{}, err
	}
	return fileBackup{path: path, bytes: b}, nil
}

func restoreFiles(backups []fileBackup) {
	for i := len(backups) - 1; i >= 0; i-- {
		b := backups[i]
		if b.path == "" {
			continue
		}
		if b.bytes == nil {
			_ = os.Remove(b.path)
			continue
		}
		// If a failed write left a non-file entry (e.g. an empty
		// directory) at this path, writing the backup bytes directly would
		// fail, so remove whatever is there first.
		if _, err := os.Stat(b.path); err == nil {
			_ = os.Remove(b.path)
		}
		_ = os.WriteFile(b.path, b.bytes, 0644)
	}
}
