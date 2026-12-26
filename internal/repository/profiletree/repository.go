package profiletree

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	fileExtension    = ".json"
	fieldSubPath     = "sub_path"
	fieldVersion     = "version"
	filePermission   = 0o644
	folderPermission = 0o755
)

var sections = []domain.Section{domain.SectionModels, domain.SectionProcesses, domain.SectionFilaments, domain.SectionMachines}

type Repository struct{}

func New() *Repository { return &Repository{} }

func (r *Repository) Read(directory, vendor string) (domain.Tree, error) {
	tree := domain.Tree{Directory: directory, Vendor: vendor}
	index, err := readFields(filepath.Join(directory, vendor+fileExtension))
	if err != nil {
		return tree, err
	}
	tree.Version = index.Text(fieldVersion)
	indexed := map[string]bool{}
	for _, section := range sections {
		entries, _ := index.Get(string(section)).([]any)
		for _, entry := range entries {
			fields, _ := entry.(map[string]any)
			name, _ := fields[domain.FieldName].(string)
			path, _ := fields[fieldSubPath].(string)
			content, err := readFields(filepath.Join(directory, vendor, path))
			if err != nil {
				return tree, err
			}
			indexed[path] = true
			tree.Documents = append(tree.Documents, domain.Document{Section: section, Name: name, Path: path, Fields: content})
		}
	}
	tree.Assets, err = assets(filepath.Join(directory, vendor), indexed)
	return tree, err
}

func assets(directory string, indexed map[string]bool) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(directory, path)
		if err == nil && !indexed[filepath.ToSlash(relative)] {
			paths = append(paths, filepath.ToSlash(relative))
		}
		return err
	})
	return paths, err
}

// Write changes only the files that are different, and keeps the header of the index.
func (r *Repository) Write(before, after domain.Tree) error {
	root := filepath.Join(before.Directory, before.Vendor)
	old := before.Index()
	for _, document := range after.Documents {
		previous, found := old[document.Key()]
		delete(old, document.Key())
		if found && previous.Path == document.Path && reflect.DeepEqual(previous.Fields, document.Fields) {
			continue
		}
		if err := writeFields(filepath.Join(root, document.Path), document.Fields); err != nil {
			return err
		}
	}
	for _, document := range old {
		if err := os.Remove(filepath.Join(root, document.Path)); err != nil {
			return err
		}
	}
	path := filepath.Join(before.Directory, before.Vendor+fileExtension)
	index, err := readFields(path)
	if err != nil {
		return err
	}
	index.Set(fieldVersion, after.Version)
	for _, section := range sections {
		index.Set(string(section), indexEntries(after, section))
	}
	return writeFields(path, index)
}

func indexEntries(tree domain.Tree, section domain.Section) []any {
	entries := []any{}
	for _, document := range tree.Documents {
		if document.Section == section {
			var entry domain.Fields
			entry.Set(domain.FieldName, document.Name)
			entry.Set(fieldSubPath, document.Path)
			entries = append(entries, entry)
		}
	}
	return entries
}

// SameAsset compares two files. In a JSON file it does not compare the ignored names.
func (r *Repository) SameAsset(a, b domain.Tree, path string, ignored func(string) bool) (bool, error) {
	first, err := readAsset(a, path)
	if err != nil {
		return false, err
	}
	second, err := readAsset(b, path)
	if err != nil || slices.Equal(first, second) {
		return (first == nil) == (second == nil), err
	}
	var contents [2]any
	if filepath.Ext(path) != fileExtension || json.Unmarshal(first, &contents[0]) != nil || json.Unmarshal(second, &contents[1]) != nil {
		return false, nil
	}
	return reflect.DeepEqual(without(contents[0], ignored), without(contents[1], ignored)), nil
}

func without(value any, ignored func(string) bool) any {
	switch typed := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, item := range typed {
			if !ignored(key) {
				result[key] = without(item, ignored)
			}
		}
		return result
	case []any:
		result := []any{}
		for _, item := range typed {
			if text, ok := item.(string); !ok || !ignored(text) {
				result = append(result, without(item, ignored))
			}
		}
		return result
	}
	return value
}

func readAsset(tree domain.Tree, path string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(tree.Directory, tree.Vendor, path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

func (r *Repository) CopyAsset(from, to domain.Tree, path string) error {
	content, err := readAsset(from, path)
	if err != nil {
		return err
	}
	if content == nil {
		return fmt.Errorf("%s does not exist in %s", path, from.Directory)
	}
	target := filepath.Join(to.Directory, to.Vendor, path)
	if err := os.MkdirAll(filepath.Dir(target), folderPermission); err != nil {
		return err
	}
	return os.WriteFile(target, content, filePermission)
}

func (r *Repository) WriteFlat(path string, settings domain.Fields) error {
	return writeFields(path, settings)
}
