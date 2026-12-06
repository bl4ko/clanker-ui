# Standard UI check (`layout-lint.mjs`)

The standard UI test for an app is **markup lint + design lint through [layout-lint.mjs](layout-lint.mjs) across 3 widths (1440×900, 1280×800, 390×844) × 2 color schemes (light, dark), with 0 errors**. Run it against the local dev server during development, and run it once against the **deployed** URL too (`--base-url https://...`): edge rewrites (for example a CDN e-mail obfuscation script blocked by Trusted Types) only show on the deployed host.

`layout-lint.mjs` has no dependencies besides `playwright`. Put it next to `markup-lint.js` and `design-lint.js` (or point directly at the skill's `references/` directory) and pass a JSON config:

```json
{
  "baseUrl": "http://127.0.0.1:8300",
  "login": {
    "path": "/login",
    "steps": [
      { "fill": "#email", "value": "demo@example.com" },
      { "fill": "#password", "value": "secret123" },
      { "click": "button[type=submit]" }
    ],
    "waitFor": "[data-slot='sidebar-wrapper']"
  },
  "pages": [
    "/",
    { "name": "settings-dialog", "path": "/settings", "steps": [{ "click": "#open-dialog" }, { "waitFor": "[data-slot='dialog-content'][data-open]" }] }
  ],
  "viewports": [{ "width": 1440, "height": 900 }, { "width": 1280, "height": 800 }, { "width": 390, "height": 844 }],
  "schemes": ["light", "dark"],
  "ignore": [
    { "rule": "small-target", "selector": "sidebar-menu-action", "reason": "https://github.com/bl4ko/clanker-ui/issues/..." }
  ],
  "out": "out/layout-lint"
}
```

```sh
node references/layout-lint.mjs layout-lint.json
node references/layout-lint.mjs layout-lint.json --base-url https://app.example.com --out out/layout-lint-prod
```

- Every `ignore` entry matches `rule`, `page`, `selector`, and `message` as regular expressions and requires a `reason` (an issue link).
- The runner loads `markup-lint.js` as an init script, runs `design-lint.js`, collects console errors, page errors, HTTP 4xx/5xx responses, and CSP violations, saves screenshots under `<out>/shots/`, writes `<out>/findings.json`, and exits `1` on any unignored error.
- Pass `--engines chromium,firefox,webkit` (or `"engines"` in config) to run all three browser engines.

# Automated check

Serve the page with the CSP from [csp.md](csp.md): the Go server there sends the header; `python3 -m http.server 8300 --bind 127.0.0.1 --directory static` works when every page has the CSP meta tag. Then run a check with Playwright for Python:

```python
from playwright.sync_api import sync_playwright

with sync_playwright() as p:
    page = p.chromium.launch().new_page()
    errors = []
    page.on("console", lambda m: m.type == "error" and errors.append(m.text))
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.goto("http://127.0.0.1:8300/", wait_until="load")
    page.get_by_role("button", name="Open").click()
    page.wait_for_selector('[data-slot="dialog-content"][data-open]')
    page.keyboard.press("Escape")
    page.wait_for_selector('[data-slot="dialog-content"]:not([open])', state="attached")
    assert not errors, errors
```

- Open popups have `data-open` (and `data-state="open"`); closed ones have `data-closed`. A `<dialog>` keeps `open` until its exit animation ends, so wait for the attribute, not for a fixed time.
- Toasts appear as `[data-slot="toast"]` inside `[data-slot="toast-viewport"]`.
- All events and their `detail` fields: [events.md](events.md).
- A page without an icon link makes the browser request `/favicon.ico`; on a static server that 404 is a console error and fails the check. Add `<link rel="icon" href="/favicon.svg">` with a real file, or `<link rel="icon" href="data:,">` for no icon (`img-src data:` is in the CSP).
- A `form:submit` that the app does not cancel navigates (native submit). In a check of a static page, the listener must call `event.preventDefault()`.

# Markup lint

[markup-lint.js](markup-lint.js) checks the authored markup against the component catalog. It is plain JavaScript without dependencies, the catalog is inside the file, and it does not change the page. Load it like the design lint, but before the page loads: `context.add_init_script(path=...)` (Node: `context.addInitScript({ path })`). It keeps a copy of the HTML as written, taken when the document is parsed and before the kit module runs, and `clankerMarkupLint()` checks that copy, also the contents of `<template>` elements. Markup that the app builds later with `h()` is not checked. Loaded after the page was parsed (`page.evaluate(source)`, a module, or `defer`), it has no copy and returns one `late-load` error that says how to load it.

`clankerMarkupLint(options)` returns `{ findings: [{ rule, severity, selector, message }] }`, like `clankerDesignLint`. `options.rules` runs only the named rules (`clankerMarkupLint.rules` lists all). `data-lint-ignore` skips an element and its children, as in the design lint (`data-lint-ignore="unknown-class"` for one rule).

| Rule | Severity | What it finds | Fix |
| --- | --- | --- | --- |
| `unknown-slot` | error | A `data-slot` that no component has. | The part names in `components/<name>.md`. |
| `part-outside-root` | error | A part whose behavior needs its root (`dialog-content`, `select-item`, `tabs-trigger`, ...) outside that root and not linked to it by id. | Put it inside the root, or give the root an `id` and point to it. |
| `unknown-attr` | error | A kit attribute on a part that does not take it: a `data-variant` or `data-size` where the part has none, an attribute of another part of the component, or a typo of a valid name. Other `data-*` attributes are app data and pass. | The Write column and the options of the component file. |
| `bad-value` | error | A value that is not in the list, a value that is not a number, `="false"` or a value on a `boolean`, a bare attribute where only `="true"` turns it on (`data-disabled` on `field`), an `id` that no element has. | The listed values; `="true"` for on, no attribute for off. |
| `kit-added` | error | A part or a state attribute that the kit writes (`switch-thumb`, `data-state`, `data-open`), written in the HTML. | Remove it; style on the state attribute instead. |
| `missing-group` | error | A component whose group module is not loaded, readable and `.min` files mixed, or `clanker-ui.min.js` with a group file. | The file sets in `SKILL.md`, step 2. |
| `unknown-class` | error, warn | A class that no rule in the page stylesheets matches: error when it looks like a Tailwind utility (a `md:` variant, `[...]`, a utility prefix such as `mt-`, `w-`, `text-`, or `flex`), warning otherwise. | Kit parts and attributes, or a rule in `app.css`. |

During development, `<script src="/markup-lint.js"></script>` in the `<head>` (a classic script before the kit module) logs each finding once after `load` as `clanker-ui markup: <rule> <selector>: <message>` (`console.error` or `console.warn`), so the console check above fails on it. Do not ship it.

Run both lints in one check:

```python
import pathlib
from playwright.sync_api import sync_playwright

DESIGN = pathlib.Path("design-lint.js").read_text()

with sync_playwright() as p:
    for engine in (p.chromium, p.firefox, p.webkit):
        browser = engine.launch()
        for scheme in ("light", "dark"):
            for width, height in ((1280, 800), (390, 844)):
                context = browser.new_context(viewport={"width": width, "height": height}, color_scheme=scheme)
                context.add_init_script(path="markup-lint.js")
                page = context.new_page()
                errors = []
                page.on("console", lambda m: m.type == "error" and errors.append(m.text))
                page.goto("http://127.0.0.1:8300/", wait_until="load")
                page.evaluate(DESIGN)
                findings = page.evaluate("() => [...clankerMarkupLint().findings, ...clankerDesignLint().findings]")
                assert not errors, errors
                assert not [f for f in findings if f["severity"] == "error"], findings
                context.close()
        browser.close()
```

# Design lint

[design-lint.js](design-lint.js) finds design mistakes that a person sees in a screenshot: buttons of two sizes in one row, two primary buttons, cut text, a page wider than the phone, small targets, low contrast, colors that are not kit tokens, missing labels, skipped headings, edges that are almost aligned, a card with a large empty area, and controls that move after an interaction. It is plain JavaScript without dependencies. It does not change the page.

The file is one expression that defines `window.clankerDesignLint`. Load it from the test, not from the page: the kit CSP blocks inline scripts, and the page does not need it. Two ways work under the kit CSP (with `require-trusted-types-for 'script'`) in Chromium, Firefox, and WebKit:

- `page.evaluate(source)` after each navigation (the whole file as the expression).
- `context.add_init_script(path=...)` (Node: `context.addInitScript({ path })`) once; every page in the context then has the lint.

Run it at 1280 and 390 px, in light and dark (`color_scheme`), after the page is ready (data loaded, animations done):

```python
import pathlib
from playwright.sync_api import sync_playwright

LINT = pathlib.Path("design-lint.js").read_text()

with sync_playwright() as p:
    for engine in (p.chromium, p.firefox, p.webkit):
        browser = engine.launch()
        for scheme in ("light", "dark"):
            for width, height in ((1280, 800), (390, 844)):
                page = browser.new_page(viewport={"width": width, "height": height}, color_scheme=scheme)
                page.goto("http://127.0.0.1:8300/", wait_until="load")
                page.evaluate(LINT)
                findings = page.evaluate("() => clankerDesignLint().findings")
                errors = [f for f in findings if f["severity"] == "error"]
                assert not errors, errors
                page.close()
        browser.close()
```

```js
import fs from "node:fs/promises"
import playwright from "playwright"

const source = await fs.readFile("design-lint.js", "utf8")
const { chromium } = playwright
const browser = await chromium.launch()
const page = await browser.newPage({ viewport: { width: 390, height: 844 }, colorScheme: "dark" })
await page.goto("http://127.0.0.1:8300/")
await page.evaluate(source)
const { findings } = await page.evaluate(() => clankerDesignLint())
console.log(findings.filter(f => f.severity === "error"))
await browser.close()
```

`clankerDesignLint(options)` returns `{ findings: [{ rule, severity, selector, message }] }`. `severity` is `error` (fix it) or `warn` (look at the screenshot and decide). `selector` is a CSS path to the element (an `id` when it has one); `message` gives the measured values and the fix. Options:

| Option | Effect |
| --- | --- |
| `rules: ["low-contrast", ...]` | Run only these rules. `clankerDesignLint.rules` lists all. |
| `root: element` | Check only this element and its children (`horizontal-scroll` still measures the page). |
| `ignore: [selector, ...]` or `{ rule: [selector, ...], "*": [...] }` | Skip elements in these selectors, for all rules or for one rule. |
| `coarse: true` | Treat the pointer as touch (default: `matchMedia("(pointer: coarse)")`). Adds the 44 px `small-target` warnings. |

In the markup, `data-lint-ignore` skips the element and its children for all rules, and `data-lint-ignore="button-size-mismatch misaligned"` for the named rules. Use it only for an intended exception, such as a showcase of all button sizes.

Layout shift: `clankerDesignLint.watchShift(options?)` records the position of every visible interactive element (or `options.selector`). Do the interaction, wait for the result to show, then call `stop()`. It returns `{ findings, score }`: a `layout-shift` error for each element that moved by `options.threshold` px (default 1) or more, also when it moved back later. `score` is the sum of the browser `layout-shift` entries in Chromium; Firefox and WebKit do not have this entry type, so `score` is `null` there and the findings come from a `ResizeObserver` and an animation-frame check, which work in all three engines.

```python
page.evaluate("() => { window.watch = clankerDesignLint.watchShift() }")
page.fill("#email", "abc")
page.keyboard.press("Tab")
page.wait_for_selector('[data-slot="field-error"]')
result = page.evaluate("() => window.watch.stop()")
assert not result["findings"], result["findings"]
```

| Rule | Severity | What it finds | Why | Fix |
| --- | --- | --- | --- | --- |
| `button-size-mismatch` | error | Buttons, inputs, input groups, native selects, select triggers, and horizontal toggle groups (the outer height of the group) in one row (the same flex or grid line, or a toolbar, button group, or footer) with different heights. Switches, checkboxes, and radios are not compared. | A row of controls with two heights looks broken. | One `data-size` for the row: `sm` buttons with `data-size="sm"` inputs and select triggers; a search `input-group` next to `sm` select triggers needs `sm` too, or default triggers; a `toggle-group` next to a 32 px input takes the default size. Icon buttons: `icon` with default, `icon-sm` with `sm`. |
| `control-height-mismatch` | error | Mixed controls (`button`, `badge`, `input`, `select`, `native-select`, `input-group`, `toggle`, `toggle-group`) in one visual control row, including across wrapper `div`s; a `badge` placed in a control row is always an error. | A 20 px badge next to 32 px buttons or mismatched heights across wrapped controls breaks the row rhythm. | Keep badges beside titles or text instead of control rows; match `data-size` on all controls in the row. |
| `multiple-primary` | error | Two or more default-variant buttons in one dialog, card, footer, toolbar, button group, form, or popover. | The user cannot see the main action. | Keep one button without `data-variant`; give the others `outline`, `secondary`, or `ghost`. |
| `text-clipped` | error, warn | Text cut by `overflow: hidden` or `clip` without an ellipsis (error); an ellipsis without a `title`, `aria-label`, or tooltip (warn). | Cut text hides content without a sign. | Let the text wrap (`min-width: 0`, `overflow-wrap`), or truncate with `text-overflow: ellipsis` and a `title` or a `tooltip`. |
| `horizontal-scroll` | error | The page is wider than the viewport; names up to five elements that end outside it. | Phones scroll sideways and cut the layout. | `min-width: 0` on flex and grid children, `flex-wrap: wrap`, one column below `40rem`, or a `scroll-area` or `overflow-x: auto` wrapper for wide tables and code. |
| `small-target` | error, warn | An interactive element under 24×24 px with another target nearer than 24 px (error, WCAG 2.5.8); under 44×44 px with a touch pointer (warn, WCAG 2.5.5). Inline links in text, sliders, and disabled controls are exempt. An absolute `::before` or `::after` with negative insets counts as hit area. | Small targets close together cause wrong clicks. | `data-size="icon"` or larger, a `gap` of `0.5rem` or more, or a larger hit area. |
| `low-contrast` | error, warn | Text contrast from the computed colors (`oklch`, `color-mix`, `light-dark`, alpha layers) under WCAG AA: 4.5:1, or 3:1 for large text. Under 3:1 is an error, from 3:1 to AA a warning. Disabled controls are exempt; text on images or gradients is skipped. | Users cannot read it. | `--foreground` or `--muted-foreground` on `--background`, `--card`, `--muted`; `--primary-foreground` on `--primary`. Do not lower the opacity of text. |
| `non-token-color` | warn | A text, background, or border color that matches no `--*` custom property in scope (alpha variants of a token match). One finding per color, with the number of elements. | Hard-coded colors break dark mode and themes. | Use a kit token, or define an app token in `:root` and in dark mode and use it. |
| `missing-label` | error | Buttons, links, inputs, selects, and ARIA widgets without an accessible name; images without `alt`. | Screen readers announce "button" only. | Visible text, `<label for>`, `field-label`, or `aria-label` on icon buttons; `alt=""` for decoration. |
| `heading-order` | warn | A heading level that skips a level (h2 to h4), and a second h1. | The outline of the page is broken for assistive technology. | One h1; the next level for each nested section. Style with classes, not with the level. |
| `misaligned` | warn | Stacked siblings whose start edges differ by 1 to 7 px. Centered and end-aligned stacks are exempt. | Almost-aligned edges look like a mistake. | The same `margin` and `padding` on both, or the same container padding. |
| `empty-region` | warn | A card or column in a grid or flex row with 96 px or more (and 25 % or more of the row) empty below its content while a neighbor fills the row. A start-aligned row of three or more columns (a board) is not checked. | A short card next to a tall one leaves a hole. | Move content into it, stack two cards in the column, `align-items: start` with less height, or one column. |
| `card-height` | error | Cards in the same grid or flex row with heights differing by more than 2 px. A start-aligned row of three or more columns (a board) is exempt. | Unequal card bottoms in one row look broken. | Use `align-items: stretch` on the row and `height: 100%` on wrapped cards. |
| `gap-inconsistent` | warn | Three or more siblings in one flex or grid row or column whose adjacent gaps vary by more than 2 px (excluding `space-between`, separators, and `margin-inline-start: auto` end pushes). | Mixed margins create uneven spacing. | Replace per-item margins with a single `gap` on the container. |
| `controls-touching` | error | Two adjacent controls in one visual row with 1 px or less gap outside a joined group (`button-group`, `input-group`, `toggle-group`, `tabs-list`, `theme-switch`, `pagination-content`). | Adjacent buttons or inputs touch with no separation. | Add `gap` (for example `0.5rem`) on the flex or grid container (such as `card-footer`). |
| `overflow-container` | error | A visible in-flow child extends more than 2 px outside a non-scrolling container. | Content escapes or clips inside cards and panels even when the page itself does not scroll sideways. | Add `min-width: 0`, `flex-wrap: wrap`, or an `overflow-x: auto` wrapper. |
| `focus-clipped` | warn | A focusable control sits within 2.5 px of an ancestor with `overflow: hidden` or `clip`. | The 3 px focus ring is cut off when keyboard focus lands on the control. | Add padding on the clipping container or remove `overflow: hidden`. |
| `icon-center` | warn | An `<svg>` icon inside a single-line horizontal control whose vertical center is more than 2 px off the control's center. | Off-center icons make buttons and badges look misaligned. | Use `display: inline-flex` and `align-items: center`. |
| `label-align` | warn | A single-line `<label>` placed beside its control whose vertical center is more than 3 px off the control's center. | Misaligned horizontal labels look detached from their inputs or switches. | Align the label and control row with `align-items: center`. |
| `layout-shift` | error | From `watchShift()`: interactive elements that moved during the interaction. | Controls that jump make the user click the wrong one (for example an error message that shows on blur and pushes the Save button). | Keep the space for messages (`min-height`), or show them where they do not push controls (beside the field, a `toast`). |

Known results on kit parts (shadcn values that the kit keeps for parity). With `clanker-ui-a11y.css` loaded, as every app should: `low-contrast` warnings for chat parts (`attachment-description`, `bubble-content`), a `low-contrast` error for `trace-description` (2.71:1), and a `small-target` error for `sidebar-menu-action` (20 px) from the `md` breakpoint. Without it, also warnings for the destructive button and badge (3.83:1), `kbd`, the avatar fallback, muted text on `--muted` (4.35:1), and the status badges and alerts. Fix all other findings.
