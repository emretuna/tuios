package bots

import (
	"embed"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/Gaurav-Gosain/tuios/internal/errfmt"
)

//go:embed all:catalog
var catalogFS embed.FS

var (
	catalogOnce sync.Once
	catalogList []Template
	catalogErr  error
)

func loadCatalog() ([]Template, error) {
	catalogOnce.Do(func() {
		var out []Template
		err := fs.WalkDir(catalogFS, "catalog", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || d.Name() != "template.toml" {
				return nil
			}
			dir := path.Dir(p)
			rawTOML, err := fs.ReadFile(catalogFS, p)
			if err != nil {
				return err
			}
			tmpl, err := parseTemplateTOML(rawTOML)
			if err != nil {
				return errfmt.Errorf("%s: %w", p, err)
			}
			soul, err := fs.ReadFile(catalogFS, path.Join(dir, "SOUL.md"))
			if err != nil {
				return errfmt.Errorf("%s missing SOUL.md: %w", dir, err)
			}
			mem, err := fs.ReadFile(catalogFS, path.Join(dir, "MEMORY.md"))
			if err != nil {
				return errfmt.Errorf("%s missing MEMORY.md: %w", dir, err)
			}
			tmpl.SoulTemplate = string(soul)
			tmpl.MemoryTemplate = string(mem)
			out = append(out, *tmpl)
			return nil
		})
		if err != nil {
			catalogErr = err
			return
		}
		slices.SortFunc(out, func(a, b Template) int {
			if c := strings.Compare(a.Category, b.Category); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		catalogList = out
	})
	return catalogList, catalogErr
}

// CatalogTemplates returns all embedded starter bot templates.
func CatalogTemplates() ([]Template, error) {
	list, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	return slices.Clone(list), nil
}

// LookupTemplate returns an embedded template by id.
func LookupTemplate(id string) (*Template, error) {
	list, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			cp := list[i]
			return &cp, nil
		}
	}
	return nil, errfmt.Errorf("unknown bot template %q", id)
}
