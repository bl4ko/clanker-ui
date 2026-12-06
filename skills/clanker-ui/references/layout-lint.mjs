import fs from "node:fs/promises"
import { createRequire } from "node:module"
import path from "node:path"
import { fileURLToPath } from "node:url"

function loadPlaywright() {
  for (const base of [path.join(process.cwd(), "package.json"), import.meta.url]) {
    const req = createRequire(base)
    for (const pkg of ["playwright", "playwright-core"]) {
      try {
        return req(pkg)
      } catch {}
    }
  }
  throw new Error("playwright is not installed; run npm i -D playwright")
}

const HERE = path.dirname(fileURLToPath(import.meta.url))
const MARKUP_PATH = path.join(HERE, "markup-lint.js")
const DESIGN_PATH = path.join(HERE, "design-lint.js")
const DEFAULT_VIEWPORTS = [
  { width: 1440, height: 900 },
  { width: 1280, height: 800 },
  { width: 390, height: 844 },
]
const DEFAULT_SCHEMES = ["light", "dark"]

function parseArgs(argv) {
  const opts = { config: null, baseUrl: null, out: null, engines: null }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === "--base-url" && argv[i + 1]) opts.baseUrl = argv[++i]
    else if (a === "--out" && argv[i + 1]) opts.out = argv[++i]
    else if (a === "--engines" && argv[i + 1]) opts.engines = argv[++i].split(",").filter(Boolean)
    else if (!a.startsWith("-") && !opts.config) opts.config = a
    else throw new Error(`unknown argument: ${a}`)
  }
  if (!opts.config) throw new Error("usage: node layout-lint.mjs <config.json> [--base-url URL] [--out DIR] [--engines chromium,firefox,webkit]")
  return opts
}

function compileIgnore(list = []) {
  return list.map((entry, idx) => {
    if (!entry.reason) throw new Error(`ignore[${idx}] requires a reason (issue link)`)
    return {
      rule: entry.rule ? new RegExp(entry.rule) : null,
      page: entry.page ? new RegExp(entry.page) : null,
      selector: entry.selector ? new RegExp(entry.selector) : null,
      message: entry.message ? new RegExp(entry.message) : null,
      reason: entry.reason,
    }
  })
}

function matchIgnore(ignores, finding) {
  return ignores.find(ig =>
    (!ig.rule || ig.rule.test(finding.rule)) &&
    (!ig.page || ig.page.test(finding.page)) &&
    (!ig.selector || ig.selector.test(finding.selector || "")) &&
    (!ig.message || ig.message.test(finding.message || "")),
  )
}

function slug(name) {
  return String(name).replace(/^\/+/, "").replace(/[^a-zA-Z0-9._-]+/g, "_").replace(/^_+|_+$/g, "") || "index"
}

async function runSteps(page, steps = []) {
  for (const step of steps) {
    if (step.goto) await page.goto(step.goto, { waitUntil: step.waitUntil || "load" })
    if (step.click) await page.locator(step.click).first().click()
    if (step.fill) await page.locator(step.fill).first().fill(String(step.value ?? ""))
    if (step.select) await page.locator(step.select).first().selectOption(step.value)
    if (step.press) await page.keyboard.press(step.press)
    if (step.waitFor) await page.waitForSelector(step.waitFor, { state: step.state || "visible", timeout: step.timeout || 10000 })
    if (step.wait) await page.waitForTimeout(step.wait)
  }
}

async function main() {
  const args = parseArgs(process.argv.slice(2))
  const playwright = loadPlaywright()
  const cfg = JSON.parse(await fs.readFile(args.config, "utf8"))
  const baseUrl = (args.baseUrl || process.env.BASE_URL || cfg.baseUrl || "").replace(/\/+$/, "")
  if (!baseUrl) throw new Error("baseUrl is required in config, --base-url, or BASE_URL")
  const rawPages = cfg.pages || cfg.paths || []
  if (!rawPages.length) throw new Error("config requires pages (or paths)")
  const pages = rawPages.map(p => (typeof p === "string" ? { path: p } : p))
  const viewports = cfg.viewports || DEFAULT_VIEWPORTS
  const schemes = cfg.schemes || cfg.colorSchemes || DEFAULT_SCHEMES
  const engines = args.engines || cfg.engines || ["chromium"]
  const outDir = args.out || cfg.out || cfg.outDir || "out/layout-lint"
  const shotDir = path.join(outDir, "shots")
  const ignores = compileIgnore(cfg.ignore || [])
  const designSource = await fs.readFile(DESIGN_PATH, "utf8")
  const waitUntil = cfg.waitUntil || "load"
  const settleMs = cfg.settleMs ?? 100

  await fs.mkdir(shotDir, { recursive: true })
  const allFindings = []
  const ignoredFindings = []

  for (const engineName of engines) {
    const engine = playwright[engineName]
    if (!engine) throw new Error(`unknown browser engine: ${engineName}`)
    const browser = await engine.launch()
    try {
      let storageState
      if (cfg.login) {
        const ctx = await browser.newContext()
        const page = await ctx.newPage()
        if (cfg.login.path) await page.goto(new URL(cfg.login.path, baseUrl + "/").href, { waitUntil })
        else if (cfg.login.url) await page.goto(cfg.login.url, { waitUntil })
        await runSteps(page, cfg.login.steps || [])
        if (cfg.login.waitFor) await page.waitForSelector(cfg.login.waitFor, { timeout: 15000 })
        storageState = await ctx.storageState()
        await ctx.close()
      }

      for (const scheme of schemes) {
        for (const viewport of viewports) {
          const ctx = await browser.newContext({ viewport, colorScheme: scheme, storageState })
          await ctx.addInitScript({ path: MARKUP_PATH })
          await ctx.addInitScript(() => {
            window.__clankerCsp = []
            document.addEventListener("securitypolicyviolation", e => {
              window.__clankerCsp.push(`${e.violatedDirective} blocked ${e.blockedURI || "inline"} (${e.sourceFile || "document"}:${e.lineNumber || 0})`)
            })
          })
          const page = await ctx.newPage()
          for (const entry of pages) {
            const label = entry.name || entry.path
            const url = new URL(entry.path, baseUrl + "/").href
            const runtime = []
            const onConsole = m => { if (m.type() === "error") runtime.push({ rule: "console-error", severity: "error", selector: "document", message: m.text() }) }
            const onPageError = e => runtime.push({ rule: "page-error", severity: "error", selector: "document", message: String(e) })
            const onResponse = r => { if (r.status() >= 400) runtime.push({ rule: "http-error", severity: "error", selector: "document", message: `${r.status()} ${r.url()}` }) }
            page.on("console", onConsole)
            page.on("pageerror", onPageError)
            page.on("response", onResponse)
            try {
              await page.goto(url, { waitUntil })
              if (entry.steps) await runSteps(page, entry.steps)
              if (settleMs > 0) await page.waitForTimeout(settleMs)
              await page.evaluate(designSource)
              const res = await page.evaluate(opts => {
                const markup = typeof window.clankerMarkupLint === "function" ? window.clankerMarkupLint(opts.markup || {}).findings : []
                const design = typeof window.clankerDesignLint === "function" ? window.clankerDesignLint(opts.design || {}).findings : []
                const csp = (window.__clankerCsp || []).map(message => ({ rule: "csp-violation", severity: "error", selector: "document", message }))
                return [...markup, ...design, ...csp]
              }, { markup: cfg.markupRules ? { rules: cfg.markupRules } : {}, design: cfg.designRules ? { rules: cfg.designRules } : {} })
              const shotName = `${slug(label)}-${engineName}-${viewport.width}x${viewport.height}-${scheme}.png`
              if (cfg.screenshots !== false) await page.screenshot({ path: path.join(shotDir, shotName), fullPage: cfg.fullPage !== false })
              for (const f of [...runtime, ...res]) {
                const rec = { engine: engineName, viewport: `${viewport.width}x${viewport.height}`, scheme, page: label, url, ...f }
                const ig = matchIgnore(ignores, rec)
                if (ig) ignoredFindings.push({ ...rec, ignoredReason: ig.reason })
                else allFindings.push(rec)
              }
            } finally {
              page.off("console", onConsole)
              page.off("pageerror", onPageError)
              page.off("response", onResponse)
            }
          }
          await ctx.close()
        }
      }
    } finally {
      await browser.close()
    }
  }

  const errors = allFindings.filter(f => f.severity === "error")
  const warnings = allFindings.filter(f => f.severity === "warn")
  const report = { baseUrl, checked: pages.length * viewports.length * schemes.length * engines.length, errors: errors.length, warnings: warnings.length, ignored: ignoredFindings.length, findings: allFindings, ignoredFindings }
  await fs.writeFile(path.join(outDir, "findings.json"), JSON.stringify(report, null, 2) + "\n")
  console.log(`layout-lint: ${report.checked} runs, ${errors.length} errors, ${warnings.length} warnings, ${ignoredFindings.length} ignored (${path.join(outDir, "findings.json")})`)
  for (const f of errors) console.error(`ERROR [${f.engine} ${f.viewport} ${f.scheme}] ${f.page} ${f.rule} ${f.selector}: ${f.message}`)
  if (errors.length > 0) process.exitCode = 1
}

main().catch(err => {
  console.error(err instanceof Error ? err.message : String(err))
  process.exitCode = 1
})
