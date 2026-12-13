(() => {
  const RULES = ["button-size-mismatch", "control-height-mismatch", "multiple-primary", "text-clipped", "horizontal-scroll", "small-target", "low-contrast", "non-token-color", "missing-label", "heading-order", "misaligned", "empty-region", "card-height", "gap-inconsistent", "controls-touching", "overflow-container", "focus-clipped", "icon-center", "label-align"]
  const TARGETS = 'a[href], button, input:not([type="hidden"]), select, textarea, summary, [role="button"], [role="link"], [role="checkbox"], [role="switch"], [role="radio"], [role="tab"], [role="menuitem"], [role="menuitemcheckbox"], [role="menuitemradio"], [role="option"], [role="slider"], [role="combobox"], [tabindex]:not([tabindex="-1"])'
  const CONTROLS = 'button, [role="button"], a[data-slot="button"], input:not([type="hidden"], [type="checkbox"], [type="radio"], [type="range"], [type="file"], [type="color"], [type="image"]), select, [data-slot="select-trigger"]'
  const ROW_CONTROLS = CONTROLS + ', [data-slot="toggle-group"]:not([data-orientation="vertical"]), [data-slot="input-group"]'
  const CHOICES = '[role="switch"], [role="checkbox"], [role="radio"], [data-slot="switch"], [data-slot="checkbox"], [data-slot="radio-group-item"]'
  const NAMED = 'button, [role="button"], a[href], input:not([type="hidden"]), select, textarea, [role="checkbox"], [role="switch"], [role="radio"], [role="combobox"], [role="slider"], [role="tab"], [role="textbox"], [role="searchbox"], [role="spinbutton"], [role="menuitem"], [role="option"], img'
  const GROUPS = '[role="toolbar"], [data-slot="button-group"], [data-slot$="-footer"]'
  const ROW_GROUPS = GROUPS + ', [data-slot$="-actions"], [data-slot="data-table-toolbar"]'
  const REGIONS = 'dialog, [role="dialog"], [role="alertdialog"], [role="toolbar"], form, [data-slot$="-footer"], [data-slot="card"], [data-slot="button-group"], [data-slot="popover-content"]'
  const PRIMARY = '[data-slot="button"], [data-slot="alert-dialog-action"], [data-slot="questionnaire-next"], [data-slot="questionnaire-submit"]'
  const INSIDE = '[data-slot="input-group"], [data-slot="calendar"], [data-slot="input-otp"], [data-slot="toggle-group"], [data-slot="pagination"], [data-slot="tabs-list"], [data-slot="carousel"], [data-slot="combobox-chips"], [role="menu"], [role="listbox"], [role="tablist"], [role="radiogroup"], table'
  const JOINED = '[data-slot="button-group"], [data-slot="input-group"], [data-slot="toggle-group"], [data-slot="tabs-list"], [data-slot="theme-switch"], [data-slot="input-otp"], [data-slot="pagination-content"], [data-slot="calendar"], [data-slot="menubar"], [data-slot="navigation-menu-list"], [data-slot="attachment-actions"], [data-slot="code-block-actions"], [data-slot="message-footer"], [role="tablist"], [role="menubar"], table'
  const CLIP_OK = '[data-slot="input-group"], [data-slot="combobox-chips"], [data-slot="tabs-list"], [data-slot="scroll-area"], [data-slot="sidebar"], [data-slot="collapsible-content"], [data-slot="accordion-content"], [data-slot="dialog-content"], [data-slot="sheet-content"], [data-slot="drawer-content"], [data-slot="popover-content"], [data-slot="dropdown-menu-content"], [data-slot="select-content"], [data-slot="command"], [data-slot="resizable-panel"], [data-slot="table-container"], [data-slot="carousel"], [data-slot="data-table"]'
  const ICON_HOST = '[data-slot="button"], [data-slot="badge"], [data-slot="sidebar-menu-button"], [data-slot="tabs-trigger"], [data-slot="toggle"], [data-slot="toggle-group-item"], [data-slot="select-trigger"]'
  const colors = new Map()
  let ctx
  const num = s => (s.endsWith("%") ? parseFloat(s) / 100 : parseFloat(s))

  function rgba(str) {
    let v = colors.get(str)
    if (v) return v
    const legacy = /^rgba?\(([^)]*)\)$/.exec(str)
    if (legacy) {
      const p = legacy[1].split(/[\s,/]+/).filter(Boolean)
      v = [num(p[0]), num(p[1]), num(p[2]), p.length > 3 ? num(p[3]) : 1]
    } else if (str === "transparent") v = [0, 0, 0, 0]
    else {
      const a = /\/\s*([-\d.e]+%?)\s*\)$/.exec(str)
      ctx ??= Object.assign(document.createElement("canvas"), { width: 1, height: 1 }).getContext("2d", { willReadFrequently: true })
      ctx.clearRect(0, 0, 1, 1); ctx.fillStyle = "#000"; ctx.fillStyle = a ? str.slice(0, a.index).trimEnd() + ")" : str; ctx.fillRect(0, 0, 1, 1)
      const d = ctx.getImageData(0, 0, 1, 1).data
      v = [d[0], d[1], d[2], a ? num(a[1]) : d[3] / 255]
    }
    return colors.set(str, v).get(str)
  }

  const over = (t, b) => { const a = t[3] + b[3] * (1 - t[3]); return a ? [0, 1, 2].map(i => (t[i] * t[3] + b[i] * b[3] * (1 - t[3])) / a).concat(a) : [0, 0, 0, 0] }
  const luminance = c => { const [r, g, b] = c.slice(0, 3).map(v => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
  const ratio = (a, b) => { const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05) }
  const hex = c => "#" + c.slice(0, 3).map(v => Math.round(v).toString(16).padStart(2, "0")).join("") + (c[3] < 1 ? ` at ${Math.round(c[3] * 100)}%` : "")

  function sel(el) {
    const parts = []
    for (let e = el; e && e.nodeType === 1 && parts.length < 6; e = e.parentElement) {
      if (e.id) { parts.unshift("#" + CSS.escape(e.id)); break }
      let p = e.localName + (e.getAttribute("data-slot") ? `[data-slot="${e.getAttribute("data-slot")}"]` : "")
      const same = e.parentElement ? [...e.parentElement.children].filter(c => c.localName === e.localName) : []
      if (same.length > 1) p += `:nth-of-type(${same.indexOf(e) + 1})`
      parts.unshift(p)
      if (e === document.body) break
    }
    return parts.join(" > ")
  }

  function lint(options = {}) {
    const root = options.root || document.body, only = new Set(options.rules || RULES)
    const ignore = Array.isArray(options.ignore) ? { "*": options.ignore } : options.ignore || {}
    const styles = new Map(), rects = new Map(), shown = new Map(), findings = []
    const cs = el => styles.get(el) || styles.set(el, getComputedStyle(el)).get(el)
    const box = el => rects.get(el) || rects.set(el, el.getBoundingClientRect()).get(el)
    const vis = el => { if (!shown.has(el)) { const r = box(el); shown.set(el, r.width >= 2 && r.height >= 2 && el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) } return shown.get(el) }
    const skipped = (el, rule) => {
      const tag = el.closest("[data-lint-ignore]")
      if (tag && (!tag.dataset.lintIgnore.trim() || tag.dataset.lintIgnore.split(/\s+/).includes(rule))) return true
      return [...(ignore["*"] || []), ...(ignore[rule] || [])].some(s => el.closest(s))
    }
    const report = (rule, severity, el, message) => { if (only.has(rule) && !(el && skipped(el, rule))) findings.push({ rule, severity, selector: el ? sel(el) : "html", message }) }
    const disabled = el => el.closest(':disabled, [aria-disabled="true"], [data-disabled]:not([data-disabled="false"]), [inert]')
    const all = [root, ...root.querySelectorAll("*")].filter(el => !el.closest("svg") || el.localName === "svg")
    const ownText = el => [...el.childNodes].some(n => n.nodeType === 3 && n.data.trim())
    const texts = all.filter(el => ownText(el) && vis(el) && !/^(script|style|template|noscript|option|textarea|select|title)$/.test(el.localName))
    const targets = all.filter(el => el.matches(TARGETS) && vis(el) && !disabled(el) && !el.closest('[aria-hidden="true"]'))
    const run = (rule, fn) => only.has(rule) && fn()
    const vOverlap = (a, b) => Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) >= Math.min(a.height, b.height) / 2
    const visualLines = list => {
      const lines = []
      for (const el of [...list].sort((a, b) => box(a).top - box(b).top || box(a).left - box(b).left)) {
        const line = lines.find(l => l.some(o => vOverlap(box(el), box(o))))
        line ? line.push(el) : lines.push([el])
      }
      return lines
    }
    const rowKey = (el, deep) => {
      let item = el
      for (let i = 0; i < 4 && item.parentElement && item.parentElement !== root; i++) {
        const parent = item.parentElement, display = cs(parent).display
        const flexRow = /flex|grid/.test(display) && !/column/.test(cs(parent).flexDirection)
        if (deep && flexRow && parent.parentElement && /flex|grid/.test(cs(parent.parentElement).display) && !/column/.test(cs(parent.parentElement).flexDirection) && parent.matches("div:not([data-slot])")) { item = parent; continue }
        if (display !== "contents" && !parent.matches('[data-slot="native-select-wrapper"]') && (parent.childElementCount !== 1 || /flex|grid/.test(display))) break
        item = parent
      }
      return el.closest(deep ? ROW_GROUPS : GROUPS) || item.parentElement
    }

    const sizeReported = new Set()
    run("button-size-mismatch", () => {
      const groups = new Map()
      for (const el of all) {
        if (!el.matches(ROW_CONTROLS) || el.matches(CHOICES) || !vis(el) || /absolute|fixed/.test(cs(el).position) || el.parentElement?.closest(INSIDE)) continue
        const key = rowKey(el, false)
        if (key) groups.get(key)?.push(el) || groups.set(key, [el])
      }
      for (const list of groups.values()) {
        for (const line of visualLines(list).filter(l => l.length > 1)) {
          const hs = line.map(el => Math.round(box(el).height))
          const common = hs.toSorted((a, b) => hs.filter(h => h === b).length - hs.filter(h => h === a).length || b - a)[0]
          const odd = line.find(el => Math.abs(box(el).height - common) > 1)
          if (odd) { sizeReported.add(odd); report("button-size-mismatch", "error", odd, `controls in one row have heights ${hs.join(", ")} px (data-size ${line.map(el => el.dataset.size || "default").join(", ")}); use one data-size for the row`) }
        }
      }
    })

    run("control-height-mismatch", () => {
      const groups = new Map()
      const isCtrl = el => el.matches(ROW_CONTROLS) && !el.matches(CHOICES)
      const isBadge = el => el.matches('[data-slot="badge"]') && !el.parentElement?.closest('button, a, p, h1, h2, h3, h4, h5, h6, [data-slot="tabs-trigger"], [data-slot="accordion-trigger"], [data-slot="sidebar-menu-button"], [data-slot="page-meta"], [data-slot="card-header"], [data-slot="item-content"], table')
      for (const el of all) {
        if ((!isCtrl(el) && !isBadge(el)) || !vis(el) || /absolute|fixed/.test(cs(el).position) || el.parentElement?.closest(INSIDE)) continue
        const key = rowKey(el, true)
        if (!key || (!key.matches(ROW_GROUPS) && !(/flex|grid/.test(cs(key).display) && !/column/.test(cs(key).flexDirection)))) continue
        groups.get(key)?.push(el) || groups.set(key, [el])
      }
      for (const list of groups.values()) {
        for (const line of visualLines(list).filter(l => l.length > 1)) {
          const ctrls = line.filter(isCtrl)
          if (!ctrls.length) continue
          for (const b of line.filter(isBadge)) report("control-height-mismatch", "error", b, `badge (${Math.round(box(b).height)} px) in a control row with ${ctrls.map(c => `${c.dataset.slot || c.localName} (${Math.round(box(c).height)} px)`).join(", ")}; keep badges out of control rows`)
          if (ctrls.length < 2) continue
          const hs = ctrls.map(el => Math.round(box(el).height))
          const common = hs.toSorted((a, b) => hs.filter(h => h === b).length - hs.filter(h => h === a).length || b - a)[0]
          const odd = ctrls.find(el => Math.abs(box(el).height - common) > 1)
          if (odd && !sizeReported.has(odd) && !skipped(odd, "button-size-mismatch")) report("control-height-mismatch", "error", odd, `mixed controls in one row have heights ${hs.join(", ")} px; use matching data-size across controls in the row`)
        }
      }
    })

    run("multiple-primary", () => {
      const regions = new Map()
      for (const el of all) {
        if (!el.matches(PRIMARY) || (el.dataset.variant || "default") !== "default" || !vis(el)) continue
        const region = el.closest(REGIONS)
        if (region) regions.get(region)?.push(el) || regions.set(region, [el])
      }
      for (const [region, list] of regions) list.slice(1).forEach(el => report("multiple-primary", "error", el, `${list.length} primary buttons in ${sel(region)}; keep one default-variant button, make the others outline, secondary, or ghost`))
    })

    run("text-clipped", () => {
      const range = document.createRange()
      for (const el of texts) {
        let clip = el
        for (let i = 0; i < 3 && clip && cs(clip).overflowX === "visible" && cs(clip).overflowY === "visible"; i++) clip = clip.parentElement
        if (!clip || clip === document.body || clip === document.documentElement) continue
        const s = cs(clip)
        if (/auto|scroll/.test(s.overflowX + s.overflowY) || clip.clientWidth < 4 || clip.clientHeight < 4 || clip.closest('[data-slot="carousel"], [aria-roledescription="carousel"]')) continue
        const r = box(clip), left = r.left + clip.clientLeft, top = r.top + clip.clientTop
        range.selectNodeContents(el)
        const t = range.getBoundingClientRect()
        if (!t.width || !t.height) continue
        const cutX = s.overflowX !== "visible" && (t.right > left + clip.clientWidth + 1 || t.left < left - 1)
        const cutY = s.overflowY !== "visible" && (t.bottom > top + clip.clientHeight + 3 || t.top < top - 3)
        if (!cutX && !cutY) continue
        if ((cutX && cs(clip).textOverflow === "ellipsis") || (cutY && cs(clip).webkitLineClamp !== "none" && cs(clip).webkitLineClamp)) {
          const named = el.closest('[title], [aria-label], [aria-describedby], [data-slot="tooltip-trigger"], [data-tooltip-trigger]')
          if (!named || (!clip.contains(named) && !named.contains(clip))) report("text-clipped", "warn", el, "text ends in an ellipsis and has no title or tooltip; add a title attribute or a tooltip with the full text")
        } else report("text-clipped", "error", el, `text is cut by ${clip === el ? "its own" : "a parent's"} overflow (${Math.round(t.width)}×${Math.round(t.height)} in ${clip.clientWidth}×${clip.clientHeight}); let it wrap, or use the truncate pattern with a title`)
      }
    })

    run("horizontal-scroll", () => {
      const html = document.documentElement, vw = html.clientWidth
      if (html.scrollWidth <= vw + 1) return
      const wide = all.filter(el => {
        if (!vis(el) || (box(el).right + scrollX <= vw + 1 && box(el).left + scrollX >= -1)) return false
        for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) if (cs(p).overflowX !== "visible") return false
        return true
      })
      const top = wide.filter(el => !wide.includes(el.parentElement)).slice(0, 5), what = `the page is ${html.scrollWidth} px wide in a ${vw} px viewport`
      if (!top.length) report("horizontal-scroll", "error", null, what)
      top.forEach(el => report("horizontal-scroll", "error", el, `${what}; this element spans ${Math.round(box(el).left + scrollX)} to ${Math.round(box(el).right + scrollX)} px. Use min-width: 0, flex-wrap, or an overflow-x: auto wrapper`))
    })

    run("small-target", () => {
      const coarse = options.coarse ?? matchMedia("(pointer: coarse)").matches, center = r => [r.left + r.width / 2, r.top + r.height / 2], grow = new Map()
      const hitBox = el => {
        if (grow.has(el)) return grow.get(el)
        const r = box(el)
        let [l, t, rr, b] = [r.left, r.top, r.right, r.bottom]
        if (cs(el).position !== "static") {
          for (const p of ["::before", "::after"]) {
            const s = getComputedStyle(el, p)
            if (s.content === "none" || s.display === "none" || s.position !== "absolute") continue
            const v = k => Math.min(0, parseFloat(s[k]) || 0)
            ;[l, t, rr, b] = [Math.min(l, r.left + v("left")), Math.min(t, r.top + v("top")), Math.max(rr, r.right - v("right")), Math.max(b, r.bottom - v("bottom"))]
          }
        }
        return grow.set(el, { left: l, top: t, right: rr, bottom: b, width: rr - l, height: b - t }).get(el)
      }
      const small = el => hitBox(el).width < 23.5 || hitBox(el).height < 23.5
      const hit = targets.filter(el => cs(el).display !== "inline" && !el.matches('[role="slider"], input[type="range"]') && !el.closest('[data-slot="slider"]'))
      for (const el of hit) {
        const r = hitBox(el)
        if (small(el)) {
          const [x, y] = center(r)
          const near = hit.find(o => {
            if (o === el || o.contains(el) || el.contains(o)) return false
            const q = hitBox(o)
            return small(o) ? Math.hypot(...center(q).map((v, i) => v - [x, y][i])) < 23.5 : Math.hypot(Math.max(q.left - x, 0, x - q.right), Math.max(q.top - y, 0, y - q.bottom)) < 11.75
          })
          if (near) report("small-target", "error", el, `target is ${Math.round(r.width)}×${Math.round(r.height)} px and ${sel(near)} is too close (WCAG 2.5.8 needs 24×24 px or 24 px spacing); use a larger data-size or add gap`)
        } else if (coarse && (r.width < 43.5 || r.height < 43.5)) report("small-target", "warn", el, `target is ${Math.round(r.width)}×${Math.round(r.height)} px on a touch screen; 44×44 px is easier to hit (WCAG 2.5.5); use data-size="lg" or more padding`)
      }
    })

    run("low-contrast", () => {
      for (const el of texts) {
        if (disabled(el) || el.closest("svg") || rgba(cs(el).color)[3] < 0.1) continue
        let bg = [255, 255, 255, 1], unknown = false
        const layers = []
        for (let e = el; e; e = e.parentElement) {
          const s = cs(e)
          if (Number(s.opacity) < 1 || s.backgroundImage !== "none" || s.mixBlendMode !== "normal" || (s.filter !== "none" && e !== el)) { unknown = true; break }
          const c = rgba(s.backgroundColor)
          if (c[3] > 0) layers.push(c)
          if (c[3] >= 1) break
        }
        if (unknown || (layers.at(-1)?.[3] !== 1 && /dark/.test(cs(document.documentElement).colorScheme))) continue
        for (const c of layers.reverse()) bg = over(c, bg)
        const s = cs(el), fg = over(rgba(s.color), bg), size = parseFloat(s.fontSize)
        const need = size >= 24 || (size >= 18.66 && Number(s.fontWeight) >= 700) ? 3 : 4.5, got = ratio(fg, bg)
        if (got < need - 0.005) report("low-contrast", got < 3 - 0.005 ? "error" : "warn", el, `contrast ${got.toFixed(2)}:1 (${hex(rgba(s.color))} on ${hex(bg)}), WCAG AA needs ${need}:1; use --foreground or --muted-foreground on the kit backgrounds`)
      }
    })

    run("non-token-color", () => {
      const names = new Set(), scopes = new Set([document.documentElement]), sets = new Map(), seen = new Map()
      const scan = rules => {
        for (const r of rules) {
          const own = r.style ? [...r.style].filter(p => p.startsWith("--") && !p.startsWith("--tw-") && /#|\(/.test(r.style.getPropertyValue(p))) : []
          own.forEach(p => names.add(p))
          if (own.length && r.selectorText) { let m; try { m = root.querySelectorAll(r.selectorText) } catch (err) { if (err?.name !== "SyntaxError") throw err }; m?.forEach(e => scopes.add(e)) }
          if (r.cssRules) scan(r.cssRules)
        }
      }
      for (const sheet of document.styleSheets) { let rules; try { rules = sheet.cssRules } catch (err) { if (err?.name !== "SecurityError") throw err }; if (rules) scan(rules) }
      const probe = Object.assign(document.createElement("i"), { hidden: true })
      const tokensAt = scope => {
        if (sets.has(scope)) return sets.get(scope)
        const out = [[0, 0, 0], [255, 255, 255]]
        scope.append(probe)
        for (const n of names) { probe.style.color = "rgb(1 2 3)"; probe.style.color = `var(${n})`; const c = getComputedStyle(probe).color; if (c !== "rgb(1, 2, 3)") out.push(rgba(c)) }
        probe.remove()
        return sets.set(scope, out).get(scope)
      }
      const base = tokensAt(document.body), scopeOf = el => { let e = el; while (e && !scopes.has(e)) e = e.parentElement; return e && e !== document.documentElement && e !== document.body ? e : null }
      const match = (c, list) => list.some(t => Math.abs(t[0] - c[0]) <= 2 && Math.abs(t[1] - c[1]) <= 2 && Math.abs(t[2] - c[2]) <= 2)
      const known = (c, el) => c[3] === 0 || match(c, base) || (() => { const sc = scopeOf(el); return !!sc && !/^(input|select|textarea|img|br|hr)$/.test(sc.localName) && match(c, tokensAt(sc)) })()
      for (const el of all) {
        if (!vis(el) || el.closest("svg, img, video, canvas")) continue
        const s = cs(el), parent = el.parentElement && cs(el.parentElement), props = [["background-color", s.backgroundColor]]
        if (ownText(el) && s.color !== parent?.color) props.push(["color", s.color])
        for (const side of ["Top", "Right", "Bottom", "Left"]) if (parseFloat(s[`border${side}Width`]) > 0) props.push(["border-color", s[`border${side}Color`]])
        for (const [prop, value] of props) {
          const c = rgba(value)
          if (known(c, el)) continue
          const key = prop + hex(c)
          seen.get(key)?.els.push(el) || seen.set(key, { prop, c, els: [el] })
        }
      }
      for (const { prop, c, els } of seen.values()) {
        const el = els.find(e => !skipped(e, "non-token-color"))
        if (el) report("non-token-color", "warn", el, `${prop} ${hex(c)} on ${els.length} element${els.length > 1 ? "s" : ""} matches no --* token; use a kit token (--primary, --muted, --destructive, --chart-1 ...) or define a token for it`)
      }
    })

    run("missing-label", () => {
      const text = el => [...el.childNodes].map(n => (n.nodeType === 3 ? n.data : n.nodeType === 1 && n.getAttribute("aria-hidden") !== "true" && cs(n).display !== "none" ? n.getAttribute("aria-label") || (n.localName === "img" ? n.alt : "") || (n.localName === "svg" ? n.querySelector("title")?.textContent || "" : text(n)) : "")).join("")
      const name = el => {
        const by = el.getAttribute("aria-labelledby")
        if (by) return by.split(/\s+/).map(id => document.getElementById(id)?.textContent || "").join(" ")
        if (el.getAttribute("aria-label")) return el.getAttribute("aria-label")
        if (el.localName === "img") return el.hasAttribute("alt") ? "alt" : ""
        if (el.labels?.length) return [...el.labels].map(text).join(" ")
        if (/^(submit|reset|button)$/.test(el.type) && el.localName === "input") return el.value || el.type
        if (/^(input|select|textarea)$/.test(el.localName)) return el.title || el.placeholder || ""
        return text(el) || el.title
      }
      for (const el of all) {
        if (!el.matches(NAMED) || !vis(el) || el.closest('[aria-hidden="true"]') || el.getAttribute("role") === "presentation") continue
        if (!name(el).trim()) report("missing-label", "error", el, el.localName === "img" ? "image has no alt attribute; add alt (empty for decoration)" : `${el.getAttribute("role") || el.localName} has no accessible name; add visible text, a <label>, or aria-label`)
      }
    })

    run("heading-order", () => {
      const hs = all.filter(el => /^h[1-6]$/.test(el.localName) || (el.getAttribute("role") === "heading" && el.hasAttribute("aria-level"))).filter(el => el.checkVisibility() && !el.closest('[aria-hidden="true"]'))
      let last = 0, h1 = 0
      for (const el of hs) {
        const level = Number(el.getAttribute("aria-level")) || Number(el.localName[1])
        if (level === 1 && ++h1 === 2) report("heading-order", "warn", el, "second h1 on the page; use one h1 for the page title and h2 for sections")
        if (last && level > last + 1) report("heading-order", "warn", el, `h${level} follows h${last}; do not skip heading levels`)
        last = level
      }
    })

    run("misaligned", () => {
      const rtl = cs(document.documentElement).direction === "rtl"
      for (const parent of all) {
        if (parent.childElementCount < 2 || !vis(parent) || (/flex|grid/.test(cs(parent).display) && !/column/.test(cs(parent).flexDirection) && cs(parent).display.includes("flex")) || /center|end|right/.test(cs(parent).alignItems + cs(parent).textAlign + cs(parent).justifyItems)) continue
        const kids = [...parent.children].filter(el => vis(el) && !/absolute|fixed/.test(cs(el).position) && !/inline|contents|table-cell/.test(cs(el).display) && cs(el).float === "none" && !/center|end/.test(cs(el).alignSelf + cs(el).justifySelf) && cs(el).marginInlineStart !== "auto")
        for (let i = 1; i < kids.length; i++) {
          const a = box(kids[i - 1]), b = box(kids[i])
          if (b.top < a.bottom - 0.5 || Math.min(a.right, b.right) <= Math.max(a.left, b.left)) continue
          const d = rtl ? Math.abs(a.right - b.right) : Math.abs(a.left - b.left)
          if (d >= 1 && d <= 7 && Math.abs(a.left + a.right - b.left - b.right) >= 2) report("misaligned", "warn", kids[i], `start edge is ${d.toFixed(1)} px off the sibling above (${sel(kids[i - 1])}); align both to the same edge or padding`)
        }
      }
    })

    run("empty-region", () => {
      const limit = Math.max(1200, innerHeight * 1.5)
      for (const parent of all) {
        const d = cs(parent).display
        if (!/grid|flex/.test(d) || (d.includes("flex") && /column/.test(cs(parent).flexDirection)) || !vis(parent)) continue
        const align = el => (cs(el).alignSelf === "auto" ? cs(parent).alignItems : cs(el).alignSelf)
        const items = [...parent.children].filter(el => vis(el) && !/absolute|fixed|sticky/.test(cs(el).position) && box(el).width >= 120 && /normal|stretch|start/.test(align(el)))
        const rows = []
        for (const el of items) { const r = box(el), row = rows.find(l => l.some(o => Math.min(r.bottom, box(o).bottom) - Math.max(r.top, box(o).top) > 0 && box(o).top === r.top)); row ? row.push(el) : rows.push([el]) }
        for (const row of rows.filter(l => l.length > 1)) {
          const bottom = Math.max(...row.map(el => box(el).bottom)), height = bottom - Math.min(...row.map(el => box(el).top))
          if (height < 160 || height > limit || row.some(el => el.matches('[data-slot="sidebar"], [data-slot="sidebar-wrapper"]') || el.querySelector('[data-slot="sidebar"]'))) continue
          const empty = row.map(el => {
            const s = cs(el), range = document.createRange()
            let end = box(el).top + parseFloat(s.borderTopWidth) + parseFloat(s.paddingTop)
            for (const e of el.querySelectorAll("*")) {
              if (!vis(e) || cs(e).position === "sticky") continue
              const es = cs(e)
              let b = 0
              if (ownText(e)) { range.selectNodeContents(e); b = range.getBoundingClientRect().bottom }
              else if (/^(img|svg|canvas|video|input|select|textarea|button|hr|iframe|progress|meter)$/.test(e.localName) || rgba(es.backgroundColor)[3] > 0 || parseFloat(es.borderBottomWidth) > 0 || es.backgroundImage !== "none") b = box(e).bottom
              end = Math.max(end, b)
            }
            return bottom - end - parseFloat(s.paddingBottom) - parseFloat(s.borderBottomWidth)
          })
          const fullest = Math.min(...empty)
          row.forEach((el, i) => {
            const start = !/^(normal|stretch)$/.test(align(el))
            if (start && row.length > 2) return
            if (empty[i] >= 96 && empty[i] >= height * 0.25 && fullest <= 32) report("empty-region", "warn", el, `${Math.round(empty[i])} px empty below the content while ${sel(row[empty.indexOf(fullest)])} fills the ${Math.round(height)} px row; ${start ? "move content into it or span it over fewer rows" : "move content into it, span it over fewer rows, or align the row to start"}`)
          })
        }
      }
    })

    run("card-height", () => {
      for (const parent of all) {
        const d = cs(parent).display
        if (!/grid|flex/.test(d) || (d.includes("flex") && /column/.test(cs(parent).flexDirection)) || !vis(parent)) continue
        const entries = []
        for (const kid of parent.children) {
          if (!vis(kid) || /absolute|fixed|sticky/.test(cs(kid).position)) continue
          const card = kid.matches('[data-slot="card"]') ? kid : kid.childElementCount === 1 && kid.firstElementChild.matches('[data-slot="card"]') ? kid.firstElementChild : null
          if (card && vis(card)) entries.push({ kid, card })
        }
        if (entries.length < 2) continue
        const rows = []
        for (const e of entries) { const r = box(e.card), row = rows.find(l => l.some(o => Math.abs(box(o.card).top - r.top) <= 2 && Math.min(r.right, box(o.card).right) <= Math.max(r.left, box(o.card).left) + 2)); row ? row.push(e) : rows.push([e]) }
        const startRow = /start/.test(cs(parent).alignItems)
        for (const row of rows.filter(l => l.length > 1)) {
          if (startRow && row.length >= 3) continue
          const tall = Math.max(...row.map(e => box(e.card).height))
          for (const e of row) if (tall - box(e.card).height > 2) report("card-height", "error", e.card, `card is ${Math.round(box(e.card).height)} px tall while sibling card in the same row is ${Math.round(tall)} px; stretch the row (align-items: stretch) and give wrapped cards height: 100%`)
        }
      }
    })

    run("gap-inconsistent", () => {
      for (const parent of all) {
        const s = cs(parent), d = s.display
        if (!/flex|grid/.test(d) || !vis(parent) || /space-between|space-around|space-evenly/.test(s.justifyContent + s.alignContent)) continue
        const col = d.includes("flex") && /column/.test(s.flexDirection)
        const kids = [...parent.children].filter(el => vis(el) && !/absolute|fixed|sticky/.test(cs(el).position))
        if (kids.length < 3 || kids.some(k => k.matches('[data-slot$="separator"], hr')) || (col && kids.some(k => /^h[1-6]$/.test(k.localName) || k.matches('[data-slot="field-description"]')))) continue
        const rtl = s.direction === "rtl", pr = box(parent)
        const groups = col ? [kids.sort((a, b) => box(a).top - box(b).top)] : visualLines(kids).map(l => l.sort((a, b) => rtl ? box(b).right - box(a).right : box(a).left - box(b).left))
        for (const line of groups.filter(l => l.length >= 3)) {
          const gaps = []
          for (let i = 1; i < line.length; i++) { const a = box(line[i - 1]), b = box(line[i]), g = col ? b.top - a.bottom : rtl ? a.left - b.right : b.left - a.right; if (g < -1) { gaps.length = 0; break } gaps.push({ g, el: line[i] }) }
          if (gaps.length < 2) continue
          const last = gaps.at(-1), eb = box(last.el), endTouch = col ? Math.abs(pr.bottom - parseFloat(s.paddingBottom) - parseFloat(s.borderBottomWidth) - eb.bottom) <= 2 : rtl ? Math.abs(eb.left - pr.left - parseFloat(s.paddingLeft) - parseFloat(s.borderLeftWidth)) <= 2 : Math.abs(pr.right - parseFloat(s.paddingRight) - parseFloat(s.borderRightWidth) - eb.right) <= 2
          const check = endTouch && last.g > Math.min(...gaps.map(x => x.g)) * 2 + 4 ? gaps.slice(0, -1) : gaps
          if (check.length < 2) continue
          const vals = check.map(x => Math.round(x.g)), min = Math.min(...vals), max = Math.max(...vals)
          if (max - min > 2) report("gap-inconsistent", "warn", check.find(x => Math.round(x.g) === max).el, `gaps between siblings in ${sel(parent)} vary (${vals.join(", ")} px); use a uniform gap on the container instead of mixed margins`)
        }
      }
    })

    run("controls-touching", () => {
      const ctrls = all.filter(el => el.matches(ROW_CONTROLS) && !el.matches(CHOICES) && vis(el) && !/absolute|fixed/.test(cs(el).position) && !el.parentElement?.closest(INSIDE))
      const edged = el => { const s = cs(el); return rgba(s.backgroundColor)[3] > 0.05 || (parseFloat(s.borderLeftWidth) > 0 && rgba(s.borderLeftColor)[3] > 0.05) || (parseFloat(s.borderRightWidth) > 0 && rgba(s.borderRightColor)[3] > 0.05) }
      const byParent = new Map()
      for (const el of ctrls) { const key = rowKey(el, true); if (key) byParent.get(key)?.push(el) || byParent.set(key, [el]) }
      for (const list of byParent.values()) for (const line of visualLines(list).filter(l => l.length > 1)) {
        const rtl = cs(line[0]).direction === "rtl", ordered = line.sort((a, b) => rtl ? box(b).right - box(a).right : box(a).left - box(b).left)
        for (let i = 1; i < ordered.length; i++) {
          const prev = ordered[i - 1], cur = ordered[i], gap = rtl ? box(prev).left - box(cur).right : box(cur).left - box(prev).right
          if (gap > 1 || gap < -2 || (!edged(prev) && !edged(cur))) continue
          const joined = prev.closest(JOINED)
          if (!joined || !joined.contains(cur)) report("controls-touching", "error", cur, `controls touch (${Math.round(gap)} px gap with ${sel(prev)}); add gap (for example 0.5rem) on the container`)
        }
      }
    })

    run("overflow-container", () => {
      for (const parent of all) {
        if (parent === document.body || parent === document.documentElement || !vis(parent) || parent.closest('[data-slot="carousel"], [aria-roledescription="carousel"], svg')) continue
        const ps = cs(parent)
        if (/contents|inline/.test(ps.display) || /auto|scroll/.test(ps.overflowX + ps.overflowY) || parent.clientWidth < 4 || parent.clientHeight < 4 || (ps.webkitLineClamp && ps.webkitLineClamp !== "none" && ps.webkitLineClamp !== "0") || ps.textOverflow === "ellipsis") continue
        const pr = box(parent), clipY = /hidden|clip/.test(ps.overflowY)
        for (const kid of parent.children) {
          if (!vis(kid) || !/static|relative/.test(cs(kid).position) || kid.hasAttribute("popover") || kid.localName === "dialog") continue
          const ks = cs(kid)
          if (ks.transform !== "none" || (/hidden|clip/.test(ps.overflowX + ps.overflowY) && /^(img|video|canvas)$/.test(kid.localName))) continue
          if (parseFloat(ks.marginLeft) < -1 || parseFloat(ks.marginRight) < -1 || parseFloat(ks.marginTop) < -1 || parseFloat(ks.marginBottom) < -1) continue
          const kr = box(kid)
          if (kr.right > pr.right + 2 || kr.left < pr.left - 2 || (clipY && (kr.bottom > pr.bottom + 2 || kr.top < pr.top - 2))) report("overflow-container", "error", kid, `child (${Math.round(kr.width)}×${Math.round(kr.height)} px) overflows ${sel(parent)} (${Math.round(pr.width)}×${Math.round(pr.height)} px); add min-width: 0, flex-wrap, or an overflow-x: auto wrapper`)
        }
      }
    })

    run("focus-clipped", () => {
      for (const el of targets) {
        if (cs(el).display === "inline" || el.closest("table, [data-slot='carousel']")) continue
        const er = box(el)
        for (let p = el.parentElement, d = 0; p && p !== document.body && d < 4; p = p.parentElement, d++) {
          if (p.matches(CLIP_OK)) break
          const ps = cs(p), cx = /hidden|clip/.test(ps.overflowX), cy = /hidden|clip/.test(ps.overflowY)
          if (!cx && !cy) continue
          const pr = box(p), left = pr.left + p.clientLeft, right = left + p.clientWidth, top = pr.top + p.clientTop, bottom = top + p.clientHeight
          if ((cx && (er.left - left < 2.5 || right - er.right < 2.5)) || (cy && (er.top - top < 2.5 || bottom - er.bottom < 2.5))) {
            report("focus-clipped", "warn", el, `focus ring is clipped by ${sel(p)} (overflow: ${ps.overflowX}/${ps.overflowY}); add padding or remove overflow: hidden`)
            break
          }
        }
      }
    })

    run("icon-center", () => {
      for (const el of all) {
        if (!el.matches(ICON_HOST) || !vis(el)) continue
        const s = cs(el), er = box(el)
        if (er.height > 48 || /column/.test(s.flexDirection)) continue
        const mid = er.top + er.height / 2
        for (const svg of el.children) {
          if (svg.localName !== "svg" || !vis(svg) || /absolute|fixed/.test(cs(svg).position)) continue
          const sr = box(svg), diff = Math.abs(sr.top + sr.height / 2 - mid)
          if (sr.height > 4 && diff > 2) report("icon-center", "warn", svg, `icon center is ${diff.toFixed(1)} px off ${sel(el)} center; use display: inline-flex and align-items: center`)
        }
      }
    })

    run("label-align", () => {
      for (const label of all) {
        if (label.localName !== "label" || !vis(label)) continue
        const ctrl = label.control
        if (!ctrl || !vis(ctrl) || ctrl.localName === "textarea") continue
        const lr = box(label), cr = box(ctrl), lh = parseFloat(cs(label).lineHeight) || parseFloat(cs(label).fontSize) * 1.4
        if (cr.height > 48 || lr.height > lh * 1.6 || Math.min(lr.right, cr.right) > Math.max(lr.left, cr.left) + 2 || Math.max(lr.top, cr.top) - Math.min(lr.bottom, cr.bottom) > 16) continue
        const diff = Math.abs(lr.top + lr.height / 2 - (cr.top + cr.height / 2))
        if (diff > 3) report("label-align", "warn", label, `label center is ${diff.toFixed(1)} px off ${sel(ctrl)} center; align the row with align-items: center`)
      }
    })

    return { findings }
  }

  function watchShift(options = {}) {
    const threshold = options.threshold ?? 1
    const els = [...document.querySelectorAll(options.selector || TARGETS)].filter(el => el.checkVisibility() && el.getBoundingClientRect().width > 0 && !el.closest('[aria-hidden="true"]'))
    const scroller = el => { for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) { const s = getComputedStyle(p); if (/fixed|sticky/.test(s.position) || /auto|scroll/.test(s.overflowX + s.overflowY)) return p } return null }
    const pos = (el, sc) => { const r = el.getBoundingClientRect(); if (!sc) return [r.left + scrollX, r.top + scrollY]; const q = sc.getBoundingClientRect(); return [r.left - q.left + sc.scrollLeft, r.top - q.top + sc.scrollTop] }
    const base = new Map(els.map(el => { const sc = scroller(el); return [el, { sc, at: pos(el, sc) }] })), moved = new Map()
    const measure = () => { for (const [el, { sc, at }] of base) { if (!el.isConnected || !el.checkVisibility()) continue; const [x, y] = pos(el, sc), d = Math.max(Math.abs(x - at[0]), Math.abs(y - at[1])); if (d >= threshold && d > (moved.get(el)?.d ?? 0)) moved.set(el, { d, dx: x - at[0], dy: y - at[1] }) } }
    const ro = new ResizeObserver(measure), seen = new Set()
    for (const el of els) for (let p = el; p && !seen.has(p); p = p.parentElement) seen.add(p) && ro.observe(p)
    let frame = requestAnimationFrame(function tick() { measure(); frame = requestAnimationFrame(tick) }), score = null, po
    if (PerformanceObserver.supportedEntryTypes?.includes("layout-shift")) { score = 0; po = new PerformanceObserver(list => list.getEntries().forEach(e => (score += e.value))); po.observe({ type: "layout-shift" }) }
    return {
      stop() {
        measure(); cancelAnimationFrame(frame); ro.disconnect(); po?.takeRecords().forEach(e => (score += e.value)); po?.disconnect()
        return { findings: [...moved].map(([el, m]) => ({ rule: "layout-shift", severity: "error", selector: sel(el), message: `moved ${Math.round(m.dx)} px across and ${Math.round(m.dy)} px down during the interaction; reserve space for messages (min-height) or show them where they do not push controls` })), score }
      },
    }
  }

  lint.watchShift = watchShift
  lint.rules = RULES
  window.clankerDesignLint = lint
})()
