// Package link finds the project link file and keeps the trusted folder list.
package link

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lminii/envs/internal/names"
)

const (
	FileName        = ".envs.json"
	trustedFileName = "trusted.json"
	trustedVersion  = 1
	// maxFileSize is far above the largest valid link file (a 255-byte name).
	maxFileSize = 4096
)

var ErrNotFound = errors.New("no link file found")

type linkFile struct {
	Project string `json:"project"`
}

// Find searches from dir upward and returns the first folder that contains a
// link file, with its project name. The search does not go above a folder
// that contains an entry named .git, so a repository inside a linked project
// does not inherit the link.
func Find(dir string) (folder, project string, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", "", err
	}
	for {
		path := filepath.Join(dir, FileName)
		data, err := readLinkFile(path)
		if err == nil {
			project, err := parse(data)
			if err != nil {
				return "", "", fmt.Errorf("invalid link file %s: %w. Run \"envs init\" in that folder to write it again", path, err)
			}
			return dir, project, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", "", err
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return "", "", ErrNotFound
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", ErrNotFound
		}
		dir = parent
	}
}

// readLinkFile reads the link file at path. A symbolic link to a regular
// file is allowed. A cloned project controls this path, so readLinkFile
// refuses anything else and a file above maxFileSize.
func readLinkFile(path string) ([]byte, error) {
	// Lstat tells "no link file here" apart from a dangling link, so the
	// search does not go on to a parent folder past a broken link file.
	if _, err := os.Lstat(path); err != nil {
		return nil, err
	}
	notRegular := fmt.Errorf("%s is not a regular file or a link to one. Delete it and run \"envs init\" in that folder", path)
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, notRegular
	case err != nil:
		return nil, err
	// Checked before Open, because opening a FIFO blocks.
	case !info.Mode().IsRegular():
		return nil, notRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// The path can change between Stat and Open.
	if !opened.Mode().IsRegular() {
		return nil, notRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes. Run \"envs init\" in that folder to write it again", path, maxFileSize)
	}
	return data, nil
}

func parse(data []byte) (string, error) {
	var file linkFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return "", errors.New("the content is not {\"project\":\"<name>\"}")
	}
	if err := names.Project(file.Project); err != nil {
		return "", err
	}
	return file.Project, nil
}

// Write creates the link file in dir. It does not write through a symbolic link and does not replace a path that is not a regular file.
func Write(dir, project string) error {
	data, err := json.Marshal(linkFile{Project: project})
	if err != nil {
		return err
	}
	path := filepath.Join(dir, FileName)
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a symbolic link, and envs init does not write through it. Delete the link and run \"envs init\" again", path)
	case err == nil && !info.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file. Delete it and run \"envs init\" again", path)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

type trustedFile struct {
	Version int             `json:"version"`
	Folders []trustedFolder `json:"folders"`
}

type trustedFolder struct {
	Path    string `json:"path"`
	Project string `json:"project"`
}

// Canonical resolves symlinks in folder, so one folder has one form.
func Canonical(folder string) (string, error) {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// IsTrusted reports whether the canonical folder is in the list for project.
// envsDir is the ~/.envs folder.
func IsTrusted(envsDir, canonicalFolder, project string) (bool, error) {
	list, err := loadTrusted(envsDir)
	if err != nil {
		return false, err
	}
	for _, f := range list.Folders {
		if samePath(f.Path, canonicalFolder) && f.Project == project {
			return true, nil
		}
	}
	return false, nil
}

// Trust adds the canonical folder to the list for project. It replaces an
// entry of the same folder for another project.
func Trust(envsDir, canonicalFolder, project string) error {
	list, err := loadTrusted(envsDir)
	if err != nil {
		return err
	}
	folders := []trustedFolder{}
	for _, f := range list.Folders {
		if !samePath(f.Path, canonicalFolder) {
			folders = append(folders, f)
		}
	}
	list.Folders = append(folders, trustedFolder{Path: canonicalFolder, Project: project})
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(envsDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(envsDir, trustedFileName), append(data, '\n'), 0o600)
}

func loadTrusted(envsDir string) (*trustedFile, error) {
	path := filepath.Join(envsDir, trustedFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &trustedFile{Version: trustedVersion}, nil
	}
	if err != nil {
		return nil, err
	}
	var list trustedFile
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON. Delete the file and confirm your project folders again", path)
	}
	if list.Version != trustedVersion {
		return nil, fmt.Errorf("%s has version %d, which is not supported. Update envs", path, list.Version)
	}
	return &list, nil
}
