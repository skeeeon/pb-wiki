import MarkdownIt from 'markdown-it'
import type Token from 'markdown-it/lib/token.mjs'
import anchor from 'markdown-it-anchor'
import taskLists from 'markdown-it-task-lists'
import container from 'markdown-it-container'
import sub from 'markdown-it-sub'
import sup from 'markdown-it-sup'
import mark from 'markdown-it-mark'
import implicitFigures from 'markdown-it-implicit-figures'

import { applyYoutubePlugin } from './markdown-youtube'
import { applyFrontmatterPlugin } from './markdown-frontmatter'
import { applyMermaidPlugin } from './markdown-mermaid'

export interface Heading {
  level: number
  text: string
  slug: string
}

export interface RenderedDoc {
  html: string
  headings: Heading[]
  showToc: boolean
}

// Slug: lowercase, strip punctuation except '_' and '-', collapse whitespace
// to '-'. Matches what the TOC links to and what markdown-it-anchor stamps
// on each heading_open token. Keeping '_' matches GitHub and MkDocs, so
// imported #anchor links keep working.
// Keep in step with slugify in internal/importer/anchors.go, which the
// importer uses to report #anchor links that match no heading.
export function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .trim()
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
}

// anchorId maps a link's #fragment to the id the wiki gave the heading.
// GitHub keeps a double hyphen where a heading had " & " or " / "
// (#door-monitoring--alarms); slugify collapses it, as MkDocs does, so a wiki
// id never holds one. Collapsing a fragment therefore loses nothing, and a
// link written for GitHub reaches the same heading here. Keep in step with
// anchorID in internal/importer/anchors.go.
export function anchorId(fragment: string): string {
  return fragment.replace(/-+/g, '-')
}

// html: false — never trust raw HTML in user-supplied markdown.
// linkify   — auto-link bare URLs.
// breaks    — single newlines don't become <br>; require blank lines.
const md = new MarkdownIt({ html: false, linkify: true, breaks: false })

// Each heading gets an `id`, so the TOC and #fragment URLs work, and its
// text becomes a link to itself, so a reader can copy a link to a section.
// The link is the heading text, not an added # symbol, so the heading does
// not move. MarkdownView styles it like plain heading text.
md.use(anchor, { slugify, permalink: anchor.permalink.headerLink() })

// markdown-it-implicit-figures parses a figure caption without passing an env,
// and markdown-it-anchor (10 and later) stores its used slugs there. Without
// this rule, a page with a captioned image does not render.
md.core.ruler.before('normalize', 'ensure_env', (state) => {
  state.env ??= {}
})

md.use(taskLists, { enabled: true, label: true })

// External links open in a new tab with safe rel attributes. "External" =
// any http(s):// URL — relative links and #fragments stay in-app so router
// navigation isn't broken.
const defaultLinkOpen = md.renderer.rules.link_open ?? ((tokens, idx, opts, _env, self) =>
  self.renderToken(tokens, idx, opts))
md.renderer.rules.link_open = (tokens, idx, opts, env, self) => {
  const href = tokens[idx].attrGet('href') ?? ''
  if (/^https?:\/\//i.test(href)) {
    tokens[idx].attrSet('target', '_blank')
    tokens[idx].attrSet('rel', 'noopener noreferrer')
  } else if (href.includes('#')) {
    // An in-wiki link: point its fragment at the wiki's heading id.
    const i = href.indexOf('#')
    tokens[idx].attrSet('href', href.slice(0, i + 1) + anchorId(href.slice(i + 1)))
  }
  return defaultLinkOpen(tokens, idx, opts, env, self)
}

// Installs our ::: note / tip / warning / danger ::: callout containers.
// Text after the type is the title, rendered as inline markdown
// (`::: warning Back up `prod` first`); without it the title is the type name.
// Exported so the editor preview (md-editor-v3) can use the same syntax via
// its `markdownItConfig` hook — it ships its own !!! admonition, heading
// IDs, and task lists, but not our :::-style callouts.
export function applyCalloutContainers(md: MarkdownIt) {
  for (const name of ['note', 'tip', 'warning', 'danger'] as const) {
    md.use(container, name, {
      render(tokens: Token[], idx: number) {
        if (tokens[idx].nesting === 1) {
          const title = tokens[idx].info.trim().slice(name.length).trim() || name
          return `<div class="callout callout-${name}"><div class="callout-title">${md.renderInline(title)}</div>\n`
        }
        return `</div>\n`
      },
    })
  }
}

// Inline formatting and figure captions used by both the view renderer and
// the editor preview. Keeping them in one function ensures the two stay in
// lockstep — adding a plugin here picks it up in both places.
// - sub: `~text~` → <sub>
// - sup: `^text^` → <sup>
// - mark: `==text==` → <mark>
// - implicit-figures: a standalone `![alt](url "caption")` becomes
//   <figure><img><figcaption>caption</figcaption></figure>. `figcaption: 'title'`
//   sources the caption from the title attribute (third arg), leaving the
//   alt text on the <img> for screen readers. (`true`/`'alt'` would instead
//   use alt as the caption and wipe it from the img — not what we want.)
export function applyMarkdownExtras(md: MarkdownIt) {
  md.use(sub)
  md.use(sup)
  md.use(mark)
  md.use(implicitFigures, { figcaption: 'title' })
}

applyCalloutContainers(md)
applyYoutubePlugin(md)
applyMarkdownExtras(md)
applyFrontmatterPlugin(md)
applyMermaidPlugin(md)

// Re-export so the editor preview (md-editor-v3) can wire the same syntax.
// Note: mermaid is intentionally NOT re-exported — md-editor-v3 ships its own
// mermaid integration for the preview pane (see markdown-mermaid.ts).
export { applyYoutubePlugin, applyFrontmatterPlugin }

// `<!-- toc: false -->` or `<!-- no-toc -->` at the top of a doc suppresses
// the auto-sidebar TOC. Stripped before rendering so it doesn't appear as text.
const TOC_OFF_RE = /^\s*<!--\s*(?:toc:\s*false|no-toc)\s*-->\s*\r?\n?/i

function parseDirectives(src: string): { src: string; showToc: boolean } {
  if (TOC_OFF_RE.test(src)) {
    return { src: src.replace(TOC_OFF_RE, ''), showToc: false }
  }
  return { src, showToc: true }
}

function collectHeadings(tokens: ReturnType<typeof md.parse>): Heading[] {
  const headings: Heading[] = []
  for (let i = 0; i < tokens.length; i++) {
    const t = tokens[i]
    if (t.type !== 'heading_open') continue
    const level = Number(t.tag.slice(1))
    // The heading's text pieces, not inline.content: the headerLink
    // permalink wraps the heading in a link and leaves content empty.
    const text = (tokens[i + 1]?.children ?? [])
      .filter((c) => c.type === 'text' || c.type === 'code_inline')
      .map((c) => c.content)
      .join('')
    const slug = t.attrGet('id') ?? slugify(text)
    headings.push({ level, text, slug })
  }
  return headings
}

export function renderDoc(src: string): RenderedDoc {
  const { src: cleaned, showToc } = parseDirectives(src ?? '')
  const env = {}
  const tokens = md.parse(cleaned, env)
  const headings = collectHeadings(tokens)
  const html = md.renderer.render(tokens, md.options, env)
  return { html, headings, showToc }
}
