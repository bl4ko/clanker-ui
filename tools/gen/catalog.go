package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	catalogVersion = "0.7.0"
	catalogBaseUI  = "1.6.0"
	catalogSite    = "https://bl4ko.github.io/clanker-ui"
	catalogRepo    = "https://github.com/bl4ko/clanker-ui"
	catalogRaw     = "https://raw.githubusercontent.com/bl4ko/clanker-ui/main"
	catalogFile    = "skills/clanker-ui/references/clanker-ui.json"
	catalogSchema  = "skills/clanker-ui/references/clanker-ui.schema.json"
	catalogComps   = "skills/clanker-ui/references/components.md"
	catalogCompDir = "skills/clanker-ui/references/components"
	catalogEvents  = "skills/clanker-ui/references/events.md"
	catalogIcons   = "skills/clanker-ui/references/icons.md"
	catalogLLMs    = "docs/llms-full.txt"
	catalogLint    = "skills/clanker-ui/references/markup-lint.js"
	catalogLintSrc = "tools/gen/markup-lint.js"
	catalogExDir   = "tools/gen/examples"
	catalogPattern = "docs/content/ai-elements"
)

type catalog struct {
	Schema      string         `json:"$schema"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	License     string         `json:"license"`
	Repository  string         `json:"repository"`
	Docs        string         `json:"docs"`
	Shadcn      string         `json:"shadcn"`
	BaseUI      string         `json:"baseUi"`
	CSP         string         `json:"csp"`
	CSPMeta     string         `json:"cspMeta"`
	Files       catFiles       `json:"files"`
	Groups      []catGroup     `json:"groups"`
	Global      catAttrs       `json:"globalAttributes"`
	Exports     []catExport    `json:"exports"`
	Components  []catComponent `json:"components"`
	Patterns    []catPattern   `json:"patterns"`
}

type catPattern struct {
	Name         string   `json:"name"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Components   []string `json:"components"`
	Docs         string   `json:"docs"`
	DocsMarkdown string   `json:"docsMarkdown"`
}

type catFiles struct {
	Note     string     `json:"note"`
	Readable catFileSet `json:"readable"`
	Bundle   catFileSet `json:"bundle"`
	Optional []catFile  `json:"optional"`
	Styles   []catStyle `json:"styles"`
}

type catStyle struct {
	Name   string `json:"name"`
	CSS    string `json:"css"`
	Min    string `json:"min"`
	Groups string `json:"groups"`
	Use    string `json:"use"`
}

type catFileSet struct {
	CSS []string `json:"css"`
	JS  []string `json:"js"`
}

type catFile struct {
	File string `json:"file"`
	Use  string `json:"use"`
}

type catGroup struct {
	Name       string   `json:"name"`
	CSS        string   `json:"css"`
	JS         string   `json:"js,omitempty"`
	Components []string `json:"components"`
}

type catAttrs map[string]any

type catPart struct {
	Slot       string   `json:"slot"`
	Root       bool     `json:"root,omitempty"`
	KitAdds    bool     `json:"-"`
	JS         bool     `json:"js,omitempty"`
	Attributes catAttrs `json:"attributes,omitempty"`
	State      []string `json:"state,omitempty"`
	StateVals  catAttrs `json:"stateValues,omitempty"`
	css        map[string][]string
	inner      bool
}

type catEvent struct {
	Name       string   `json:"name"`
	Target     string   `json:"target"`
	Detail     []string `json:"detail"`
	Cancelable bool     `json:"cancelable,omitempty"`
	Notes      string   `json:"notes,omitempty"`
}

type catExport struct {
	Name      string `json:"name"`
	Module    string `json:"module"`
	Component string `json:"component,omitempty"`
	Signature string `json:"signature"`
	Notes     string `json:"notes,omitempty"`
}

type catComponent struct {
	Name           string     `json:"name"`
	Title          string     `json:"title"`
	Group          string     `json:"group"`
	Needs          []string   `json:"needs"`
	JS             bool       `json:"js"`
	Parts          []catPart  `json:"parts"`
	PartAttributes catAttrs   `json:"partAttributes"`
	Options        catAttrs   `json:"options"`
	KitAdds        []string   `json:"kitAdds"`
	Events         []catEvent `json:"events"`
	Exports        []string   `json:"exports"`
	Keyboard       []string   `json:"keyboard"`
	Example        string     `json:"example"`
	ExampleSource  string     `json:"exampleSource"`
	Docs           string     `json:"docs"`
	DocsMarkdown   string     `json:"docsMarkdown"`
	Readme         string     `json:"readme"`
	SameAs         string     `json:"sameAs,omitempty"`
	Script         string     `json:"script,omitempty"`
}

var catalogTitleComps = map[string][]string{
	"Theme toggle and switch":       {"theme"},
	"Stat tile and sparkline":       {"chart"},
	"Reference lines and time axis": {"chart"},
}

var catalogMirror = [][2]string{{"dropdown-menu", "context-menu"}, {"dropdown-menu", "menubar"}}

var catalogSameAs = map[string]string{"sonner": "toast"}

var catalogDocsPage = map[string]string{"theme": "theme-switch"}

var catalogOptionAttrs = []string{"data-variant", "data-size", "data-orientation", "data-side", "data-align", "data-spacing", "data-min-columns", "data-layout"}

var catalogGeneric = map[string]bool{
	"id": true, "class": true, "role": true, "type": true, "for": true, "href": true, "src": true, "alt": true, "title": true,
	"tabindex": true, "placeholder": true, "dir": true, "lang": true, "autocomplete": true, "inputmode": true, "rel": true,
	"target": true, "loading": true, "width": true, "height": true, "colspan": true, "rowspan": true, "scope": true,
	"label": true, "autofocus": true, "name": true, "value": true, "disabled": true, "required": true, "hidden": true,
	"open": true, "checked": true, "selected": true, "readonly": true, "multiple": true, "min": true, "max": true,
	"step": true, "maxlength": true, "minlength": true, "pattern": true, "method": true, "action": true, "novalidate": true,
	"datetime": true, "rows": true, "cols": true,
}

var catalogKitMade = []string{"checkbox-indicator", "radio-group-indicator", "dropdown-menu-checkbox-item-indicator", "dropdown-menu-radio-item-indicator", "dropdown-menu-item-indicator"}

var catalogKitGlobal = map[string]bool{"data-system-theme": true, "data-keyboard": true}

var catalogDevSections = []string{"Docs site", "Demo and tests", "How parity with shadcn is tested", "Contributing", "Credits"}

var (
	patternSlot       = regexp.MustCompile(`"data-slot":\s*"([a-z0-9-]+)"`)
	eventDetailRe     = regexp.MustCompile("`\\{ ([^`]*) \\}`")
	eventDetailOnlyRe = regexp.MustCompile("^`\\{ [^`]* \\}`$")
)

func catalogMain(args []string) error {
	fset := flag.NewFlagSet("catalog", flag.ExitOnError)
	root := fset.String("root", ".", "repository root")
	check := fset.Bool("check", false, "only check that the generated files are fresh")
	fset.Parse(args)
	files, _, err := buildCatalog(*root)
	if err != nil {
		return err
	}
	var stale []string
	for _, name := range sortedKeys(files) {
		path := filepath.Join(*root, name)
		if *check {
			if old, err := os.ReadFile(path); err != nil || !bytes.Equal(old, files[name]) {
				stale = append(stale, name)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			return err
		}
		fmt.Println(path)
	}
	for _, name := range extraCompFiles(*root, files) {
		if *check {
			stale = append(stale, name)
		} else if err := os.Remove(filepath.Join(*root, name)); err != nil {
			return err
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("stale: %s (run go run ./tools/gen catalog)", strings.Join(stale, ", "))
	}
	return nil
}

func extraCompFiles(root string, files map[string][]byte) []string {
	found, _ := filepath.Glob(filepath.Join(root, catalogCompDir, "*.md"))
	var out []string
	for _, f := range found {
		name := catalogCompDir + "/" + filepath.Base(f)
		if files[name] == nil {
			out = append(out, name)
		}
	}
	return out
}

func buildCatalog(root string) (map[string][]byte, *catalog, error) {
	return buildCatalogFrom(root, true)
}

func buildCatalogFrom(root string, fences bool) (map[string][]byte, *catalog, error) {
	read := func(name string) (string, error) {
		bs, err := os.ReadFile(filepath.Join(root, name))
		return string(bs), err
	}
	readKit := func(name string) (string, error) { return read(filepath.Join(kitDir, name)) }
	t, err := readGroups(filepath.Join(root, "tools", "gen", "groups.tsv"))
	if err != nil {
		return nil, nil, err
	}
	readmeSrc, err := read("README.md")
	if err != nil {
		return nil, nil, err
	}
	readmeOut, err := fillRegions("README.md", readmeSrc, func(kind string) (string, error) {
		if kind != "groups" {
			return "", fmt.Errorf("unknown region %q", kind)
		}
		return t.markdown(), nil
	})
	if err != nil {
		return nil, nil, err
	}
	readme := catalogMark.ReplaceAllString(readmeOut, "")
	css, err := readKit("clanker-ui.css")
	if err != nil {
		return nil, nil, err
	}
	var js strings.Builder
	for _, f := range []string{"clanker-ui.js", "clanker-ui-chart.js", "clanker-ui-code.js"} {
		s, err := readKit(f)
		if err != nil {
			return nil, nil, err
		}
		js.WriteString(s)
	}
	navRaw, err := read("docs/nav.json")
	if err != nil {
		return nil, nil, err
	}
	b := &catalogBuild{t: t, data: map[string]*compData{}, compRe: map[string]*regexp.Regexp{}, global: attrSet{}, markup: map[string]bool{}, defined: map[string]bool{}, made: map[string]bool{}, jsSet: map[string]bool{}, jsReadOnly: map[string]bool{}, flags: map[string]bool{}, cssBare: map[string]bool{}, cssValued: map[string]bool{}, cssSlots: map[string]bool{}, jsEvents: map[string]bool{}, listedPart: map[string]bool{}, named: map[string]bool{}, inside: map[string]bool{}, outside: map[string]bool{}, cssOn: map[string]attrSet{}, jsBare: map[string]bool{}, fences: fences}
	for _, c := range t.order {
		b.data[c] = newCompData()
		b.compRe[c] = regexp.MustCompile(`\b` + strings.ReplaceAll(c, "-", "[ -]?"))
	}
	sections := mdSections(readme)
	for i, s := range sections {
		sections[i].comps = b.sectionComps(s)
		for _, c := range sections[i].comps {
			b.data[c].sections = append(b.data[c].sections, sections[i])
		}
	}
	if err := b.globals(sections); err != nil {
		return nil, nil, err
	}
	b.scanJS(js.String())
	if err := b.scanCSS(css); err != nil {
		return nil, nil, err
	}
	for _, d := range b.data {
		for slot, names := range d.state {
			for name := range names {
				if b.jsReadOnly[name] {
					delete(names, name)
					d.part(slot).mention(name)
				}
			}
		}
	}
	for _, s := range sections {
		b.scanSection(s)
	}
	for _, s := range sections {
		b.scanProse(s)
	}
	b.mirror()
	examples := map[string]string{}
	for _, c := range t.order {
		bs, err := os.ReadFile(filepath.Join(root, catalogExDir, c+".html"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		examples[c] = strings.TrimRight(string(bs), "\n")
		b.nesting(examples[c])
		walkNodes(parseFragment(examples[c]), func(n *htmlNode) {
			if s, _ := n.attr("data-slot"); s != "" {
				b.markup[s] = true
			}
		})
	}
	docsExamples, err := filepath.Glob(filepath.Join(root, "docs", "content", "*", "*", "examples", "*.html"))
	if err != nil {
		return nil, nil, err
	}
	blocks, err := filepath.Glob(filepath.Join(root, "skills", "clanker-ui", "references", "blocks", "*.html"))
	if err != nil {
		return nil, nil, err
	}
	for _, f := range slices.Concat(docsExamples, blocks, []string{filepath.Join(root, "demo", "index.html")}) {
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		b.nesting(string(src))
	}
	var nav struct {
		Groups []struct {
			Items []struct{ Title, Href string } `json:"items"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(navRaw), &nav); err != nil {
		return nil, nil, fmt.Errorf("docs/nav.json: %w", err)
	}
	navTitle := map[string]string{}
	for _, g := range nav.Groups {
		for _, it := range g.Items {
			if p, ok := strings.CutPrefix(it.Href, "/docs/components/"); ok {
				navTitle[p] = it.Title
			}
		}
	}
	csp := ""
	for _, s := range sections {
		if s.title == "Use in a project" {
			if m := mdTextFence.FindStringSubmatch(s.body); m != nil {
				csp = strings.TrimSpace(m[1])
			}
		}
	}
	if !strings.Contains(csp, "require-trusted-types-for 'script'") {
		return nil, nil, fmt.Errorf("README.md: no CSP text fence with require-trusted-types-for in \"Use in a project\"")
	}
	events, err := b.events(sections)
	if err != nil {
		return nil, nil, err
	}
	exports := b.exports(sections)
	cat := &catalog{
		Schema:      "./clanker-ui.schema.json",
		Name:        "clanker-ui",
		Version:     catalogVersion,
		Description: firstParagraph(readme),
		License:     "MIT",
		Repository:  catalogRepo,
		Docs:        catalogSite + "/",
		Shadcn:      shadcnSHA,
		BaseUI:      catalogBaseUI,
		CSP:         csp,
		CSPMeta:     strings.Replace(csp, "; frame-ancestors 'none'", "", 1),
		Global:      b.boolean(b.global).json(),
		Exports:     exports,
	}
	cat.Files = catFiles{
		Note:     "Put all files in one directory of the static site. In the release zip, the .min files are in dist/; the release also has each file as a separate asset. In a clone of the repository, the files are in kit/, and kit/dist/ and the styles other than Nova exist only after go run ./tools/gen build. Use the readable set or the .min files, never both.",
		Readable: catFileSet{CSS: []string{"clanker-ui.css"}, JS: []string{"clanker-ui.js"}},
		Bundle:   catFileSet{CSS: []string{"clanker-ui.min.css"}, JS: []string{"clanker-ui-core.min.js", "clanker-ui.min.js"}},
		Optional: []catFile{
			{"clanker-ui-theme.js", "classic script before the module, for apps with a theme toggle, switch, or scheme picker (no flash of the wrong theme; min: clanker-ui-theme.min.js)"},
			{"clanker-ui-themes.css", "color schemes; after clanker-ui.css (min: clanker-ui-themes.min.css)"},
			{"clanker-ui-a11y.css", "accessibility layer; after the themes file (min: clanker-ui-a11y.min.css)"},
			{"clanker-ui-chart.js", "chart, sparkline, and stat tile module (min: clanker-ui-chart.min.js with clanker-ui-chart.min.css)"},
			{"clanker-ui-code.js", "syntax colors for code-block-content with data-language (min: clanker-ui-code.min.js)"},
		},
	}
	for i, st := range kitStyles {
		base := strings.TrimSuffix(st.file, ".css")
		use := "default"
		if i > 0 {
			use = "the shadcn " + strings.ToUpper(st.name[:1]) + st.name[1:] + " style: load it instead of clanker-ui.css (or its .min and group files instead of the Nova ones), never both; same markup and JavaScript"
		}
		cat.Files.Styles = append(cat.Files.Styles, catStyle{Name: st.name, CSS: st.file, Min: base + ".min.css", Groups: base + "-<group>.min.css", Use: use})
	}
	for _, g := range distGroups {
		grp := catGroup{Name: g, CSS: "clanker-ui-" + g + ".min.css"}
		if slices.Contains(distJSGroups, g) || g == "chart" {
			grp.JS = "clanker-ui-" + g + ".min.js"
		}
		for _, c := range t.order {
			if t.group[c] == g {
				grp.Components = append(grp.Components, c)
			}
		}
		cat.Groups = append(cat.Groups, grp)
	}
	var errs []error
	for _, c := range t.order {
		comp, err := b.component(c, navTitle, events[c], exports, examples)
		errs = append(errs, err)
		cat.Components = append(cat.Components, comp)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}
	for i, c := range cat.Components {
		for _, o := range cat.Components {
			if catalogSameAs[c.Name] == o.Name {
				cat.Components[i].SameAs = o.Name
				cat.Components[i].JS = o.JS
				cat.Components[i].Exports = o.Exports
			}
		}
	}
	if err := buttonParts(cat, sections); err != nil {
		return nil, nil, err
	}
	resolveAny(cat)
	if cat.Patterns, err = catalogPatterns(root, cat); err != nil {
		return nil, nil, err
	}
	jsonOut, err := catalogJSON(cat)
	if err != nil {
		return nil, nil, err
	}
	files := map[string][]byte{catalogFile: jsonOut}
	files[catalogComps] = []byte(catalogIndex(cat))
	for _, c := range cat.Components {
		full := b.fullText(c.Name, sections)
		if full == "" {
			return nil, nil, fmt.Errorf("%s: no README section", c.Name)
		}
		files[c.Readme] = []byte(localLinks(componentFile(cat, c, full), sections))
	}
	files[catalogEvents] = []byte(eventsMarkdown(cat))
	kit, err := readKit("clanker-ui.js")
	if err != nil {
		return nil, nil, err
	}
	notices, err := read("THIRD_PARTY_NOTICES")
	if err != nil {
		return nil, nil, err
	}
	icons, err := iconsMarkdown(kit, notices)
	if err != nil {
		return nil, nil, err
	}
	files[catalogIcons] = []byte(icons)
	files[catalogLLMs] = []byte(llmsFull(cat, sections))
	lintSrc, err := read(catalogLintSrc)
	if err != nil {
		return nil, nil, err
	}
	if files[catalogLint], err = markupLint(lintSrc, cat); err != nil {
		return nil, nil, err
	}
	files["README.md"] = []byte(readmeOut)
	if err := docsRegions(root, cat, t, files); err != nil {
		return nil, nil, err
	}
	return files, cat, nil
}

func (b *catalogBuild) globals(sections []mdSection) error {
	perPart := []string{"data-slot", "data-variant", "data-size", "data-state", "data-orientation", "data-disabled"}
	for _, s := range sections {
		if s.title != "Markup conventions" {
			continue
		}
		for _, row := range mdTable(s.body) {
			for _, code := range mdCode.FindAllStringSubmatch(row[0], -1) {
				m := attrCode.FindStringSubmatch(code[1])
				if m == nil || slices.Contains(perPart, m[1]) || catalogKitGlobal[m[1]] {
					continue
				}
				b.global.add(m[1], m[2])
			}
		}
	}
	if len(b.global) == 0 {
		return fmt.Errorf("README.md: no attribute table in \"Markup conventions\"")
	}
	b.global.addEnum("data-icon", "inline-start|inline-end")
	b.global["data-side"] = nil
	b.global.addEnum("data-side", "top|right|bottom|left|inline-start|inline-end")
	b.global["data-align"] = nil
	b.global.addEnum("data-align", "start|center|end")
	for _, n := range []string{"data-side-offset", "data-align-offset"} {
		b.global[n] = nil
		b.global.add(n, "0")
	}
	return nil
}

func resolveAny(cat *catalog) {
	all := []catAttrs{cat.Global}
	for _, c := range cat.Components {
		all = append(all, c.Options, c.PartAttributes)
		for _, p := range c.Parts {
			all = append(all, p.Attributes)
		}
	}
	kinds := map[string]map[string]any{}
	for _, attrs := range all {
		for name, v := range attrs {
			if s, ok := v.(string); ok && s != "any" {
				if kinds[name] == nil {
					kinds[name] = map[string]any{}
				}
				kinds[name][s] = v
			}
		}
	}
	for _, c := range cat.Components {
		for name, v := range c.Options {
			if v == "any" && len(kinds[name]) == 1 {
				for _, k := range kinds[name] {
					c.Options[name] = k
				}
			}
		}
	}
}

const buttonPartsLead = "Parts that shadcn renders with `Button`"

func buttonParts(cat *catalog, sections []mdSection) error {
	var button catAttrs
	parts := map[string]*catPart{}
	for i := range cat.Components {
		for j := range cat.Components[i].Parts {
			p := &cat.Components[i].Parts[j]
			parts[p.Slot] = p
			if p.Slot == "button" {
				button = p.Attributes
			}
		}
	}
	for _, s := range sections {
		_, table, ok := strings.Cut(s.body, buttonPartsLead)
		if !ok {
			continue
		}
		for _, row := range mdTable(strings.SplitN(table, "\n\n", 3)[1]) {
			for _, m := range mdCode.FindAllStringSubmatch(row[0], -1) {
				p := parts[m[1]]
				if p == nil {
					return fmt.Errorf("README.md %q table: %s is not a part", buttonPartsLead, m[1])
				}
				if p.KitAdds {
					continue
				}
				for _, name := range []string{"data-variant", "data-size"} {
					p.Attributes[name] = button[name]
				}
			}
		}
		return nil
	}
	return fmt.Errorf("README.md: no %q table", buttonPartsLead)
}

func catalogPatterns(root string, cat *catalog) ([]catPattern, error) {
	owner := map[string]string{}
	for _, c := range cat.Components {
		for _, p := range c.Parts {
			owner["slot:"+p.Slot] = c.Name
		}
		for _, k := range c.KitAdds {
			owner["slot:"+k] = c.Name
		}
		for a := range c.PartAttributes {
			owner["attr:"+a] = c.Name
		}
	}
	dirs, err := os.ReadDir(filepath.Join(root, catalogPattern))
	if errors.Is(err, os.ErrNotExist) {
		return []catPattern{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []catPattern{}
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") {
			continue
		}
		dir := filepath.Join(root, catalogPattern, d.Name())
		page, err := os.ReadFile(filepath.Join(dir, "page.md"))
		if err != nil {
			return nil, err
		}
		front, _, ok := strings.Cut(strings.TrimPrefix(string(page), "---\n"), "\n---\n")
		if !strings.HasPrefix(string(page), "---\n") || !ok {
			return nil, fmt.Errorf("%s/page.md: no front matter", d.Name())
		}
		p := catPattern{Name: d.Name(), Docs: catalogSite + "/docs/ai-elements/" + d.Name() + "/", DocsMarkdown: catalogSite + "/docs/ai-elements/" + d.Name() + ".md"}
		for _, line := range strings.Split(front, "\n") {
			if v, ok := strings.CutPrefix(line, "title: "); ok {
				p.Title = v
			} else if v, ok := strings.CutPrefix(line, "description: "); ok {
				p.Description = v
			}
		}
		used := map[string]bool{}
		files, err := filepath.Glob(filepath.Join(dir, "examples", "*.html"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			bs, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			walkNodes(parseFragment(string(bs)), func(n *htmlNode) {
				for _, a := range n.attrs {
					key := "attr:" + a[0]
					if a[0] == "data-slot" {
						key = "slot:" + a[1]
					}
					if c := owner[key]; c != "" {
						used[c] = true
					}
				}
			})
		}
		scripts, err := filepath.Glob(filepath.Join(dir, "examples", "*.js"))
		if err != nil {
			return nil, err
		}
		for _, f := range scripts {
			bs, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			for _, m := range patternSlot.FindAllStringSubmatch(string(bs), -1) {
				if c := owner["slot:"+m[1]]; c != "" {
					used[c] = true
				}
			}
		}
		for _, c := range cat.Components {
			if used[c.Name] {
				p.Components = append(p.Components, c.Name)
			}
		}
		if p.Title == "" || p.Description == "" || len(p.Components) == 0 {
			return nil, fmt.Errorf("%s: a pattern needs a title, a description, and examples with kit parts", d.Name())
		}
		out = append(out, p)
	}
	return out, nil
}

type lintComp struct {
	G string   `json:"g"`
	N []string `json:"n,omitempty"`
	J bool     `json:"j,omitempty"`
	O catAttrs `json:"o,omitempty"`
}

type lintSlot struct {
	C string   `json:"c"`
	I bool     `json:"i,omitempty"`
	K bool     `json:"k,omitempty"`
	A catAttrs `json:"a,omitempty"`
	S []string `json:"s,omitempty"`
}

func markupLint(src string, cat *catalog) ([]byte, error) {
	head := "(() => {\n"
	body, ok := strings.CutPrefix(src, head)
	if !ok {
		return nil, fmt.Errorf("%s: must start with %q", catalogLintSrc, head)
	}
	t := struct {
		Global catAttrs            `json:"global"`
		Kit    []string            `json:"kit"`
		Shared []string            `json:"shared"`
		Parts  catAttrs            `json:"parts"`
		Comps  map[string]lintComp `json:"comps"`
		Slots  map[string]lintSlot `json:"slots"`
	}{cat.Global, sortedKeys(catalogKitGlobal), catalogOptionAttrs, catAttrs{}, map[string]lintComp{}, map[string]lintSlot{}}
	for _, c := range cat.Components {
		lc := lintComp{G: c.Group, N: c.Needs, J: c.JS, O: c.Options}
		for _, p := range c.Parts {
			t.Slots[p.Slot] = lintSlot{C: c.Name, I: p.inner && c.JS, K: p.KitAdds, A: p.Attributes, S: p.State}
		}
		for k, v := range c.PartAttributes {
			t.Parts[k] = v
		}
		t.Comps[c.Name] = lc
	}
	table, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	return []byte(head + "  const T = " + string(table) + "\n" + body), nil
}

func catalogJSON(cat *catalog) ([]byte, error) {
	raw, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return nil, err
	}
	var out, item bytes.Buffer
	in := false
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case !in && line == "    {":
			in = true
			item.Reset()
			item.WriteString(line)
		case in:
			item.WriteString(line)
			if strings.HasPrefix(line, "    }") {
				in = false
				body, comma := strings.CutSuffix(item.String(), ",")
				var c bytes.Buffer
				if err := json.Compact(&c, []byte(body)); err != nil {
					return nil, err
				}
				out.WriteString("    ")
				out.Write(c.Bytes())
				if comma {
					out.WriteByte(',')
				}
				out.WriteByte('\n')
			}
		default:
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return append(bytes.TrimRight(out.Bytes(), "\n"), '\n'), nil
}

func (b *catalogBuild) events(sections []mdSection) (map[string][]catEvent, error) {
	out := map[string][]catEvent{}
	seen := map[string]bool{}
	for _, s := range sections {
		if s.title != "Events" {
			continue
		}
		for _, row := range mdTable(s.body) {
			if len(row) != 3 {
				continue
			}
			var names []string
			for _, m := range mdCode.FindAllStringSubmatch(row[0], -1) {
				names = append(names, m[1])
			}
			targets := mdCode.FindAllStringSubmatch(row[1], -1)
			detail := []string{}
			if m := eventDetailRe.FindStringSubmatch(row[2]); m != nil {
				for _, f := range splitTop(m[1], ',') {
					f, _, _ = strings.Cut(strings.TrimSpace(f), ":")
					detail = append(detail, strings.TrimSpace(f))
				}
			}
			for i, name := range names {
				prefix, _, ok := strings.Cut(name, ":")
				c := b.t.component(prefix)
				if !ok || c == "" {
					return nil, fmt.Errorf("README.md Events: %s has no component", name)
				}
				target := row[1]
				if len(targets) == len(names) {
					target = targets[i][1]
				} else if len(targets) == 1 {
					target = targets[0][1]
				}
				seen[name] = true
				notes := mdAnchor.ReplaceAllString(row[2], "]("+catalogRepo+"#")
				if notes == "—" || eventDetailOnlyRe.MatchString(notes) {
					notes = ""
				}
				out[c] = append(out[c], catEvent{Name: name, Target: target, Detail: detail, Cancelable: strings.Contains(row[2], "cancelable"), Notes: notes})
			}
		}
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("README.md: no Events table")
	}
	var missing []string
	for name := range b.jsEvents {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("README.md Events table misses kit events: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func (b *catalogBuild) exports(sections []mdSection) []catExport {
	var out []catExport
	for _, s := range sections {
		if s.title != "Core exports" && s.title != "Component exports" {
			continue
		}
		for _, row := range mdTable(s.body) {
			if len(row) != 3 {
				continue
			}
			name := strings.Trim(row[0], "`")
			sig := strings.ReplaceAll(row[1], "`", "")
			e := catExport{Name: name, Module: "clanker-ui.js", Signature: sig, Notes: mdAnchor.ReplaceAllString(row[2], "]("+catalogRepo+"#")}
			if slices.Contains([]string{"chart", "sparkline", "statTile"}, name) {
				e.Module = "clanker-ui-chart.js"
				e.Component = "chart"
			} else if name == "codeBlockHighlight" {
				e.Module = "clanker-ui-code.js"
				e.Component = "code-block"
			} else {
				for _, c := range b.t.camel {
					if name == c || strings.HasPrefix(name, c) && len(name) > len(c) && name[len(c)] >= 'A' && name[len(c)] <= 'Z' {
						if n, ok := b.t.byCase[c]; ok {
							if _, comp := b.t.group[n]; comp {
								e.Component = n
								break
							}
						}
					}
				}
			}
			out = append(out, e)
		}
	}
	return out
}

func (b *catalogBuild) component(c string, navTitle map[string]string, events []catEvent, exports []catExport, examples map[string]string) (catComponent, error) {
	d := b.data[c]
	page := c
	if p, ok := catalogDocsPage[c]; ok {
		page = p
	}
	title := navTitle[page]
	if title == "" {
		title = strings.ToUpper(c[:1]) + strings.ReplaceAll(c[1:], "-", " ")
	}
	comp := catComponent{
		Name:           c,
		Title:          title,
		Group:          b.t.group[c],
		Needs:          []string{},
		Events:         events,
		Exports:        []string{},
		Keyboard:       []string{},
		KitAdds:        []string{},
		Parts:          []catPart{},
		PartAttributes: b.boolNorm(b.boolean(d.partAttr).idJSON(), d.partAttr, ""),
		Docs:           catalogSite + "/docs/components/" + page + "/",
		DocsMarkdown:   catalogSite + "/" + catalogCompDir + "/" + c + ".md",
		Readme:         catalogCompDir + "/" + c + ".md",
	}
	if comp.Events == nil {
		comp.Events = []catEvent{}
	}
	if comp.Group != "core" {
		comp.Needs = append(comp.Needs, "core")
	}
	comp.Needs = append(comp.Needs, b.t.needs[c]...)
	for _, e := range exports {
		if e.Component == c || worksFor(exports, e.Component, c) {
			comp.Exports = append(comp.Exports, e.Name)
		}
	}
	slots := map[string]bool{}
	for s := range b.cssSlots {
		if b.t.component(s) == c {
			slots[s] = true
		}
	}
	for _, set := range []map[string]bool{b.defined, b.made, b.markup, b.named} {
		for s := range set {
			if b.t.component(s) == c {
				slots[s] = true
			}
		}
	}
	for s := range d.parts {
		slots[s] = true
	}
	for s := range d.state {
		slots[s] = true
	}
	names := sortedKeys(slots)
	sort.SliceStable(names, func(i, j int) bool { return names[i] == c && names[j] != c })
	for _, s := range names {
		p := catPart{Slot: s, Root: s == c, JS: b.defined[s], Attributes: catAttrs{}, State: []string{}, inner: b.inside[s] && !b.outside[s]}
		if b.made[s] && !b.markup[s] || slices.Contains(catalogKitMade, s) {
			p.KitAdds = true
			comp.KitAdds = append(comp.KitAdds, s)
		}
		if a := d.parts[s]; a != nil && !p.KitAdds {
			p.Attributes = b.boolNorm(b.boolean(a).json(), a, s)
		}
		for name := range d.state[s] {
			if pc := b.t.partComponent(strings.TrimPrefix(name, "data-")); pc != "" && pc != c && b.data[pc].partAttr[name] != nil {
				continue
			}
			if d.parts[s] == nil || d.parts[s][name] == nil {
				p.State = append(p.State, name)
			}
		}
		for name := range d.stateDoc[s] {
			if (d.parts[s] == nil || d.parts[s][name] == nil) && d.state[s][name] == nil && b.global[name] == nil && !p.KitAdds {
				p.State = append(p.State, name)
			}
		}
		if p.KitAdds {
			for name := range d.parts[s] {
				if !slices.Contains(p.State, name) {
					p.State = append(p.State, name)
				}
			}
		}
		sort.Strings(p.State)
		p.StateVals, p.css = b.stateValues(d, s, p.State)
		comp.Parts = append(comp.Parts, p)
		if p.JS || p.KitAdds {
			comp.JS = true
		}
	}
	if len(comp.Events) > 0 || len(comp.Exports) > 0 {
		comp.JS = true
	}
	opts := attrSet{}
	for name, a := range d.options {
		if !b.authored(d, name) {
			opts[name] = a
		}
	}
	comp.Options = b.boolNorm(b.boolean(opts).json(), opts, "")
	seen := map[string]bool{}
	for _, s := range d.sections {
		for _, line := range b.sectionLines(s) {
			if !slices.Contains(b.lineComps(s, line), c) {
				continue
			}
			for _, sentence := range sentences(line) {
				if keyWord.MatchString(stripCode(sentence)) && !seen[sentence] && !migration.MatchString(sentence) {
					seen[sentence] = true
					comp.Keyboard = append(comp.Keyboard, sentence)
				}
			}
		}
	}
	var scripts []string
	for _, s := range d.sections {
		for _, m := range mdJSFence.FindAllStringSubmatch(s.body, -1) {
			scripts = append(scripts, dedent(m[1]))
		}
	}
	comp.Script = strings.Join(scripts, "\n\n")
	switch {
	case examples[c] != "":
		comp.Example = examples[c]
		comp.ExampleSource = catalogExDir + "/" + c + ".html"
	case d.fence != "":
		comp.Example = firstValues(fenceExample(d.fence, c, b.t))
		comp.ExampleSource = "README.md#" + d.sections[0].slug
	default:
		return comp, fmt.Errorf("%s: no example; add an html fence to its README section or %s/%s.html", c, catalogExDir, c)
	}
	return comp, nil
}

func worksFor(exports []catExport, owner, c string) bool {
	for _, e := range exports {
		if e.Component == owner && strings.HasPrefix(e.Notes, "Works for ") && strings.Contains(e.Notes, "`"+c+"`") {
			return true
		}
	}
	return false
}
