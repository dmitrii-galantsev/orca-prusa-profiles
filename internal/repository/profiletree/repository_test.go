package profiletree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	index = `{
	"name": "Example",
	"version": "01.00.00.00",
	"machine_model_list": [],
	"process_list": [
		{
			"name": "Fine",
			"sub_path": "process/Fine.json"
		},
		{
			"name": "Draft",
			"sub_path": "process/Draft.json"
		}
	],
	"filament_list": [],
	"machine_list": []
}
`
	fine  = "{\r\n    \"name\": \"Fine\",\r\n    \"notes\": \"a < b & c\",\r\n    \"wall_loops\": \"2\"\r\n}"
	draft = "{\n  \"name\": \"Draft\",   \"wall_loops\": \"1\"\n}\n"
)

func exampleTree(t *testing.T) (*Repository, domain.Tree) {
	t.Helper()
	directory := t.TempDir()
	for path, content := range map[string]string{"EX.json": index, "EX/process/Fine.json": fine, "EX/process/Draft.json": draft, "EX/cover.png": "image"} {
		full := filepath.Join(directory, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), folderPermission))
		require.NoError(t, os.WriteFile(full, []byte(content), filePermission))
	}
	repository := New()
	tree, err := repository.Read(directory, "EX")
	require.NoError(t, err)
	return repository, tree
}

func content(t *testing.T, tree domain.Tree, path string) string {
	t.Helper()
	result, err := os.ReadFile(filepath.Join(tree.Directory, path))
	require.NoError(t, err)
	return string(result)
}

func TestReadFindsDocumentsAndAssets(t *testing.T) {
	_, tree := exampleTree(t)
	require.Len(t, tree.Documents, 2)
	assert.Equal(t, "Fine", tree.Documents[0].Name)
	assert.Equal(t, "01.00.00.00", tree.Version)
	assert.Equal(t, []string{"cover.png"}, tree.Assets)
}

func TestWriteChangesOnlyTheChangedValue(t *testing.T) {
	repository, before := exampleTree(t)
	after := before
	after.Documents = append([]domain.Document{}, before.Documents...)
	after.Documents[0].Fields = before.Documents[0].Fields.Clone()
	after.Documents[0].Fields.Set("wall_loops", "3")
	require.NoError(t, repository.Write(before, after))

	assert.Equal(t, "{\r\n    \"name\": \"Fine\",\r\n    \"notes\": \"a < b & c\",\r\n    \"wall_loops\": \"3\"\r\n}", content(t, before, "EX/process/Fine.json"))
	assert.Equal(t, draft, content(t, before, "EX/process/Draft.json"))
	assert.Equal(t, index, content(t, before, "EX.json"))
}

func TestWriteAddsAndRemovesFiles(t *testing.T) {
	repository, before := exampleTree(t)
	after := before
	added := domain.Document{Section: domain.SectionProcesses, Name: "New", Path: "process/New.json"}
	added.Fields.Set("name", "New")
	after.Documents = []domain.Document{before.Documents[0], added}
	require.NoError(t, repository.Write(before, after))

	assert.NoFileExists(t, filepath.Join(before.Directory, "EX/process/Draft.json"))
	assert.Equal(t, "{\n\t\"name\": \"New\"\n}\n", content(t, before, "EX/process/New.json"))
	reread, err := repository.Read(before.Directory, "EX")
	require.NoError(t, err)
	assert.Len(t, reread.Documents, 2)
}
