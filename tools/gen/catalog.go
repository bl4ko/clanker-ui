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
	"strconv"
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

type mdSection struct {
	level       int
	title, slug string
	body        string
	comps       []string
}

var (
	mdHeading   = regexp.MustCompile(`^(#{1,6}) (.+)$`)
	mdCode      = regexp.MustCompile("`([^`]+)`")
	mdFence     = regexp.MustCompile("(?s)```html\n(.*?)\n[ \t]*```")
	mdJSFence   = regexp.MustCompile("(?s)```js\n(.*?)\n[ \t]*```")
	mdAnchor    = regexp.MustCompile(`\]\(#`)
	mdTextFence = regexp.MustCompile("(?s)```text\n(.*?)\n[ \t]*```")
	valueList   = regexp.MustCompile(`^[A-Za-z0-9./-]*(\|[A-Za-z0-9./-]*)+$`)
	attrCode    = regexp.MustCompile(`^(data-[a-z0-9-]+)(?:="([^"]*)")?$`)
	catDefine   = regexp.MustCompile(`define\("([a-z0-9-]+)"`)
	jsMadeSlot  = regexp.MustCompile(`"data-slot": *"([a-z0-9-]+)"|setAttribute\("data-slot", "([a-z0-9-]+)"\)|dataset\.slot = "([a-z0-9-]+)"`)
	jsEmit      = regexp.MustCompile(`emit\([^,()]*(?:\([^()]*\))?[^,()]*, *"([a-z-]+:[a-z-]+)"|"([a-z-]+:(?:open|close|change))"`)
	jsSetAttr   = regexp.MustCompile(`(?:setAttribute|toggleAttribute)\("(data-[a-z0-9-]+)"|dataset\.([a-zA-Z]+) *=[^=]`)
	jsReadAttr  = regexp.MustCompile(`(?:hasAttribute|getAttribute)\("(data-[a-z0-9-]+)"\)`)
	jsFlagAttr  = regexp.MustCompile(`\bflag\([^,()]+, "(data-[a-z0-9-]+)"\)`)
	jsNotFalse  = regexp.MustCompile(`(?:hasAttribute\("(data-[a-z0-9-]+)"\)|(?:getAttribute|get)\("(data-[a-z0-9-]+)"\) !== "false"|dataset\.([a-zA-Z]+) !== "false")`)
	jsReadVar      = regexp.MustCompile(`const (\w+) = [\w.?]+\.getAttribute\("(data-[a-z0-9-]+)"\)`)
	jsBareAttr     = regexp.MustCompile(`\[(data-[a-z0-9-]+)\][^"'\x60]*["'\x60]`)
	jsPartDefaults = regexp.MustCompile(`partDefaults\("([a-z0-9-]+)", \{([^}]*)\}\)`)
	jsDefaultPair  = regexp.MustCompile(`"(data-[a-z0-9-]+)": *"([^"]*)"`)
	jsWroteAttr    = regexp.MustCompile(`(?:setAttribute|toggleAttribute|removeAttribute)\("(data-[a-z0-9-]+)"|"(data-[a-z0-9-]+)": |dataset\.([a-zA-Z]+) *=[^=]`)
	keyWord     = regexp.MustCompile(`\b(Keyboard|Keys|Up|Down|Enter|Escape|Esc|Space|Arrow(?:Up|Down|Left|Right)?|arrows?|Home|End|Page ?Up|Page ?Down|Backspace|Delete|F6|Shift\+F10|Ctrl|Cmd|Alt\+[A-Za-z]+|Shift\+[A-Za-z]+|Tab)\b`)
	slugDrop    = regexp.MustCompile(`[^a-z0-9 _-]`)
)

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

func mdSlug(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = slugDrop.ReplaceAllString(s, "")
	return strings.ReplaceAll(s, " ", "-")
}

func mdSections(src string) []mdSection {
	var out []mdSection
	var cur *mdSection
	var body strings.Builder
	fence := ""
	flush := func() {
		if cur != nil {
			cur.body = body.String()
			out = append(out, *cur)
		}
		body.Reset()
	}
	for _, line := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			ticks := trim[:len(trim)-len(strings.TrimLeft(trim, "`"))]
			switch {
			case fence == "":
				fence = ticks
			case ticks == fence && strings.TrimLeft(trim, "`") == "":
				fence = ""
			}
		}
		if m := mdHeading.FindStringSubmatch(line); m != nil && fence == "" {
			flush()
			cur = &mdSection{level: len(m[1]), title: m[2], slug: mdSlug(m[2])}
			continue
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	flush()
	return out
}

type htmlNode struct {
	tag        string
	attrs      [][2]string
	start, end int
	children   []*htmlNode
}

var (
	htmlTag  = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^\s=>/"']+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>"']+))?)*)\s*(/?)>`)
	htmlAttr = regexp.MustCompile(`([^\s=>/"']+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>"']+)))?`)
	htmlVoid = map[string]bool{"input": true, "img": true, "br": true, "hr": true, "meta": true, "link": true, "source": true, "col": true, "area": true, "wbr": true, "base": true, "embed": true, "track": true, "path": true, "circle": true, "rect": true, "line": true}
)

func parseFragment(src string) []*htmlNode {
	root := &htmlNode{}
	stack := []*htmlNode{root}
	for _, m := range htmlTag.FindAllStringSubmatchIndex(src, -1) {
		closing := src[m[2]:m[3]] == "/"
		tag := strings.ToLower(src[m[4]:m[5]])
		if closing {
			for i := len(stack) - 1; i > 0; i-- {
				if stack[i].tag == tag {
					for _, n := range stack[i:] {
						n.end = m[1]
					}
					stack = stack[:i]
					break
				}
			}
			continue
		}
		n := &htmlNode{tag: tag, start: m[0], end: m[1]}
		for _, a := range htmlAttr.FindAllStringSubmatch(src[m[6]:m[7]], -1) {
			v := a[2] + a[3] + a[4]
			n.attrs = append(n.attrs, [2]string{strings.ToLower(a[1]), v})
		}
		parent := stack[len(stack)-1]
		parent.children = append(parent.children, n)
		if !htmlVoid[tag] && src[m[8]:m[9]] != "/" {
			stack = append(stack, n)
		}
	}
	for _, n := range stack[1:] {
		n.end = len(src)
	}
	return root.children
}

func (n *htmlNode) attr(name string) (string, bool) {
	for _, a := range n.attrs {
		if a[0] == name {
			return a[1], true
		}
	}
	return "", false
}

func walkNodes(nodes []*htmlNode, fn func(*htmlNode)) {
	for _, n := range nodes {
		fn(n)
		walkNodes(n.children, fn)
	}
}

type attrInfo struct {
	values map[string]bool
	list   bool
}

type attrSet map[string]*attrInfo

func (s attrSet) add(name, value string) {
	a := s[name]
	if a == nil {
		a = &attrInfo{values: map[string]bool{}}
		s[name] = a
	}
	if valueList.MatchString(value) {
		a.list = true
		for _, v := range strings.Split(value, "|") {
			a.values[v] = true
		}
		return
	}
	a.values[value] = true
}

func (s attrSet) addCode(code string, m []string) {
	if strings.Contains(code, "=") {
		s.add(m[1], m[2])
	} else {
		s.mention(m[1])
	}
}

func (s attrSet) mention(name string) {
	if s[name] == nil {
		s[name] = &attrInfo{values: map[string]bool{}}
	}
}

func (s attrSet) addEnum(name, value string) {
	s.add(name, value)
	s[name].list = true
}

func (s attrSet) json() catAttrs {
	out := catAttrs{}
	for name, a := range s {
		vals := sortedKeys(a.values)
		switch {
		case a.list || slices.Contains(catalogOptionAttrs, name) && len(vals) > 0 && !(len(vals) == 1 && vals[0] == ""):
			out[name] = vals
		case len(vals) == 0:
			out[name] = "any"
		case len(vals) == 1 && vals[0] == "":
			out[name] = "boolean"
		case boolWords(vals):
			out[name] = append([]string{"false", "true"}, func() []string {
				if a.values[""] {
					return []string{""}
				}
				return nil
			}()...)
		case allNumbers(vals):
			out[name] = "number"
		default:
			out[name] = "string"
		}
	}
	return out
}

func (s attrSet) idJSON() catAttrs {
	out := s.json()
	for name, v := range out {
		if v == "string" {
			out[name] = "id"
		}
	}
	return out
}

func boolWords(vals []string) bool {
	for _, v := range vals {
		if v != "" && v != "true" && v != "false" {
			return false
		}
	}
	return true
}

func allNumbers(vals []string) bool {
	for _, v := range vals {
		if v == "" {
			continue
		}
		if _, err := strconv.ParseFloat(v, 64); err != nil {
			return false
		}
	}
	return true
}

type compData struct {
	sections []mdSection
	parts    map[string]attrSet
	state    map[string]attrSet
	stateDoc map[string]attrSet
	vals     attrSet
	partAttr attrSet
	options  attrSet
	fence    string
}

func newCompData() *compData {
	return &compData{parts: map[string]attrSet{}, state: map[string]attrSet{}, stateDoc: map[string]attrSet{}, vals: attrSet{}, partAttr: attrSet{}, options: attrSet{}}
}

func (d *compData) part(slot string) attrSet {
	if d.parts[slot] == nil {
		d.parts[slot] = attrSet{}
	}
	return d.parts[slot]
}

type catalogBuild struct {
	t          *groupTable
	data       map[string]*compData
	global     attrSet
	markup     map[string]bool
	defined    map[string]bool
	made       map[string]bool
	jsSet      map[string]bool
	jsReadOnly map[string]bool
	flags      map[string]bool
	cssBare    map[string]bool
	cssValued  map[string]bool
	cssSlots   map[string]bool
	jsEvents   map[string]bool
	listedPart map[string]bool
	named      map[string]bool
	fences     bool
	inside     map[string]bool
	outside    map[string]bool
	cssOn      map[string]attrSet
	jsBare     map[string]bool
}

func (b *catalogBuild) markupElem(n *htmlNode) {
	slot, _ := n.attr("data-slot")
	comp := b.t.component(slot)
	if slot != "" && comp != "" {
		b.markup[slot] = true
	}
	for _, a := range n.attrs {
		name, value := a[0], a[1]
		if name == "data-slot" || b.global[name] != nil || catalogKitGlobal[name] || strings.HasPrefix(name, "data-string-") {
			continue
		}
		if pc := b.t.partComponent(strings.TrimPrefix(name, "data-")); strings.HasPrefix(name, "data-") && pc != "" && pc != comp && !strings.HasPrefix(comp, pc+"-") {
			b.data[pc].partAttr.add(name, value)
			continue
		}
		if comp == "" {
			continue
		}
		if !strings.HasPrefix(name, "data-") && (catalogGeneric[name] || strings.HasPrefix(name, "aria-")) {
			continue
		}
		b.data[comp].part(slot).add(name, value)
	}
}

func (b *catalogBuild) nesting(src string) {
	var walk func(nodes []*htmlNode, up []string)
	walk = func(nodes []*htmlNode, up []string) {
		for _, n := range nodes {
			next := up
			if slot, _ := n.attr("data-slot"); slot != "" {
				if c := b.t.component(slot); c != "" && c != slot {
					b.inside[slot] = b.inside[slot] || slices.Contains(up, c)
					b.outside[slot] = b.outside[slot] || !slices.Contains(up, c)
				}
				next = append(slices.Clip(up), b.t.component(slot))
			}
			walk(n.children, next)
		}
	}
	walk(parseFragment(src), nil)
}

func (b *catalogBuild) markupHTML(src string) {
	walkNodes(parseFragment(src), b.markupElem)
}

func (b *catalogBuild) fenceHTML(src string) {
	if b.fences {
		b.markupHTML(src)
		return
	}
	walkNodes(parseFragment(src), func(n *htmlNode) {
		if slot, _ := n.attr("data-slot"); b.t.component(slot) != "" {
			b.markup[slot] = true
		}
	})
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
	b := &catalogBuild{t: t, data: map[string]*compData{}, global: attrSet{}, markup: map[string]bool{}, defined: map[string]bool{}, made: map[string]bool{}, jsSet: map[string]bool{}, jsReadOnly: map[string]bool{}, flags: map[string]bool{}, cssBare: map[string]bool{}, cssValued: map[string]bool{}, cssSlots: map[string]bool{}, jsEvents: map[string]bool{}, listedPart: map[string]bool{}, named: map[string]bool{}, inside: map[string]bool{}, outside: map[string]bool{}, cssOn: map[string]attrSet{}, jsBare: map[string]bool{}, fences: fences}
	for _, c := range t.order {
		b.data[c] = newCompData()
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

var (
	catalogStart = regexp.MustCompile(`^(?:<!-- catalog:([a-z]+) -->|\{\{catalog "([a-z]+)"\}\})$`)
	catalogEnd   = regexp.MustCompile(`^(?:<!-- /catalog:([a-z]+) -->|\{\{/catalog\}\})$`)
	catalogMark  = regexp.MustCompile(`(?m)^(?:<!-- /?catalog:[a-z]+ -->|\{\{/?catalog(?: "[a-z]+")?\}\})\n\n?`)
)

func fillRegions(name, src string, gen func(kind string) (string, error)) (string, error) {
	lines := strings.SplitAfter(src, "\n")
	var b strings.Builder
	for i := 0; i < len(lines); i++ {
		b.WriteString(lines[i])
		line := strings.TrimSuffix(lines[i], "\n")
		m := catalogStart.FindStringSubmatch(line)
		if m == nil {
			if catalogEnd.MatchString(line) {
				return "", fmt.Errorf("%s:%d: region end without a start", name, i+1)
			}
			continue
		}
		kind := m[1] + m[2]
		end := "{{/catalog}}"
		if m[1] != "" {
			end = "<!-- /catalog:" + kind + " -->"
		}
		j := i + 1
		for j < len(lines) && strings.TrimSuffix(lines[j], "\n") != end {
			if l := strings.TrimSuffix(lines[j], "\n"); catalogStart.MatchString(l) || catalogEnd.MatchString(l) {
				return "", fmt.Errorf("%s:%d: region %s is not closed with %s", name, i+1, kind, end)
			}
			j++
		}
		if j == len(lines) {
			return "", fmt.Errorf("%s:%d: region %s is not closed with %s", name, i+1, kind, end)
		}
		body, err := gen(kind)
		if err != nil {
			return "", fmt.Errorf("%s:%d: %w", name, i+1, err)
		}
		b.WriteString("\n" + body + "\n" + lines[j])
		i = j
	}
	return b.String(), nil
}

func docsRegions(root string, cat *catalog, t *groupTable, files map[string][]byte) error {
	comps := map[string]catComponent{}
	for _, c := range cat.Components {
		comps["docs/content"+strings.TrimPrefix(c.Docs, catalogSite+"/docs")+"page.md"] = c
	}
	return filepath.WalkDir(filepath.Join(root, "docs", "content"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "page.md" {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		c, isComp := comps[rel]
		used := map[string]bool{}
		out, err := fillRegions(rel, string(src), func(kind string) (string, error) {
			used[kind] = true
			switch {
			case kind == "groups":
				return t.markdown(), nil
			case kind == "events" && isComp && len(c.Events) > 0:
				return eventsTable(c), nil
			case kind == "exports" && isComp && len(c.Exports) > 0:
				return exportsList(cat, c), nil
			}
			return "", fmt.Errorf("the catalog has no %s for this page", kind)
		})
		if err != nil {
			return err
		}
		if isComp && len(c.Events) > 0 && !used["events"] {
			return fmt.Errorf("%s: no {{catalog \"events\"}} region for the events of %s", rel, c.Name)
		}
		if isComp && len(c.Exports) > 0 && !used["exports"] {
			return fmt.Errorf("%s: no {{catalog \"exports\"}} region for the exports of %s", rel, c.Name)
		}
		if len(used) > 0 {
			files[rel] = []byte(out)
		}
		return nil
	})
}

func eventsTable(c catComponent) string {
	root := c.Name
	for _, p := range c.Parts {
		if p.Root {
			root = p.Slot
		}
	}
	var b strings.Builder
	b.WriteString("| Event | Target | Detail |\n| --- | --- | --- |\n")
	for _, e := range c.Events {
		target := e.Target
		if target == "root" {
			target = root
		}
		detail := e.Notes
		if detail == "" && len(e.Detail) > 0 {
			detail = "`{ " + strings.Join(e.Detail, ", ") + " }`"
			if e.Cancelable {
				detail += ", cancelable"
			}
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", e.Name, target, cell(detail))
	}
	return b.String()
}

func exportsList(cat *catalog, c catComponent) string {
	module := "clanker-ui.js"
	var list strings.Builder
	for _, name := range c.Exports {
		for _, e := range cat.Exports {
			if e.Name == name {
				module = e.Module
				fmt.Fprintf(&list, "- `%s`", e.Signature)
				if e.Notes != "" {
					fmt.Fprintf(&list, ": %s", e.Notes)
				}
				list.WriteString("\n")
			}
		}
	}
	return "Import these functions from `" + module + "`.\n\n" + list.String()
}

var (
	iconEntry   = regexp.MustCompile(`(?m)^  "([a-z0-9-]+)": \[`)
	iconAliases = regexp.MustCompile(`(?m)^const ICON_ALIASES = \{(.*)\}$`)
	iconAlias   = regexp.MustCompile(`"?([a-z0-9-]+)"?: "([a-z0-9-]+)"`)
	lucideVer   = regexp.MustCompile(`icon paths from Lucide ([0-9.]+)`)
)

func iconsMarkdown(js, notices string) (string, error) {
	start := strings.Index(js, "const ICONS = {\n")
	end := strings.Index(js[max(start, 0):], "\n}\n")
	if start < 0 || end < 0 {
		return "", fmt.Errorf("clanker-ui.js: no ICONS table")
	}
	var names []string
	for _, m := range iconEntry.FindAllStringSubmatch(js[start:start+end], -1) {
		names = append(names, m[1])
	}
	am := iconAliases.FindStringSubmatch(js)
	ver := lucideVer.FindStringSubmatch(notices)
	if len(names) == 0 || am == nil || ver == nil {
		return "", fmt.Errorf("clanker-ui.js: icon names, aliases, or the Lucide version not found")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Icons\n\nThe kit has %d [Lucide](https://lucide.dev/icons/) %s icons. Write `<svg data-lucide=\"<name>\"></svg>` or call `icon(\"<name>\")`; the names are also in the `iconNames` export. An unknown name logs one `console.warn` per name and renders an empty `<svg>`; it does not throw.\n\n", len(names), ver[1])
	b.WriteString("## Names\n\n")
	for i, n := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "`%s`", n)
	}
	b.WriteString("\n\n## Aliases\n\nOld Lucide names that show the icon on the right:\n\n")
	for i, m := range iconAlias.FindAllStringSubmatch(am[1], -1) {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "`%s` → `%s`", m[1], m[2])
	}
	b.WriteString("\n\n## Add an icon\n\nCopy the icon node of a Lucide icon (lucide.dev: the icon page, or `lucide-static/icon-nodes.json`) and register it once, before or after the markup that uses it:\n\n```js\nimport { registerIcons } from \"/vendor/clanker-ui/clanker-ui.min.js\"\n\nregisterIcons({\n  \"ship\": [\n    [\"path\", { d: \"M12 2v2\" }],\n    [\"path\", { d: \"M12 9.189V13\" }],\n    [\"path\", { d: \"M19 12V6a2 2 0 00-2-2H7a2 2 0 00-2 2v6\" }],\n    [\"path\", { d: \"M19.38 19A11.6 11.6 0 0021 13l-8.188-3.639a2 2 0 00-1.624 0L3 13.001a11.6 11.6 0 002.81 7.76\" }],\n    [\"path\", { d: \"M2 20c.6.5 1.2 1 2.5 1 2.5 0 2.5-2 5-2 1.3 0 1.9.5 2.5 1s1.2 1 2.5 1c2.5 0 2.5-2 5-2 1.3 0 1.9.5 2.5 1\" }],\n  ],\n})\n```\n\n- Each node is a path `d` string or a `[tag, attrs]` pair. Tags: `path`, `circle`, `rect`, `line`, `polyline`, `polygon`, `ellipse`. Attributes: geometry, `fill`, `stroke*`, `fill-rule`, `clip-rule`, `opacity`, `transform`. Other tags or attributes throw a `TypeError`. The icon uses the Lucide frame: `viewBox=\"0 0 24 24\"`, `stroke=\"currentColor\"`, stroke width 2, `fill=\"none\"`.\n- Names are lowercase words joined by `-`. A name that the kit already has (or an alias) throws.\n- The kit fills `<svg data-lucide>` elements with the new names that are already in the page. `iconNames` includes the new names.\n- The kit builds the SVG with DOM calls, so this works under the strict CSP and Trusted Types. Do not inline SVG markup with `innerHTML`.\n")
	return b.String(), nil
}

var patternSlot = regexp.MustCompile(`"data-slot":\s*"([a-z0-9-]+)"`)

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
		files, _ := filepath.Glob(filepath.Join(dir, "examples", "*.html"))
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
		scripts, _ := filepath.Glob(filepath.Join(dir, "examples", "*.js"))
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

func firstParagraph(readme string) string {
	for _, p := range strings.Split(readme, "\n\n") {
		p = strings.TrimSpace(p)
		if p != "" && !strings.HasPrefix(p, "#") {
			p = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`).ReplaceAllString(p, "$1")
			return strings.Join(strings.Fields(p), " ")
		}
	}
	return ""
}

func (b *catalogBuild) mirror() {
	for _, m := range catalogMirror {
		src, dst := b.data[m[0]], b.data[m[1]]
		for slot, attrs := range src.parts {
			to := m[1] + strings.TrimPrefix(slot, m[0])
			for name, a := range attrs {
				dst.part(to).mention(name)
				for v := range a.values {
					dst.part(to).add(name, v)
				}
				if a.list {
					dst.part(to)[name].list = true
				}
			}
		}
		for name, a := range src.options {
			if dst.options[name] == nil {
				dst.options[name] = a
			}
		}
		for slot, attrs := range src.stateDoc {
			dst.stateDoc[m[1]+strings.TrimPrefix(slot, m[0])] = attrs
		}
	}
}

func (b *catalogBuild) sectionComps(s mdSection) []string {
	if s.level < 3 || s.level > 4 {
		return nil
	}
	if c, ok := catalogTitleComps[s.title]; ok {
		return c
	}
	var out []string
	title := strings.ReplaceAll(s.title, " and ", ", ")
	for _, piece := range strings.Split(title, ",") {
		name := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(piece)), " ", "-")
		if _, ok := b.t.group[name]; !ok {
			return nil
		}
		out = append(out, name)
	}
	return out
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

func mdTable(body string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "| ---") {
			continue
		}
		line = strings.ReplaceAll(line, `\|`, "\x00")
		var cells []string
		for _, c := range strings.Split(strings.Trim(line, "|"), "|") {
			cells = append(cells, strings.TrimSpace(strings.ReplaceAll(c, "\x00", "|")))
		}
		rows = append(rows, cells)
	}
	if len(rows) > 0 {
		rows = rows[1:]
	}
	return rows
}

func (b *catalogBuild) scanJS(src string) {
	for _, m := range catDefine.FindAllStringSubmatch(src, -1) {
		b.defined[m[1]] = true
	}
	for _, m := range jsMadeSlot.FindAllStringSubmatch(src, -1) {
		b.made[m[1]+m[2]+m[3]] = true
	}
	for _, s := range catalogKitMade {
		b.made[s] = true
	}
	for _, m := range jsSetAttr.FindAllStringSubmatch(src, -1) {
		if m[1] != "" {
			b.jsSet[m[1]] = true
		} else {
			b.jsSet[attrName(m[2])] = true
		}
	}
	for _, m := range jsEmit.FindAllStringSubmatch(src, -1) {
		b.jsEvents[m[1]+m[2]] = true
	}
	wrote := map[string]bool{}
	for _, m := range jsWroteAttr.FindAllStringSubmatch(src, -1) {
		if m[3] != "" {
			wrote[attrName(m[3])] = true
		} else {
			wrote[m[1]+m[2]] = true
		}
	}
	for _, m := range jsReadAttr.FindAllStringSubmatch(src, -1) {
		if !wrote[m[1]] {
			b.jsReadOnly[m[1]] = true
		}
	}
	for _, m := range jsFlagAttr.FindAllStringSubmatch(src, -1) {
		b.flags[m[1]] = true
	}
	for _, m := range jsBareAttr.FindAllStringSubmatch(src, -1) {
		b.jsBare[m[1]] = true
	}
	for _, m := range jsNotFalse.FindAllStringSubmatch(src, -1) {
		if m[3] != "" {
			b.jsBare[attrName(m[3])] = true
		} else {
			b.jsBare[m[1]+m[2]] = true
		}
	}
	for _, m := range jsReadVar.FindAllStringSubmatch(src, -1) {
		if strings.Contains(src, " "+m[1]+` !== "false"`) {
			b.jsBare[m[2]] = true
		}
	}
	for _, m := range jsPartDefaults.FindAllStringSubmatch(src, -1) {
		c := b.t.component(m[1])
		if c == "" {
			continue
		}
		for _, p := range jsDefaultPair.FindAllStringSubmatch(m[2], -1) {
			if slices.Contains(catalogOptionAttrs, p[1]) {
				b.data[c].part(m[1]).addEnum(p[1], p[2])
			}
		}
	}
}

func (b *catalogBuild) cssOnSlot(slot, compound string) {
	for _, m := range cssAttrSel.FindAllStringSubmatch(compound, -1) {
		if m[1] == "data-slot" || m[2] != "" && m[2] != "=" {
			continue
		}
		if b.cssOn[slot] == nil {
			b.cssOn[slot] = attrSet{}
		}
		b.cssOn[slot].add(m[1], m[3])
	}
}

func (b *catalogBuild) presence(slot, name string) bool {
	if css := b.cssOn[slot][name]; css != nil {
		return css.values[""]
	}
	return b.flags[name] || b.jsBare[name] || b.cssBare[name] && !b.cssValued[name]
}

func (b *catalogBuild) boolNorm(out catAttrs, set attrSet, slot string) catAttrs {
	for name, v := range out {
		if vals, ok := v.([]string); ok && slices.Equal(vals, []string{"false", "true"}) && !set[name].values["false"] && b.presence(slot, name) {
			out[name] = "boolean"
		}
	}
	return out
}

func (b *catalogBuild) boolean(s attrSet) attrSet {
	for name, a := range s {
		if len(a.values) == 0 && !a.list && (b.flags[name] || b.cssBare[name] && !b.cssValued[name]) {
			a.values[""] = true
		}
	}
	return s
}

var cssAttrRead = regexp.MustCompile(`attr\((data-[a-z0-9-]+)`)

var cssAttrSel = regexp.MustCompile(`\[(data-[a-z0-9-]+)(?:([~|^$*]?=)["']?([^\]"']*)["']?)?\]`)

func (b *catalogBuild) scanCSS(src string) error {
	tree, err := parseCSS(src)
	if err != nil {
		return err
	}
	for _, m := range cssAttrRead.FindAllStringSubmatch(src, -1) {
		b.cssValued[m[1]] = true
	}
	var walk func(items []cssItem)
	walk = func(items []cssItem) {
		for _, it := range items {
			if it.rule == nil {
				continue
			}
			p := it.rule.prelude
			if strings.HasPrefix(p, "@") {
				if !strings.HasPrefix(p, "@keyframes") {
					walk(it.rule.items)
				}
				continue
			}
			for _, sel := range splitTop(p, ',') {
				b.cssSelector(strings.TrimSpace(sel))
				for _, m := range cssAttrSel.FindAllStringSubmatch(sel, -1) {
					if m[2] == "" {
						b.cssBare[m[1]] = true
					} else if m[2] != "=" || m[3] != "false" {
						b.cssValued[m[1]] = true
					}
				}
			}
			walk(it.rule.items)
		}
	}
	walk(tree.items)
	return nil
}

func dropContextArgs(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		loc := wherePart.FindStringIndex(s[i:])
		if loc == nil {
			b.WriteString(s[i:])
			break
		}
		start, open := i+loc[0], i+loc[1]
		depth, j := 1, open
		for ; j < len(s) && depth > 0; j++ {
			if s[j] == '(' {
				depth++
			} else if s[j] == ')' {
				depth--
			}
		}
		if depth > 0 {
			b.WriteString(s[i:])
			break
		}
		arg := s[open : j-1]
		b.WriteString(s[i:start])
		simple := true
		for _, a := range splitTop(arg, ',') {
			if t := strings.TrimSpace(a); subjectCompound(t) != t {
				simple = false
				break
			}
		}
		if simple {
			b.WriteString(s[start:open])
			b.WriteString(dropContextArgs(arg))
			b.WriteByte(')')
		}
		i = j
	}
	return b.String()
}

func compoundSlots(comp string) []string {
	var slots []string
	for _, m := range slotAttr.FindAllStringSubmatch(outsideParens(comp), -1) {
		slots = append(slots, m[1])
	}
	if len(slots) > 0 {
		return slots
	}
	for _, loc := range wherePart.FindAllStringIndex(comp, -1) {
		depth, j := 1, loc[1]
		for ; j < len(comp) && depth > 0; j++ {
			if comp[j] == '(' {
				depth++
			} else if comp[j] == ')' {
				depth--
			}
		}
		if depth > 0 {
			continue
		}
		arg := comp[loc[1] : j-1]
		parts := splitTop(arg, ',')
		var list []string
		ok := true
		for _, a := range parts {
			t := strings.TrimSpace(a)
			m := slotAttr.FindStringSubmatch(t)
			if m == nil || m[0] != t {
				ok = false
				break
			}
			list = append(list, m[1])
		}
		if ok {
			slots = append(slots, list...)
		}
	}
	return slots
}

var cssSlotCompound = regexp.MustCompile(`(?::where\()?\[data-slot="([a-z0-9-]+)"\]\)?((?:\[[^\]]*\]|:(?:where|not)\(\[[^\]]*\](?::not\(\[[^\]]*\]\))?\))*)`)

func slotSuffix(sel string, start, end int) string {
	i := end
	if i < len(sel) && sel[i] == ')' && start >= 7 && sel[start-7:start] == ":where(" {
		i++
	}
	s := i
	for i < len(sel) {
		switch sel[i] {
		case '[':
			for i < len(sel) && sel[i] != ']' {
				i++
			}
			if i < len(sel) {
				i++
			}
		case ':':
			j := i + 1
			for j < len(sel) && (sel[j] >= 'a' && sel[j] <= 'z' || sel[j] == '-') {
				j++
			}
			if j < len(sel) && sel[j] == '(' {
				depth := 1
				for j++; j < len(sel) && depth > 0; j++ {
					if sel[j] == '(' {
						depth++
					} else if sel[j] == ')' {
						depth--
					}
				}
			}
			i = j
		default:
			return sel[s:i]
		}
	}
	return sel[s:i]
}

func (b *catalogBuild) cssSelector(sel string) {
	for _, m := range cssSlotCompound.FindAllStringSubmatch(sel, -1) {
		b.cssOnSlot(m[1], m[2])
	}
	noHas := removePseudo(sel, "not", "has")
	for _, loc := range slotAttr.FindAllStringSubmatchIndex(noHas, -1) {
		slot := noHas[loc[2]:loc[3]]
		c := b.t.component(slot)
		if c == "" {
			continue
		}
		clean := dropContextArgs(removePseudo(slotSuffix(noHas, loc[0], loc[1]), "not", "has"))
		for _, a := range cssAttrSel.FindAllStringSubmatch(clean, -1) {
			if slices.Contains(catalogOptionAttrs, a[1]) && a[2] == "=" {
				b.data[c].part(slot).addEnum(a[1], a[3])
			}
		}
	}
	for rest := sel; ; {
		subj := subjectCompound(rest)
		if len(subj) == len(rest) {
			break
		}
		rest = strings.TrimRight(rest[:len(rest)-len(subj)], " >+~\n\t")
		cp := dropContextArgs(removePseudo(subjectCompound(rest), "not", "has"))
		for _, s := range compoundSlots(cp) {
			if c := b.t.component(s); c != "" {
				for _, m := range cssAttrSel.FindAllStringSubmatch(cp, -1) {
					if slices.Contains(catalogOptionAttrs, m[1]) && m[2] == "=" {
						b.data[c].part(s).addEnum(m[1], m[3])
					}
				}
			}
		}
	}
	comp := dropContextArgs(removePseudo(subjectCompound(sel), "not", "has"))
	slots := compoundSlots(comp)
	for _, slot := range slots {
		c := b.t.component(slot)
		if c == "" {
			continue
		}
		b.cssSlots[slot] = true
		d := b.data[c]
		if b.foreignContext(comp, c) {
			continue
		}
		for _, m := range cssAttrSel.FindAllStringSubmatch(comp, -1) {
			name := m[1]
			if name == "data-slot" {
				continue
			}
			if slices.Contains(catalogOptionAttrs, name) && m[2] == "=" {
				d.part(slot).addEnum(name, m[3])
				continue
			}
			if d.state[slot] == nil {
				d.state[slot] = attrSet{}
			}
			switch m[2] {
			case "":
				d.state[slot].add(name, "")
			case "=":
				d.state[slot].add(name, m[3])
			default:
				d.state[slot].mention(name)
			}
		}
	}
}

func (b *catalogBuild) foreignContext(compound, c string) bool {
	for _, m := range cssAttrSel.FindAllStringSubmatch(compound, -1) {
		if pc := b.t.partComponent(strings.TrimPrefix(m[1], "data-")); pc != "" && pc != c && !strings.HasPrefix(c, pc+"-") {
			return true
		}
	}
	return false
}

func (b *catalogBuild) scanSection(s mdSection) {
	if len(s.comps) == 0 {
		if s.title == "Parts that are other components (`asChild`)" {
			for _, m := range mdCode.FindAllStringSubmatch(stripFences(s.body), -1) {
				if am := attrCode.FindStringSubmatch(m[1]); am != nil {
					if pc := b.t.partComponent(strings.TrimPrefix(am[1], "data-")); pc != "" {
						b.listedPart[am[1]] = true
						b.data[pc].partAttr.add(am[1], am[2])
					}
				}
			}
			for _, m := range mdFence.FindAllStringSubmatch(s.body, -1) {
				b.fenceHTML(m[1])
				b.nesting(m[1])
			}
		}
		return
	}
	for _, m := range mdFence.FindAllStringSubmatch(s.body, -1) {
		b.fenceHTML(m[1])
		b.nesting(m[1])
		for _, c := range s.comps {
			if b.data[c].fence == "" && fenceExample(m[1], c, b.t) != "" {
				b.data[c].fence = m[1]
			}
		}
	}
	for _, line := range strings.Split(stripFences(s.body), "\n") {
		from := len(line)
		if loc := kitRenders.FindStringIndex(line); loc != nil {
			from = loc[0]
		}
		for _, loc := range mdCode.FindAllStringSubmatchIndex(line, -1) {
			code := line[loc[2]:loc[3]]
			if !strings.HasPrefix(code, "<") {
				continue
			}
			m := []string{"", code}
			if loc[0] > from {
				walkNodes(parseFragment(m[1]), func(n *htmlNode) {
					if slot, _ := n.attr("data-slot"); slot != "" {
						b.named[slot] = true
					}
				})
				continue
			}
			b.markupHTML(m[1])
		}
	}
	if len(s.comps) == 1 {
		for _, row := range mdTable(s.body) {
			if len(row) < 2 {
				continue
			}
			for _, code := range mdCode.FindAllStringSubmatch(row[0], -1) {
				if m := attrCode.FindStringSubmatch(code[1]); m != nil {
					b.data[s.comps[0]].part(s.comps[0]).addCode(code[1], m)
				}
			}
		}
	}
	text := stripFences(s.body)
	for _, sentence := range sentences(text) {
		state := stateSentence.MatchString(stripCode(sentence))
		for _, m := range attrOnSlot.FindAllStringSubmatch(sentence, -1) {
			for _, sc := range mdCode.FindAllStringSubmatch(m[2], -1) {
				c := b.t.component(sc[1])
				if c == "" || !slices.Contains(s.comps, c) {
					continue
				}
				for _, code := range mdCode.FindAllStringSubmatch(m[1], -1) {
					am := attrCode.FindStringSubmatch(code[1])
					switch {
					case am == nil:
					case state:
						d := b.data[c]
						if d.stateDoc[sc[1]] == nil {
							d.stateDoc[sc[1]] = attrSet{}
						}
						d.stateDoc[sc[1]].addCode(code[1], am)
					case b.global[am[1]] == nil:
						b.data[c].part(sc[1]).addCode(code[1], am)
					}
				}
			}
		}
	}
	for _, loc := range regexp.MustCompile("`([a-z0-9-]+)` \\(").FindAllStringSubmatchIndex(text, -1) {
		slot := text[loc[2]:loc[3]]
		c := b.t.component(slot)
		if c == "" || !slices.Contains(s.comps, c) {
			continue
		}
		inner := parenBody(text[loc[1]:])
		cur := slot
		for _, code := range mdCode.FindAllStringSubmatch(inner, -1) {
			if m := attrCode.FindStringSubmatch(code[1]); m != nil {
				b.data[c].part(cur).addCode(code[1], m)
			} else if b.t.component(code[1]) == c && (b.cssSlots[code[1]] || b.markup[code[1]] || b.defined[code[1]]) {
				cur = code[1]
			}
		}
	}
}

func stripFences(body string) string {
	var b strings.Builder
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			ticks := trim[:len(trim)-len(strings.TrimLeft(trim, "`"))]
			switch {
			case fence == "":
				fence = ticks
				continue
			case ticks == fence && strings.TrimLeft(trim, "`") == "":
				fence = ""
				continue
			}
		}
		if fence == "" {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func parenBody(s string) string {
	depth, tick := 1, false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`':
			tick = !tick
		case '(':
			if !tick {
				depth++
			}
		case ')':
			if !tick {
				depth--
				if depth == 0 {
					return s[:i]
				}
			}
		}
	}
	return s
}

func (b *catalogBuild) lineComps(s mdSection, line string) []string {
	if m := b.mentioned(s, line); m != nil {
		return m
	}
	return s.comps
}

func (b *catalogBuild) mentioned(s mdSection, line string) []string {
	if len(s.comps) < 2 {
		return s.comps
	}
	found := map[string]bool{}
	for _, m := range mdCode.FindAllStringSubmatch(line, -1) {
		if strings.HasSuffix(m[1], "-") {
			return nil
		}
		name := m[1]
		if sm := mdSlot.FindStringSubmatch(name); sm != nil {
			name = sm[1]
		}
		if c := b.t.component(name); slices.Contains(s.comps, c) {
			found[c] = true
		}
	}
	text := strings.ToLower(stripCode(line))
	lead := strings.TrimPrefix(strings.TrimSpace(text), "- ")
	for _, c := range s.comps {
		if strings.HasPrefix(lead, strings.ReplaceAll(c, "-", " ")+":") {
			return []string{c}
		}
	}
	comps := slices.Clone(s.comps)
	sort.SliceStable(comps, func(i, j int) bool { return len(comps[i]) > len(comps[j]) })
	for _, c := range comps {
		re := regexp.MustCompile(`\b` + strings.ReplaceAll(c, "-", "[ -]?"))
		if re.MatchString(text) {
			found[c] = true
			text = re.ReplaceAllString(text, " ")
		}
	}
	var out []string
	for _, c := range s.comps {
		if found[c] {
			out = append(out, c)
		}
	}
	return out
}

func (b *catalogBuild) sectionLines(s mdSection) []string {
	var out []string
	for _, line := range strings.Split(stripFences(s.body), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

var (
	attrOnSlot    = regexp.MustCompile("((?:`data-[a-z0-9-]+(?:=\"[^\"`]*\")?`(?:,? and |, ))*`data-[a-z0-9-]+(?:=\"[^\"`]*\")?`) on (?:the |a |an )?((?:`[a-z0-9-]+`(?:,? (?:and|or) (?:on (?:the |a |an )?)?|, ))*`[a-z0-9-]+`)")
	stateSentence = regexp.MustCompile(`(?i)\bkit (adds|sets|keeps|gives|writes|copies|renders|builds)\b|\b(gets|has|have)\b`)
	migration     = regexp.MustCompile(`→|^removed:|\bold\b`)
	kitRenders    = regexp.MustCompile(`(?i)\bkit (renders|adds|builds|creates)\b`)
	labelList     = regexp.MustCompile(`^[A-Z][a-z]+(?: [a-z]+)*(?: as [a-z]+(?: [a-z]+)*)?: ` + "`")
	oldCode       = regexp.MustCompile("(?:\\bold \\(?|\\bold\\) )`([^`]+)`|`([^`]+)` →")
)

func (b *catalogBuild) knownPartAttr(name string) string {
	stem := strings.TrimPrefix(name, "data-")
	pc := b.t.component(stem)
	if pc == "" || pc == stem {
		return ""
	}
	if b.listedPart[name] || b.cssSlots[stem] || b.defined[stem] || b.made[stem] || b.markup[stem] || b.named[stem] {
		return pc
	}
	return ""
}

func (b *catalogBuild) scanProse(s mdSection) {
	if len(s.comps) == 0 {
		return
	}
	for _, line := range b.sectionLines(s) {
		old := map[string]bool{}
		for _, m := range oldCode.FindAllStringSubmatch(line, -1) {
			old[m[1]+m[2]] = true
		}
		for _, sentence := range sentences(line) {
			comps := b.mentioned(s, sentence)
			if comps == nil {
				comps = b.lineComps(s, line)
			}
			state := stateSentence.MatchString(stripCode(sentence))
			list := labelList.MatchString(sentence)
			for _, m := range mdCode.FindAllStringSubmatch(sentence, -1) {
				am := attrCode.FindStringSubmatch(m[1])
				if am == nil || old[m[1]] || m[1] == am[1] && (b.markup[am[1]] || b.cssSlots[am[1]]) {
					continue
				}
				for _, c := range comps {
					b.data[c].vals.addCode(m[1], am)
				}
				name := am[1]
				if b.global[name] != nil || catalogKitGlobal[name] || name == "data-slot" || strings.HasPrefix(name, "data-string-") {
					continue
				}
				if pc := b.knownPartAttr(name); pc != "" {
					if !state {
						b.data[pc].partAttr.add(name, am[2])
					}
					continue
				}
				for _, c := range comps {
					d := b.data[c]
					if d.partAttr[name] != nil || b.authored(d, name) {
						continue
					}
					if state || am[2] == "" && !list && b.isState(d, name) {
						continue
					}
					if strings.Contains(m[1], "=") {
						d.options.add(name, am[2])
					} else {
						d.options.mention(name)
					}
				}
			}
		}
	}
}

func (b *catalogBuild) authored(d *compData, name string) bool {
	for _, p := range d.parts {
		if p[name] != nil {
			return true
		}
	}
	return false
}

func (b *catalogBuild) isState(d *compData, name string) bool {
	if b.jsSet[name] {
		return true
	}
	for _, st := range d.state {
		if st[name] != nil {
			return true
		}
	}
	return false
}

func (b *catalogBuild) stateValues(d *compData, slot string, names []string) (catAttrs, map[string][]string) {
	if len(names) == 0 {
		return nil, nil
	}
	out, css := catAttrs{}, map[string][]string{}
	for _, name := range names {
		var styled []string
		if a := d.state[slot][name]; a != nil {
			styled = sortedKeys(a.values)
			css[name] = styled
		}
		bare := !slices.ContainsFunc(styled, func(v string) bool { return v != "" && v != "true" && v != "false" })
		var a *attrInfo
		switch doc, kit, all := d.stateDoc[slot][name], d.parts[slot][name], d.vals[name]; {
		case doc != nil:
			a = doc
		case kit != nil && len(kit.values) > 0:
			a = kit
		case all != nil && len(all.values) > 0 && !slices.ContainsFunc(styled, func(v string) bool { return v != "" && !all.values[v] }):
			a = all
		case all != nil && bare:
			a = &attrInfo{}
		default:
			continue
		}
		out[name] = stateJSON(a)
	}
	if len(out) == 0 {
		out = nil
	}
	return out, css
}

func stateJSON(a *attrInfo) any {
	vals := sortedKeys(a.values)
	switch {
	case len(vals) == 0 || len(vals) == 1 && vals[0] == "":
		return "boolean"
	case !a.list && allNumbers(vals):
		return "number"
	case !a.list && len(vals) == 1 && !boolWords(vals):
		return "string"
	}
	return vals
}

func fenceExample(src, comp string, t *groupTable) string {
	nodes := parseFragment(src)
	var keep []string
	for _, n := range nodes {
		owns := false
		walkNodes([]*htmlNode{n}, func(x *htmlNode) {
			if s, _ := x.attr("data-slot"); s != "" && t.component(s) == comp {
				owns = true
			}
		})
		if owns {
			keep = append(keep, dedent(src[lineStart(src, n.start):n.end]))
		}
	}
	return strings.Join(keep, "\n")
}

func lineStart(s string, i int) int {
	j := strings.LastIndexByte(s[:i], '\n') + 1
	if strings.TrimSpace(s[j:i]) == "" {
		return j
	}
	return i
}

func dedent(s string) string {
	lines := strings.Split(s, "\n")
	pad := len(lines[0]) - len(strings.TrimLeft(lines[0], " "))
	for i, l := range lines {
		if len(l)-len(strings.TrimLeft(l, " ")) >= pad {
			lines[i] = l[pad:]
		}
	}
	return strings.Join(lines, "\n")
}

var exampleList = regexp.MustCompile(`="([A-Za-z0-9./-]*)(\|[A-Za-z0-9./-]*)+"`)

func firstValues(s string) string {
	return exampleList.ReplaceAllString(s, `="$1"`)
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
			if m := regexp.MustCompile("`\\{ ([^`]*) \\}`").FindStringSubmatch(row[2]); m != nil {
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
				if notes == "—" || regexp.MustCompile("^`\\{ [^`]* \\}`$").MatchString(notes) {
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

func stripCode(s string) string {
	return mdCode.ReplaceAllString(s, "")
}

func sentences(body string) []string {
	var out []string
	for _, para := range strings.Split(body, "\n") {
		para = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(para), "- "))
		if para == "" || strings.HasPrefix(para, "|") {
			continue
		}
		start, tick := 0, false
		for i := 0; i < len(para); i++ {
			switch {
			case para[i] == '`':
				tick = !tick
			case !tick && para[i] == '.' && (i+1 == len(para) || para[i+1] == ' ') && (i+2 >= len(para) || para[i+2] < 'a' || para[i+2] > 'z'):
				if s := strings.TrimSpace(para[start : i+1]); s != "" {
					out = append(out, s)
				}
				start = i + 1
			}
		}
		if s := strings.TrimSpace(para[start:]); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func attrText(v any) string {
	switch x := v.(type) {
	case []string:
		var q []string
		for _, s := range x {
			if s == "" {
				q = append(q, "(empty)")
			} else {
				q = append(q, "`"+s+"`")
			}
		}
		return strings.Join(q, ", ")
	case string:
		return x
	}
	return fmt.Sprint(v)
}

func attrsText(a catAttrs) string {
	var out []string
	for _, k := range sortedKeys(a) {
		out = append(out, "`"+k+"` "+attrText(a[k]))
	}
	return strings.Join(out, "; ")
}

func stateText(p catPart) string {
	var out []string
	for _, k := range p.State {
		if v, ok := p.StateVals[k]; ok {
			out = append(out, "`"+k+"` "+attrText(v))
		} else {
			out = append(out, "`"+k+"`")
		}
	}
	return strings.Join(out, "; ")
}

func cell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}

const catalogLegend = "**Parts** lists each `data-slot`. **Write** = attributes you may author. **State** = attributes the kit sets; style on them, never write them. **Kit adds** = parts the kit creates; do not write them. **Part attributes** go on an element of another component (for example a `button`) to give it this component's behavior."

func globalsMarkdown(cat *catalog) string {
	return "Global attributes (any element): " + attrsText(cat.Global) + "; `data-string-<key>` (localized label override).\n\n"
}

func catalogIndex(cat *catalog) string {
	var b strings.Builder
	b.WriteString("# clanker-ui components\n\n")
	fmt.Fprintf(&b, "Generated from `%s` (same directory) by `go run ./tools/gen catalog`. Version %s (the last release; a copy from `main` can be newer, see the Unreleased part of `CHANGELOG.md`), shadcn `%s`, Base UI %s.\n\n", filepath.Base(catalogFile), cat.Version, cat.Shadcn[:7], cat.BaseUI)
	b.WriteString("Read the file of each component: `components/<name>.md`, for example [components/button.md](components/button.md).\n\n")
	b.WriteString("## Groups\n\n")
	b.WriteString("Each group has `clanker-ui-<group>.min.css` and (except core CSS-only parts) `clanker-ui-<group>.min.js`. Load `core` always, then the group of each component and the groups in its **Needs**.\n\n")
	b.WriteString("| Group | Components |\n| --- | --- |\n")
	for _, g := range cat.Groups {
		fmt.Fprintf(&b, "| `%s` | %s |\n", g.Name, strings.Join(g.Components, ", "))
	}
	b.WriteString("\n")
	b.WriteString(globalsMarkdown(cat))
	b.WriteString("## Component files\n\n")
	b.WriteString("Each component has one file, `components/<name>.md`: group, needs, parts, attributes, events, exports, and the full text from the README. " + catalogLegend + "\n")
	return b.String()
}

func catalogMarkdown(cat *catalog) string {
	var b strings.Builder
	b.WriteString(globalsMarkdown(cat))
	b.WriteString("### Components\n\nPer component: " + catalogLegend + "\n\n")
	for _, c := range cat.Components {
		componentMarkdown(&b, cat, c, "####")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func componentFile(cat *catalog, c catComponent, full string) string {
	var b strings.Builder
	c.Keyboard, c.Script, c.Docs = nil, "", ""
	componentMarkdown(&b, cat, c, "#")
	b.WriteString("## Full text\n\n")
	b.WriteString(full)
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func componentMarkdown(b *strings.Builder, cat *catalog, c catComponent, heading string) {
	fmt.Fprintf(b, "%s %s (`%s`)\n\n", heading, c.Title, c.Name)
	needs := "none"
	if len(c.Needs) > 0 {
		needs = "`" + strings.Join(c.Needs, "`, `") + "`"
	}
	js := "CSS only"
	if c.JS {
		js = "CSS and JS"
	}
	fmt.Fprintf(b, "Group `%s`. Needs %s. %s.", c.Group, needs, js)
	if c.Docs != "" {
		fmt.Fprintf(b, " Docs: %s.", c.Docs)
	}
	b.WriteString("\n\n")
	if c.SameAs != "" {
		fmt.Fprintf(b, "Same component as `%s`: use its markup, events, and API.\n\n", c.SameAs)
	}
	var rows, other, kit []string
	for _, p := range c.Parts {
		name := "`" + p.Slot + "`"
		if p.Root {
			name += " (root)"
		}
		switch {
		case len(p.Attributes) > 0 || len(p.State) > 0:
			if p.KitAdds {
				name += " (kit adds)"
			}
			rows = append(rows, fmt.Sprintf("| %s | %s | %s |\n", name, cell(attrsText(p.Attributes)), cell(stateText(p))))
		case p.KitAdds:
			kit = append(kit, name)
		default:
			other = append(other, name)
		}
	}
	if len(rows) > 0 {
		b.WriteString("| Part | Write | State |\n| --- | --- | --- |\n" + strings.Join(rows, "") + "\n")
	}
	if len(other) > 0 {
		fmt.Fprintf(b, "Other parts: %s.\n\n", strings.Join(other, ", "))
	}
	if len(kit) > 0 {
		fmt.Fprintf(b, "Kit adds: %s.\n\n", strings.Join(kit, ", "))
	}
	if len(c.PartAttributes) > 0 {
		fmt.Fprintf(b, "Part attributes: %s.\n\n", attrsText(c.PartAttributes))
	}
	if len(c.Options) > 0 {
		fmt.Fprintf(b, "Other options named in the docs: %s.\n\n", attrsText(c.Options))
	}
	if len(c.Events) > 0 {
		var ev []string
		for _, e := range c.Events {
			s := "`" + e.Name + "`"
			if len(e.Detail) > 0 {
				s += " `{ " + strings.Join(e.Detail, ", ") + " }`"
			}
			if e.Cancelable {
				s += " (cancelable)"
			}
			ev = append(ev, s)
		}
		fmt.Fprintf(b, "Events: %s.\n\n", strings.Join(ev, "; "))
	}
	if len(c.Exports) > 0 {
		readable, min := exportModules(cat, c)
		fmt.Fprintf(b, "Exports (readable set: `%s`; `.min` set: %s):\n\n", readable, min)
		for _, name := range c.Exports {
			for _, e := range cat.Exports {
				if e.Name == name {
					fmt.Fprintf(b, "- `%s`", e.Signature)
					if e.Notes != "" {
						fmt.Fprintf(b, ": %s", e.Notes)
					}
					b.WriteString("\n")
				}
			}
		}
		b.WriteString("\n")
	}
	if len(c.Keyboard) > 0 {
		b.WriteString("Keyboard and focus:\n\n")
		for _, k := range c.Keyboard {
			fmt.Fprintf(b, "- %s\n", k)
		}
		b.WriteString("\n")
	}
	if !strings.HasPrefix(c.ExampleSource, "README.md#") {
		fmt.Fprintf(b, "```html\n%s\n```\n\n", c.Example)
	}
	if c.Script != "" {
		fmt.Fprintf(b, "```js\n%s\n```\n\n", c.Script)
	}
}

var (
	mdLocalLink = regexp.MustCompile(`\]\(#([^)\s]+)\)`)
	mdSlot      = regexp.MustCompile(`data-slot="([a-z0-9-]+)"`)
)

func (b *catalogBuild) componentText(s mdSection, c string) string {
	var blocks []string
	fence := false
	for _, line := range strings.SplitAfter(s.body, "\n") {
		trim := strings.TrimSpace(line)
		if len(blocks) == 0 || !fence && trim != "" && line[0] != ' ' && line[0] != '\t' {
			blocks = append(blocks, "")
		}
		blocks[len(blocks)-1] += line
		if strings.HasPrefix(trim, "```") {
			fence = !fence
		}
	}
	var out strings.Builder
	prose, intro := true, false
	for _, blk := range blocks {
		first, _, _ := strings.Cut(blk, "\n")
		switch {
		case strings.HasPrefix(first, "```html"):
			if len(s.comps) > 1 && !(prose && intro) && !strings.Contains(blk, `data-slot="`+c) {
				continue
			}
			if len(s.comps) > 1 && !intro {
				blk = ownLines(blk, c)
			}
		case strings.HasPrefix(first, "```"):
			if !prose {
				continue
			}
		default:
			prose = !strings.HasPrefix(first, "- Changed with the move to Base UI") && slices.Contains(b.lineComps(s, first), c)
			intro = strings.HasSuffix(strings.TrimSpace(blk), ":")
			if !prose {
				continue
			}
		}
		out.WriteString(blk)
	}
	return out.String()
}

func ownLines(blk, c string) string {
	head, body, _ := strings.Cut(blk, "\n")
	body, tail, ok := strings.Cut(body, "```")
	if !ok {
		return blk
	}
	var own []string
	for _, line := range strings.SplitAfter(body, "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "<") || mdSlot.FindString(line) == "" {
			return blk
		}
		if strings.Contains(line, `data-slot="`+c) {
			own = append(own, line)
		}
	}
	return head + "\n" + strings.Join(own, "") + "```" + tail
}

var repoAnchor = regexp.MustCompile(`\]\(` + regexp.QuoteMeta(catalogRepo) + `#([^)\s]+)\)`)

func localLinks(text string, sections []mdSection) string {
	files := map[string]string{}
	for _, s := range sections {
		if len(s.comps) > 0 {
			files[s.slug] = s.comps[0]
		}
	}
	return repoAnchor.ReplaceAllStringFunc(text, func(m string) string {
		if f, ok := files[repoAnchor.FindStringSubmatch(m)[1]]; ok {
			return "](" + f + ".md)"
		}
		return m
	})
}

func (b *catalogBuild) fullText(c string, sections []mdSection) string {
	files := map[string]string{}
	for _, s := range sections {
		if len(s.comps) > 0 {
			files[s.slug] = s.comps[0]
		}
	}
	link := func(m string) string {
		slug := mdLocalLink.FindStringSubmatch(m)[1]
		if f, ok := files[slug]; ok {
			return "](" + f + ".md)"
		}
		return "](" + catalogRepo + "#" + slug + ")"
	}
	var out strings.Builder
	for i := 0; i < len(sections); i++ {
		if !slices.Contains(sections[i].comps, c) {
			continue
		}
		top := sections[i].level
		for j := i; j < len(sections) && (j == i || sections[j].level > top); j++ {
			s := sections[j]
			fmt.Fprintf(&out, "%s %s\n%s", strings.Repeat("#", 3+s.level-top), s.title, mdLocalLink.ReplaceAllStringFunc(b.componentText(s, c), link))
			i = j
		}
	}
	return out.String()
}

func eventsMarkdown(cat *catalog) string {
	var b strings.Builder
	b.WriteString("# clanker-ui events\n\n")
	fmt.Fprintf(&b, "Generated from `%s` (same directory) by `go run ./tools/gen catalog`.\n\n", filepath.Base(catalogFile))
	b.WriteString("All events are bubbling, composed `CustomEvent`s named `<component>:<action>`. Listen on the root or on `document`, and read `event.detail`. A cancelable event stops the default action when a listener calls `event.preventDefault()`. Components that wrap a native control (slider, native select, input, the hidden input of checkbox, switch, and radio) also fire the native `input` and `change` events.\n\n")
	b.WriteString("```js\ndocument.addEventListener(\"select:change\", event => console.log(event.target, event.detail.value))\n```\n\n")
	b.WriteString("| Event | Component | Target | `detail` | Notes |\n| --- | --- | --- | --- | --- |\n")
	for _, c := range cat.Components {
		for _, e := range c.Events {
			d := "none"
			if len(e.Detail) > 0 {
				d = "`" + strings.Join(e.Detail, "`, `") + "`"
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %s | %s |\n", e.Name, c.Name, e.Target, d, cell(e.Notes))
		}
	}
	return b.String()
}

func llmsFull(cat *catalog, sections []mdSection) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# clanker-ui\n\n> %s\n\n", cat.Description)
	fmt.Fprintf(&b, "Version %s (the last release; `main` can be newer, see the Unreleased part of `CHANGELOG.md`). Docs: %s. Source: %s. Catalog: %s/%s. Agent skill: %s/tree/main/skills/clanker-ui.\n\n", cat.Version, cat.Docs, cat.Repository, catalogRaw, catalogFile, cat.Repository)
	skip := false
	skipLevel := 0
	for _, s := range sections {
		if s.level == 1 {
			continue
		}
		if skip && s.level > skipLevel {
			continue
		}
		skip = slices.Contains(catalogDevSections, s.title)
		skipLevel = s.level
		if skip {
			continue
		}
		fmt.Fprintf(&b, "%s %s\n%s", strings.Repeat("#", s.level), s.title, s.body)
	}
	b.WriteString("\n## Component reference\n\n")
	short := *cat
	short.Components = nil
	for _, c := range cat.Components {
		c.Keyboard, c.Exports, c.Script = nil, nil, ""
		short.Components = append(short.Components, c)
	}
	b.WriteString(catalogMarkdown(&short))
	return b.String()
}

func exportModules(cat *catalog, c catComponent) (string, string) {
	for _, e := range cat.Exports {
		if len(c.Exports) > 0 && e.Name == c.Exports[0] && e.Module == "clanker-ui-code.js" {
			return e.Module, "`clanker-ui-code.min.js`"
		}
	}
	return readableModule(c.Group), minModules(c.Group)
}

func readableModule(group string) string {
	if group == "chart" {
		return "clanker-ui-chart.js"
	}
	return "clanker-ui.js"
}

func minModules(group string) string {
	switch group {
	case "core":
		return "`" + distCore + "`"
	case "chart":
		return "`clanker-ui-chart.min.js`"
	}
	return "`" + distAll + "` or `clanker-ui-" + group + ".min.js`"
}
