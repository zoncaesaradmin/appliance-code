package foundation

import "errors"

// Module is implemented only by an actual application module. Catalog
// definitions alone never register an executable application.
type Module interface {
	CatalogSlug() string
	Audiences() []string
}

type ModuleDescriptor struct {
	Slug      string   `json:"slug"`
	Runnable  bool     `json:"runnable"`
	Audiences []string `json:"audiences"`
}

// ModuleRegistry records implementation metadata independently of availability
// and participation. It does not grant authorization or execute applications.
type ModuleRegistry struct {
	implemented map[string][]string
}

func NewModuleRegistry(definitions []string, modules []Module) (*ModuleRegistry, error) {
	known := map[string]bool{}
	for _, slug := range definitions {
		if !ValidCatalogSlug(slug) || known[slug] {
			return nil, errors.New("invalid offering definitions")
		}
		known[slug] = true
	}
	r := &ModuleRegistry{implemented: make(map[string][]string, len(modules))}
	for _, module := range modules {
		if module == nil || !known[module.CatalogSlug()] {
			return nil, errors.New("invalid offering module")
		}
		slug := module.CatalogSlug()
		if _, exists := r.implemented[slug]; exists {
			return nil, errors.New("duplicate offering module")
		}
		audiences := module.Audiences()
		if len(audiences) == 0 {
			return nil, errors.New("missing module audiences")
		}
		seen := map[string]bool{}
		for _, audience := range audiences {
			if (audience != "provider" && audience != "operator" && audience != "customer") || seen[audience] {
				return nil, errors.New("invalid module audiences")
			}
			seen[audience] = true
		}
		r.implemented[slug] = append([]string(nil), audiences...)
	}
	return r, nil
}

func (r *ModuleRegistry) Describe(slug string) ModuleDescriptor {
	if r == nil {
		return ModuleDescriptor{Slug: slug, Audiences: []string{}}
	}
	audiences, runnable := r.implemented[slug]
	return ModuleDescriptor{Slug: slug, Runnable: runnable, Audiences: append([]string{}, audiences...)}
}

func (r *ModuleRegistry) validateCatalog() error {
	if r == nil {
		return nil
	}
	definitions, err := loadCatalogDefinitions()
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, d := range definitions {
		known[d.Slug] = true
	}
	for slug := range r.implemented {
		if !known[slug] {
			return errors.New("offering module missing catalog definition")
		}
	}
	return nil
}
