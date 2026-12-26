package domain

import (
	"maps"
	"slices"
)

type Section string

const (
	SectionModels    Section = "machine_model_list"
	SectionProcesses Section = "process_list"
	SectionFilaments Section = "filament_list"
	SectionMachines  Section = "machine_list"
)

const (
	FieldName     = "name"
	FieldInherits = "inherits"
	FieldInclude  = "include"
	FieldInstance = "instantiation"
	FieldPrinters = "compatible_printers"
	FieldModel    = "printer_model"
	FieldRenamed  = "renamed_from"
)

// Fields keeps the order of the keys, so that a changed file has a small diff.
type Fields struct {
	keys   []string
	values map[string]any
}

func (f Fields) Keys() []string { return f.keys }

func (f Fields) Get(key string) any { return f.values[key] }

func (f *Fields) Set(key string, value any) {
	if f.values == nil {
		f.values = map[string]any{}
	}
	if !slices.Contains(f.keys, key) {
		f.keys = append(f.keys, key)
	}
	f.values[key] = value
}

// SetAfter puts a new key after another key.
func (f *Fields) SetAfter(previous, key string, value any) {
	if _, found := f.values[key]; !found {
		f.keys = slices.Insert(f.keys, slices.Index(f.keys, previous)+1, key)
	}
	f.Set(key, value)
}

func (f *Fields) Delete(key string) {
	if _, found := f.values[key]; !found {
		return
	}
	delete(f.values, key)
	f.keys = slices.DeleteFunc(f.keys, func(other string) bool { return other == key })
}

func (f Fields) Clone() Fields {
	return Fields{keys: slices.Clone(f.keys), values: maps.Clone(f.values)}
}

func (f Fields) Texts(key string) []string {
	switch value := f.values[key].(type) {
	case string:
		if value == "" {
			return nil
		}
		return []string{value}
	case []any:
		texts := make([]string, 0, len(value))
		for _, item := range value {
			if text, ok := item.(string); ok {
				texts = append(texts, text)
			}
		}
		return texts
	}
	return nil
}

func (f Fields) Text(key string) string {
	if texts := f.Texts(key); len(texts) > 0 {
		return texts[0]
	}
	return ""
}

// Document is one profile file, with only the settings that it contains itself.
type Document struct {
	Section Section
	Name    string
	Path    string
	Fields  Fields
}

type DocumentKey struct {
	Section Section
	Name    string
}

func (d Document) Key() DocumentKey { return DocumentKey{d.Section, d.Name} }

func (d Document) Instantiated() bool { return d.Fields.Text(FieldInstance) == "true" }

func (d Document) Parents() []string {
	return append(d.Fields.Texts(FieldInherits), d.Fields.Texts(FieldInclude)...)
}

// Tree is a vendor directory with its index. BambuStudio and OrcaSlicer use the same format.
type Tree struct {
	Directory string
	Vendor    string
	Version   string
	Documents []Document
	Assets    []string
}

func (t Tree) Index() map[DocumentKey]Document {
	index := make(map[DocumentKey]Document, len(t.Documents))
	for _, document := range t.Documents {
		index[document.Key()] = document
	}
	return index
}
