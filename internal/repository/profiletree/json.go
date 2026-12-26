package profiletree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

func readFields(path string) (domain.Fields, error) {
	var fields domain.Fields
	content, err := os.ReadFile(path)
	if err != nil {
		return fields, err
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return fields, fmt.Errorf("%s: not a JSON object: %w", path, err)
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return fields, fmt.Errorf("%s: %w", path, err)
		}
		var value any
		if err := decoder.Decode(&value); err != nil {
			return fields, fmt.Errorf("%s: %w", path, err)
		}
		fields.Set(key.(string), value)
	}
	return fields, nil
}

const (
	defaultIndent = "\t"
	windowsEnd    = "\r\n"
	unixEnd       = "\n"
)

type style struct {
	indent, lineEnd, fileEnd string
}

// styleOf keeps the format of an existing file. A new file gets the format of OrcaSlicer's profile tool.
func styleOf(path string) style {
	result := style{indent: defaultIndent, lineEnd: unixEnd, fileEnd: unixEnd}
	content, err := os.ReadFile(path)
	if err != nil {
		return result
	}
	first, rest, found := strings.Cut(string(content), unixEnd)
	if !found {
		return result
	}
	if indent := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]; indent != "" {
		result.indent = indent
	}
	if strings.HasSuffix(first, "\r") {
		result.lineEnd = windowsEnd
	}
	result.fileEnd = result.lineEnd
	if !strings.HasSuffix(rest, unixEnd) {
		result.fileEnd = ""
	}
	return result
}

func writeFields(path string, fields domain.Fields) error {
	var raw, indented bytes.Buffer
	if err := encode(&raw, fields); err != nil {
		return err
	}
	format := styleOf(path)
	if err := json.Indent(&indented, raw.Bytes(), "", format.indent); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), folderPermission); err != nil {
		return err
	}
	content := strings.ReplaceAll(indented.String(), unixEnd, format.lineEnd) + format.fileEnd
	return os.WriteFile(path, []byte(content), filePermission)
}

func encode(buffer *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case domain.Fields:
		buffer.WriteByte('{')
		for i, key := range typed.Keys() {
			if i > 0 {
				buffer.WriteByte(',')
			}
			if err := encode(buffer, key); err != nil {
				return err
			}
			buffer.WriteByte(':')
			if err := encode(buffer, typed.Get(key)); err != nil {
				return err
			}
		}
		buffer.WriteByte('}')
		return nil
	case []any:
		buffer.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				buffer.WriteByte(',')
			}
			if err := encode(buffer, item); err != nil {
				return err
			}
		}
		buffer.WriteByte(']')
		return nil
	}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}
