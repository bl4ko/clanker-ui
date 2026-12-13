package main

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type mdSection struct {
	level       int
	title, slug string
	body        string
	comps       []string
}

var (
	mdHeading       = regexp.MustCompile(`^(#{1,6}) (.+)$`)
	mdCode          = regexp.MustCompile("`([^`]+)`")
	mdFence         = regexp.MustCompile("(?s)```html\n(.*?)\n[ \t]*```")
	mdJSFence       = regexp.MustCompile("(?s)```js\n(.*?)\n[ \t]*```")
	mdAnchor        = regexp.MustCompile(`\]\(#`)
	mdTextFence     = regexp.MustCompile("(?s)```text\n(.*?)\n[ \t]*```")
	mdLinkRe        = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	valueList       = regexp.MustCompile(`^[A-Za-z0-9./-]*(\|[A-Za-z0-9./-]*)+$`)
	attrCode        = regexp.MustCompile(`^(data-[a-z0-9-]+)(?:="([^"]*)")?$`)
	catDefine       = regexp.MustCompile(`define\("([a-z0-9-]+)"`)
	jsMadeSlot      = regexp.MustCompile(`"data-slot": *"([a-z0-9-]+)"|setAttribute\("data-slot", "([a-z0-9-]+)"\)|dataset\.slot = "([a-z0-9-]+)"`)
	jsEmit          = regexp.MustCompile(`emit\([^,()]*(?:\([^()]*\))?[^,()]*, *"([a-z-]+:[a-z-]+)"|"([a-z-]+:(?:open|close|change))"`)
	jsSetAttr       = regexp.MustCompile(`(?:setAttribute|toggleAttribute)\("(data-[a-z0-9-]+)"|dataset\.([a-zA-Z]+) *=[^=]`)
	jsReadAttr      = regexp.MustCompile(`(?:hasAttribute|getAttribute)\("(data-[a-z0-9-]+)"\)`)
	jsFlagAttr      = regexp.MustCompile(`\bflag\([^,()]+, "(data-[a-z0-9-]+)"\)`)
	jsNotFalse      = regexp.MustCompile(`(?:hasAttribute\("(data-[a-z0-9-]+)"\)|(?:getAttribute|get)\("(data-[a-z0-9-]+)"\) !== "false"|dataset\.([a-zA-Z]+) !== "false")`)
	jsReadVar       = regexp.MustCompile(`const (\w+) = [\w.?]+\.getAttribute\("(data-[a-z0-9-]+)"\)`)
	jsBareAttr      = regexp.MustCompile(`\[(data-[a-z0-9-]+)\][^"'\x60]*["'\x60]`)
	jsPartDefaults  = regexp.MustCompile(`partDefaults\("([a-z0-9-]+)", \{([^}]*)\}\)`)
	jsDefaultPair   = regexp.MustCompile(`"(data-[a-z0-9-]+)": *"([^"]*)"`)
	jsWroteAttr     = regexp.MustCompile(`(?:setAttribute|toggleAttribute|removeAttribute)\("(data-[a-z0-9-]+)"|"(data-[a-z0-9-]+)": |dataset\.([a-zA-Z]+) *=[^=]`)
	keyWord         = regexp.MustCompile(`\b(Keyboard|Keys|Up|Down|Enter|Escape|Esc|Space|Arrow(?:Up|Down|Left|Right)?|arrows?|Home|End|Page ?Up|Page ?Down|Backspace|Delete|F6|Shift\+F10|Ctrl|Cmd|Alt\+[A-Za-z]+|Shift\+[A-Za-z]+|Tab)\b`)
	slugDrop        = regexp.MustCompile(`[^a-z0-9 _-]`)
	cssAttrRead     = regexp.MustCompile(`attr\((data-[a-z0-9-]+)`)
	cssAttrSel      = regexp.MustCompile(`\[(data-[a-z0-9-]+)(?:([~|^$*]?=)["']?([^\]"']*)["']?)?\]`)
	cssSlotCompound = regexp.MustCompile(`(?::where\()?\[data-slot="([a-z0-9-]+)"\]\)?((?:\[[^\]]*\]|:(?:where|not)\(\[[^\]]*\](?::not\(\[[^\]]*\]\))?\))*)`)
	slotParenRe     = regexp.MustCompile("`([a-z0-9-]+)` \\(")
	attrOnSlot      = regexp.MustCompile("((?:`data-[a-z0-9-]+(?:=\"[^\"`]*\")?`(?:,? and |, ))*`data-[a-z0-9-]+(?:=\"[^\"`]*\")?`) on (?:the |a |an )?((?:`[a-z0-9-]+`(?:,? (?:and|or) (?:on (?:the |a |an )?)?|, ))*`[a-z0-9-]+`)")
	stateSentence   = regexp.MustCompile(`(?i)\bkit (adds|sets|keeps|gives|writes|copies|renders|builds)\b|\b(gets|has|have)\b`)
	migration       = regexp.MustCompile(`→|^removed:|\bold\b`)
	kitRenders      = regexp.MustCompile(`(?i)\bkit (renders|adds|builds|creates)\b`)
	labelList       = regexp.MustCompile(`^[A-Z][a-z]+(?: [a-z]+)*(?: as [a-z]+(?: [a-z]+)*)?: ` + "`")
	oldCode         = regexp.MustCompile("(?:\\bold \\(?|\\bold\\) )`([^`]+)`|`([^`]+)` →")
	exampleList     = regexp.MustCompile(`="([A-Za-z0-9./-]*)(\|[A-Za-z0-9./-]*)+"`)
	mdSlot          = regexp.MustCompile(`data-slot="([a-z0-9-]+)"`)
)

func mdSlug(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = slugDrop.ReplaceAllString(s, "")
	return strings.ReplaceAll(s, " ", "-")
}

func fenceStep(fence, trim string) (string, bool) {
	if !strings.HasPrefix(trim, "```") {
		return fence, false
	}
	ticks := trim[:len(trim)-len(strings.TrimLeft(trim, "`"))]
	switch {
	case fence == "":
		return ticks, true
	case ticks == fence && strings.TrimLeft(trim, "`") == "":
		return "", true
	}
	return fence, false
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
		fence, _ = fenceStep(fence, strings.TrimSpace(line))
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

func firstParagraph(readme string) string {
	for _, p := range strings.Split(readme, "\n\n") {
		p = strings.TrimSpace(p)
		if p != "" && !strings.HasPrefix(p, "#") {
			p = mdLinkRe.ReplaceAllString(p, "$1")
			return strings.Join(strings.Fields(p), " ")
		}
	}
	return ""
}

func stripFences(body string) string {
	var b strings.Builder
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		var toggled bool
		if fence, toggled = fenceStep(fence, strings.TrimSpace(line)); toggled {
			continue
		}
		if fence == "" {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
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

func firstValues(s string) string {
	return exampleList.ReplaceAllString(s, `="$1"`)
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
	compRe     map[string]*regexp.Regexp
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
		j, ok := closeParen(s, open)
		if !ok {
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
		j, ok := closeParen(comp, loc[1])
		if !ok {
			continue
		}
		arg := comp[loc[1] : j-1]
		parts := splitTop(arg, ',')
		var list []string
		ok = true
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
				if next, ok := closeParen(sel, j+1); ok {
					j = next
				} else {
					j = len(sel)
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
			if loc[0] > from {
				walkNodes(parseFragment(code), func(n *htmlNode) {
					if slot, _ := n.attr("data-slot"); slot != "" {
						b.named[slot] = true
					}
				})
				continue
			}
			b.markupHTML(code)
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
	for _, loc := range slotParenRe.FindAllStringSubmatchIndex(text, -1) {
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
		re := b.compRe[c]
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
