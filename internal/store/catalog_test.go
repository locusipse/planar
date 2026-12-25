package store

import (
	"testing"
	"testing/fstest"
)

func TestCatalogRefusesBadFiles(t *testing.T) {
	for name, files := range map[string][]string{
		"no down script": {"0001_one.up.sql"},
		"starts late":    {"0002_two.up.sql", "0002_two.down.sql"},
		"number twice":   {"0001_one.up.sql", "0001_one.down.sql", "0001_two.up.sql", "0001_two.down.sql"},
		"bad name":       {"one.sql"},
		"no migrations":  nil,
	} {
		t.Run(name, func(t *testing.T) {
			dir := fstest.MapFS{}
			for _, file := range files {
				dir[file] = &fstest.MapFile{Data: []byte("SELECT 1;")}
			}
			defer func() {
				if recover() == nil {
					t.Error("catalog accepted the files")
				}
			}()
			catalog(dir)
		})
	}
}
