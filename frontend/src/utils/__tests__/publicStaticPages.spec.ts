import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { JSDOM } from 'jsdom'
import { describe, expect, it } from 'vitest'

function readPublicPage(relativePath: string): string {
  return readFileSync(resolve(process.cwd(), '..', relativePath), 'utf8')
}

describe.each([
  ['public landing page', 'deploy/public-landing/index.html'],
  ['public help page', 'deploy/public-help/index.html']
])('%s', (_name, relativePath) => {
  const html = readPublicPage(relativePath)
  const document = new JSDOM(html).window.document

  it('contains no executable or credential collection surface', () => {
    expect(document.querySelector('script, form, input, textarea, iframe')).toBeNull()
    expect(html).not.toMatch(/\son[a-z]+\s*=/i)
    expect(html).not.toMatch(/javascript:|data:text|\beval\s*\(|\bfetch\s*\(/i)
  })

  it('does not reference an external origin', () => {
    const resourceURLs = Array.from(document.querySelectorAll<HTMLElement>('[href], [src]'))
      .map((element) => element.getAttribute('href') || element.getAttribute('src'))
      .filter((value): value is string => value !== null)

    for (const value of resourceURLs) {
      const url = new URL(value, 'https://52token.org')
      expect(url.hostname === '52token.org' || url.hostname.endsWith('.52token.org')).toBe(true)
    }
  })

  it('does not reference retired services', () => {
    expect(html).not.toMatch(/gpt-codex\.top|video\.52token\.org|key\.52token\.org/)
    expect(document.body.textContent || '').not.toMatch(/积分|签到|额度卡|提链/)
    expect(document.querySelectorAll('a[href*="/points"], a[href*="/checkin"]')).toHaveLength(0)
  })

  it('uses calc for subtraction inside CSS math functions', () => {
    expect(html).not.toMatch(/\b(?:min|max|clamp)\(\s*100%\s*-/i)
  })
})

describe('public landing page entry contract', () => {
  const html = readPublicPage('deploy/public-landing/index.html')
  const document = new JSDOM(html).window.document

  it('provides the same-origin documentation and account entry points', () => {
    const hrefs = new Set(
      Array.from(document.querySelectorAll<HTMLAnchorElement>('a[href]')).map((link) =>
        link.getAttribute('href'),
      ),
    )

    for (const entryPoint of ['/help/', '/login', '/register']) {
      expect(hrefs).toContain(entryPoint)
    }
  })

  it('keeps section navigation available without JavaScript on mobile', () => {
    const mobileNav = document.querySelector('details.mobile-nav')
    expect(mobileNav).not.toBeNull()
    const hrefs = Array.from(mobileNav?.querySelectorAll<HTMLAnchorElement>('a[href]') || []).map(
      (link) => link.getAttribute('href'),
    )
    expect(hrefs).toEqual(['#overview', '#reliability', '#guide', '#faq'])
  })

  it('keeps the public copy neutral and non-provider-specific', () => {
    const copy = document.body.textContent?.toLowerCase() || ''
    for (const term of ['openai', 'claude', 'anthropic', 'fastaitoken', '中转']) {
      expect(copy).not.toContain(term)
    }
  })

  it('keeps search indexing disabled and uses only the same-origin uploaded logo', () => {
    const robots = document.querySelector<HTMLMetaElement>('meta[name="robots"]')
    expect(robots?.content).toBe('noindex, nofollow, noarchive')
    expect(document.querySelector('link[rel="stylesheet"], video, audio')).toBeNull()

    const images = Array.from(document.querySelectorAll<HTMLImageElement>('img'))
    expect(images).toHaveLength(2)
    expect(images.every((image) => image.getAttribute('src') === '/api/v1/settings/logo')).toBe(
      true,
    )
  })

  it('ships the split hero and its transparent vector visual inside the exact-root HTML', () => {
    expect(document.querySelector('.hero-layout .hero-copy-block')).not.toBeNull()
    expect(document.querySelector('.hero-layout .hero-visual[role="img"]')).not.toBeNull()
    expect(document.querySelector('.hero-layout .home-data-visual-svg')).not.toBeNull()
    expect(html).not.toContain('data:image/webp;base64,')
  })

  it('does not reintroduce decorative hero pseudo-element borders', () => {
    expect(html).not.toContain('.hero::before')
    expect(html).not.toContain('.hero::after')
  })
})

describe('public help center entry contract', () => {
  const html = readPublicPage('deploy/public-help/index.html')
  const document = new JSDOM(html).window.document

  it('preserves the beginner, workbench and technical help journeys', () => {
    for (const id of [
      'start',
      'security',
      'endpoints',
      'clients',
      'text-api',
      'image-api',
      'video-api',
      'errors',
      'statement',
    ]) {
      expect(document.getElementById(id)).not.toBeNull()
    }

    const hrefs = new Set(
      Array.from(document.querySelectorAll<HTMLAnchorElement>('a[href]')).map((link) =>
        link.getAttribute('href'),
      ),
    )
    for (const entryPoint of [
      '/login',
      '#start',
      '#image-api',
      '#clients',
      'https://image.52token.org/',
    ]) {
      expect(hrefs).toContain(entryPoint)
    }
  })

  it('keeps every table-of-contents anchor unique and resolvable', () => {
    const ids = Array.from(document.querySelectorAll<HTMLElement>('[id]')).map(
      (element) => element.id,
    )
    expect(new Set(ids).size).toBe(ids.length)

    for (const link of document.querySelectorAll<HTMLAnchorElement>('.sidebar a[href^="#"]')) {
      expect(document.querySelector(link.hash)).not.toBeNull()
    }
  })

  it('documents official image and video routes without promising private behavior', () => {
    const image = document.querySelector('#image-api')?.textContent || ''
    const video = document.querySelector('#video-api')?.textContent || ''
    for (const endpoint of ['/v1/images/generations', '/v1/images/edits']) {
      expect(image).toContain(endpoint)
    }
    for (const endpoint of [
      '/v1/videos',
      '/v1/videos/{id}/content',
      '/api/v3/contents/generations/tasks',
    ]) {
      expect(video).toContain(endpoint)
    }
    expect(html).not.toMatch(/video\.52token\.org|Idempotency-Key|\/v1\/image-content/)
  })

  it('preserves the existing blue theme and same-origin uploaded brand logo', () => {
    expect(html).toContain('--accent: #2563eb')
    expect(html).toContain('--page: #f5f8fc')
    expect(document.querySelector('.document-head .document-copy')).not.toBeNull()
    expect(document.querySelector('.document-route')).not.toBeNull()
    expect(document.querySelector('img.brand-logo')?.getAttribute('src')).toBe(
      '/api/v1/settings/logo',
    )
  })

  it('does not reintroduce removed product pages, links or sales copy', () => {
    for (const id of ['points', 'checkin', 'link-cards', 'card-users', 'distribution']) {
      expect(document.getElementById(id)).toBeNull()
    }
    expect(html).not.toMatch(/积分|签到|提链|额度卡|分销|发货|key\.52token\.org|CARD_KEY/)
    const hrefs = Array.from(document.querySelectorAll<HTMLAnchorElement>('a[href]')).map(
      (link) => link.getAttribute('href') || '',
    )
    expect(
      hrefs.some((href) => /(?:^|[\/#])(?:points|checkin|link-cards|quota-card|card)(?:$|[/?#])/.test(href)),
    ).toBe(false)
  })
})

describe('public static page Nginx security contract', () => {
  const rootLocations = readPublicPage('deploy/nginx/52token-public-root.inc.example')
  const securityHeaders = readPublicPage(
    'deploy/nginx/52token-static-security-headers.inc.example',
  )

  it('applies the static security headers to both exact root locations', () => {
    expect(rootLocations).toMatch(/location = \/\s*{/)
    expect(rootLocations).toMatch(/location = \/index\.html\s*{/)
    expect(rootLocations.match(/52token-static-security-headers\.inc/g)).toHaveLength(2)
  })

  it.each([
    "script-src 'none'",
    "connect-src 'none'",
    "object-src 'none'",
    "frame-src 'none'",
    "frame-ancestors 'none'",
  ])('retains the restrictive %s directive', (directive) => {
    expect(securityHeaders).toContain(directive)
  })
})

describe('workbench Nginx template', () => {
  const config = readPublicPage('deploy/nginx/image.52token.org.conf.example')
  const locations = Array.from(config.matchAll(/location ~ (\S+) \{/g), (match) => match[1])
  const allow = new RegExp(locations[0])
  const reject = new RegExp(locations[1])

  it('keeps only the workbench image and models routes on the Sub2API origin', () => {
    for (const path of ['/v1/images/generations', '/v1/images/edits', '/v1/models']) {
      expect(allow.test(path)).toBe(true)
    }
    for (const path of [
      '/v1/images/generations/async',
      '/v1/images/tasks/example',
      '/v1/videos',
      '/v1/image-content/example',
      '/api/v3/contents/generations/tasks',
      '/api/v1/settings/public',
    ]) {
      expect(allow.test(path)).toBe(false)
      expect(reject.test(path)).toBe(true)
    }
    expect(config.match(/proxy_pass http:\/\/127\.0\.0\.1:8080;/g)).toHaveLength(1)
    expect(config).toContain('proxy_pass http://127.0.0.1:15731;')
  })
})
