// Package kb holds Hangover's knowledge base: the known-migration table.
package kb

import (
	_ "embed"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed migrations.yaml
var migrationsYAML []byte

// Migration maps a compile error from an old Gno API to the current one.
type Migration struct {
	ID     string `yaml:"id" json:"id"`
	Match  string `yaml:"match" json:"-"`
	Import string `yaml:"import" json:"import,omitempty"`
	Title  string `yaml:"title" json:"title"`
	Old    string `yaml:"old" json:"old"`
	New    string `yaml:"new" json:"new"`
	Hint   string `yaml:"hint" json:"hint"`
	Source string `yaml:"source" json:"source"`
	Broken string `yaml:"broken" json:"broken,omitempty"`
	Fixed  string `yaml:"fixed" json:"fixed,omitempty"`
	Error  string `yaml:"error" json:"-"`

	re *regexp.Regexp
}

var migrations []Migration

func init() {
	var doc struct {
		Migrations []Migration `yaml:"migrations"`
	}
	if err := yaml.Unmarshal(migrationsYAML, &doc); err != nil {
		panic("kb/migrations.yaml: " + err.Error())
	}
	for i := range doc.Migrations {
		doc.Migrations[i].re = regexp.MustCompile(doc.Migrations[i].Match)
	}
	migrations = doc.Migrations
}

// Migrations returns the whole table.
func Migrations() []Migration { return migrations }

// MatchError returns migrations whose pattern matches a compile error.
func MatchError(text string) []Migration {
	var out []Migration
	for _, m := range migrations {
		if m.re.MatchString(text) {
			out = append(out, m)
		}
	}
	return out
}

var reImport = regexp.MustCompile(`(?m)^\s*(?:import\s+)?(?:[A-Za-z_][A-Za-z0-9_]*\s+)?"([^"]+)"`)

// ScanImports finds imports of removed packages in Gno source files, without
// a compiler. It returns migration -> files that import it.
func ScanImports(files map[string]string) map[string][]string {
	out := map[string][]string{}
	for name, body := range files {
		if !strings.HasSuffix(name, ".gno") {
			continue
		}
		for _, imp := range Imports(body) {
			for _, m := range migrations {
				if m.Import != "" && m.Import == imp {
					out[m.ID] = append(out[m.ID], name)
				}
			}
		}
	}
	for k := range out {
		sort.Strings(out[k])
	}
	return out
}

// Imports returns the import paths of a Gno file (single and grouped forms).
func Imports(src string) []string {
	var out []string
	i := strings.Index(src, "import")
	if i < 0 {
		return nil
	}
	// only scan up to the first func/var/type/const declaration
	end := len(src)
	for _, kw := range []string{"\nfunc ", "\nvar ", "\ntype ", "\nconst "} {
		if j := strings.Index(src, kw); j >= 0 && j < end {
			end = j
		}
	}
	if i > end {
		return nil
	}
	for _, m := range reImport.FindAllStringSubmatch(src[i:end], -1) {
		out = append(out, m[1])
	}
	return out
}

// ByID returns a migration by id.
func ByID(id string) (Migration, bool) {
	for _, m := range migrations {
		if m.ID == id {
			return m, true
		}
	}
	return Migration{}, false
}
