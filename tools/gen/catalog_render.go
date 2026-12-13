package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	catalogStart = regexp.MustCompile(`^(?:<!-- catalog:([a-z]+) -->|\{\{catalog "([a-z]+)"\}\})$`)
	catalogEnd   = regexp.MustCompile(`^(?:<!-- /catalog:([a-z]+) -->|\{\{/catalog\}\})$`)
	catalogMark  = regexp.MustCompile(`(?m)^(?:<!-- /?catalog:[a-z]+ -->|\{\{/?catalog(?: "[a-z]+")?\}\})\n\n?`)
	iconEntry    = regexp.MustCompile(`(?m)^  "([a-z0-9-]+)": \[`)
	iconAliases  = regexp.MustCompile(`(?m)^const ICON_ALIASES = \{(.*)\}$`)
	iconAlias    = regexp.MustCompile(`"?([a-z0-9-]+)"?: "([a-z0-9-]+)"`)
	lucideVer    = regexp.MustCompile(`icon paths from Lucide ([0-9.]+)`)
	mdLocalLink  = regexp.MustCompile(`\]\(#([^)\s]+)\)`)
	repoAnchor   = regexp.MustCompile(`\]\(` + regexp.QuoteMeta(catalogRepo) + `#([^)\s]+)\)`)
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
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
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

func sectionFiles(sections []mdSection) map[string]string {
	files := map[string]string{}
	for _, s := range sections {
		if len(s.comps) > 0 {
			files[s.slug] = s.comps[0]
		}
	}
	return files
}

func localLinks(text string, sections []mdSection) string {
	files := sectionFiles(sections)
	return repoAnchor.ReplaceAllStringFunc(text, func(m string) string {
		if f, ok := files[repoAnchor.FindStringSubmatch(m)[1]]; ok {
			return "](" + f + ".md)"
		}
		return m
	})
}

func (b *catalogBuild) fullText(c string, sections []mdSection) string {
	files := sectionFiles(sections)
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
