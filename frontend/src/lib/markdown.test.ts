// Renders markdown with the real renderer. Type checks and the build pass when
// a markdown-it plugin update breaks rendering, so this is what catches it.
// Assertions are explicit, not one HTML snapshot, so that a failure names the
// feature that broke. Diagrams need a browser; only their placeholder is here.
import { describe, expect, it, test } from 'vitest'

import reference from '../../../examples/markdown-reference.md?raw'
import { renderDoc, slugify } from './markdown'

const html = (src: string) => renderDoc(src).html.trim()
const ids = (rendered: string) =>
  [...rendered.matchAll(/<h[1-6] id="([^"]*)"/g)].map((m) => m[1])

describe('images', () => {
  const figure = '<figure><img src="i.png" alt="Alt"><figcaption>Cap</figcaption></figure>'

  it('puts a caption under an image with a title', () => {
    expect(html('![Alt](i.png "Cap")')).toBe(figure)
  })

  it('renders a captioned image on a page with headings', () => {
    const out = html('# One\n\n![Alt](i.png "Cap")\n\n# Two')
    expect(out).toContain(figure)
    expect(ids(out)).toEqual(['one', 'two'])
  })

  it('formats markdown in a caption', () => {
    expect(html('![Alt](i.png "See `x` *now*")')).toContain(
      '<figcaption>See <code>x</code> <em>now</em></figcaption>',
    )
  })

  it('makes a figure without a caption when there is no title', () => {
    expect(html('![Alt](i.png)')).toBe('<figure><img src="i.png" alt="Alt"></figure>')
  })

  it('leaves an image inside a sentence inline', () => {
    expect(html('See ![Alt](i.png) here')).toBe('<p>See <img src="i.png" alt="Alt"> here</p>')
  })
})

describe('headings', () => {
  const src = '# Setup\n\n## Setup\n\n## `code` & *more*\n\nUnderlined\n---'

  it('gives every heading a unique id', () => {
    expect(ids(html(src))).toEqual(['setup', 'setup-1', 'code-more', 'underlined'])
  })

  it('returns the headings for the table of contents, with the same ids', () => {
    const doc = renderDoc(src)
    expect(doc.headings).toEqual([
      { level: 1, text: 'Setup', slug: 'setup' },
      { level: 2, text: 'Setup', slug: 'setup-1' },
      { level: 2, text: 'code & more', slug: 'code-more' },
      { level: 2, text: 'Underlined', slug: 'underlined' },
    ])
    expect(doc.headings.map((h) => h.slug)).toEqual(ids(doc.html))
  })

  it('links the heading text to itself', () => {
    expect(html('# Setup')).toContain('<a class="header-anchor" href="#setup">Setup</a>')
  })

  it('does not carry used ids over to the next page', () => {
    expect(renderDoc(src)).toEqual(renderDoc(src))
  })
})

// The cases of TestSlugify in internal/importer/anchors_test.go. The two
// slugify functions must agree, so add a case to both.
test.each([
  ['Hello World', 'hello-world'],
  ['server_url', 'server_url'],
  ["What's new? (v2.0)", 'whats-new-v20'],
  ['a -- b', 'a-b'],
  ['a - - b', 'a-b'],
  ['  Trim me  ', 'trim-me'],
  ['Café Ünïcode 日本語', 'café-ünïcode-日本語'],
  ['tab\tand\u00a0nbsp', 'tab-and-nbsp'],
  [
    '2.1 `server_url` and `websocket_urls` are different addresses',
    '21-server_url-and-websocket_urls-are-different-addresses',
  ],
])('slugify(%j) is %j', (text, slug) => {
  expect(slugify(text)).toBe(slug)
})

describe('links', () => {
  it('opens external links in a new tab', () => {
    expect(html('[x](https://example.com/a)')).toBe(
      '<p><a href="https://example.com/a" target="_blank" rel="noopener noreferrer">x</a></p>',
    )
  })

  it('keeps wiki links in the app', () => {
    expect(html('[x](/doc/guide)')).toBe('<p><a href="/doc/guide">x</a></p>')
  })

  it('points a fragment written for GitHub at the heading id', () => {
    const out = html('## Doors & alarms\n\n[a](#doors--alarms) [b](/doc/ops#doors--alarms)')
    expect(ids(out)).toEqual(['doors-alarms'])
    expect(out).toContain('<a href="#doors-alarms">a</a>')
    expect(out).toContain('<a href="/doc/ops#doors-alarms">b</a>')
  })

  it.each([
    ['https://example.com/a', 'https://example.com/a'],
    ['www.example.com', 'http://www.example.com'],
  ])('links the bare address %s', (text, href) => {
    expect(html(`See ${text} now`)).toContain(`<a href="${href}" target="_blank"`)
  })
})

describe('untrusted input', () => {
  it('shows raw HTML as text', () => {
    const out = html('<script>alert(1)</script>\n\nA <img src=x onerror=alert(1)> b')
    expect(out).toContain('&lt;script&gt;alert(1)&lt;/script&gt;')
    expect(out).toContain('&lt;img src=x onerror=alert(1)&gt;')
    expect(out).not.toMatch(/<(script|img)/)
  })

  it.each(['javascript:alert(1)', 'JavaScript:alert(1)', 'data:text/html,x', 'vbscript:x'])(
    'does not link %s',
    (url) => {
      expect(html(`[x](${url})`)).not.toContain('<a')
    },
  )

  it('escapes HTML in a caption and a callout title', () => {
    expect(html('![Alt](i.png "<b>x</b>")')).toContain('<figcaption>&lt;b&gt;x&lt;/b&gt;')
    expect(html('::: note <b>x</b>\ny\n:::')).toContain('&lt;b&gt;x&lt;/b&gt;</div>')
  })
})

describe('wiki syntax', () => {
  it.each(['note', 'tip', 'warning', 'danger'])('renders a %s callout', (name) => {
    const out = html(`::: ${name}\nBody\n:::`)
    expect(out).toContain(`<div class="callout callout-${name}">`)
    expect(out).toContain(`<div class="callout-title">${name}</div>`)
    expect(out).toContain('<p>Body</p>')
  })

  it('formats markdown in a callout title', () => {
    expect(html('::: warning Back up `prod` *first*\nBody\n:::')).toContain(
      '<div class="callout-title">Back up <code>prod</code> <em>first</em></div>',
    )
  })

  it('renders task lists with checkboxes', () => {
    const boxes = html('- [ ] todo\n- [x] done').match(/<input[^>]*>/g) ?? []
    expect(boxes).toHaveLength(2)
    expect(boxes.every((b) => b.includes('type="checkbox"'))).toBe(true)
    expect(boxes.map((b) => b.includes('checked='))).toEqual([false, true])
  })

  it('renders subscript, superscript and highlights', () => {
    expect(html('H~2~O x^2^ ==hot==')).toBe(
      '<p>H<sub>2</sub>O x<sup>2</sup> <mark>hot</mark></p>',
    )
  })

  it('embeds a YouTube address on its own line', () => {
    expect(html('Text\nhttps://youtu.be/dQw4w9WgXcQ?t=1m5s')).toMatch(
      /^<p>Text<\/p>\n<div class="youtube-embed"><iframe src="https:\/\/www\.youtube-nocookie\.com\/embed\/dQw4w9WgXcQ\?start=65"/,
    )
    expect(html('See https://youtu.be/dQw4w9WgXcQ now')).not.toContain('<iframe')
  })

  it('shows frontmatter as a table, and only at the top', () => {
    expect(html('---\ntitle: "A <b>"\n---\nBody')).toBe(
      '<table class="frontmatter"><tbody><tr><th>title</th><td>A &lt;b&gt;</td></tr></tbody></table>\n<p>Body</p>',
    )
    expect(html('Body\n\n---\ntitle: A\n---')).not.toContain('frontmatter')
  })

  it.each(['<!-- toc: false -->', '<!-- no-toc -->'])('hides the contents for %s', (directive) => {
    const doc = renderDoc(`${directive}\n# A`)
    expect(doc.showToc).toBe(false)
    expect(doc.html).not.toContain('toc')
    expect(renderDoc('# A').showToc).toBe(true)
  })

  it('leaves a placeholder for a diagram, with its source', () => {
    const src = 'flowchart LR\n  A[&quot;x &amp; y&quot;] --&gt; B\n'
    expect(html('```mermaid\nflowchart LR\n  A["x & y"] --> B\n```')).toBe(
      `<pre class="mermaid" data-mermaid-src="${src}">${src}</pre>`,
    )
  })

  it('leaves other code blocks alone', () => {
    expect(html('```js\nconst a = "<b>"\n```')).toBe(
      '<pre><code class="language-js">const a = &quot;&lt;b&gt;&quot;\n</code></pre>',
    )
  })
})

// The page that shows authors every feature (examples/markdown-reference.md).
it('renders the markdown reference', () => {
  const doc = renderDoc(reference)
  expect(doc.headings.length).toBeGreaterThan(10)
  expect(new Set(doc.headings.map((h) => h.slug)).size).toBe(doc.headings.length)
  for (const part of ['<figcaption>', 'callout-danger', 'youtube-embed', 'class="mermaid"']) {
    expect(doc.html).toContain(part)
  }
})
