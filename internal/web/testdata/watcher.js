// What the tests of the page know about a page: where its buttons are, when it's still, and the rules of its design.
window.watcher = (() => {
  const apart = 8
  const halfStep = 4
  const textSizes = ['13px/16px', '15px/20px', '15px/24px', '17px/24px', '17px/28px', '22px/28px', '28px/32px', '48px/48px']
  const textContrast = 4.5
  const signContrast = 3
  const stillFrames = 4
  const sides = ['Top', 'Right', 'Bottom', 'Left']
  const asks = '.sheet, .asking .page'
  const controls = 'button, label:has(input), [role=option], textarea, input:not([type=checkbox], [type=radio])'
  const floating = '.sheet, .bar, .dock, .notes, .swiped'
  const spaces = ['rowGap', 'columnGap', 'marginTop', 'marginBottom', ...sides.map(side => `padding${side}`)]

  const boxOf = element => element.getBoundingClientRect()
  const shown = element => {
    const box = boxOf(element)
    return box.width > 1 && box.height > 1 && getComputedStyle(element).visibility !== 'hidden' && !element.closest('[inert]')
  }
  const all = selector => [...document.querySelectorAll(selector)].filter(shown)
  const front = () => all('.sheet').at(-1) ?? document.querySelector('.app') ?? document.body

  const frame = () => new Promise(requestAnimationFrame)

  let awaited = 0
  const { fetch } = window
  window.fetch = async (path, options) => {
    if (path.startsWith('/api/events')) return fetch(path, options)
    awaited++
    try {
      const answer = await fetch(path, options)
      const said = await answer.clone().text()
      if (!answer.ok) console.error(`Refused ${path} ${options.body}: ${said}`)
      return answer
    } finally {
      awaited--
    }
  }

  const ends = ({ effect, playState, timeline }) =>
    playState === 'running' && timeline === document.timeline && effect.getTiming().iterations !== Infinity

  /** Waits until every answer is there and nothing moves or fades any more. */
  async function still() {
    for (let before = '', same = 0; same < stillFrames; ) {
      await frame()
      const running = document.getAnimations().filter(ends).length
      const moved = [...document.querySelectorAll('[style]')].map(({ style }) => style.cssText)
      const scrolled = [...document.querySelectorAll('.scroll')].map(({ scrollTop }) => scrollTop)
      const now = [running, document.querySelectorAll('*').length, ...moved, ...scrolled].join()
      same = now === before && !running && !awaited ? same + 1 : 0
      before = now
    }
  }

  /** Waits until the user can read the text in this place. */
  async function reads(text, place) {
    const seen = () => document.querySelector(place)?.innerText.replace(/\s+/g, ' ') ?? ''
    while (!seen().includes(text)) await frame()
    await still()
  }

  const nameOf = element =>
    (element.getAttribute('aria-label') ?? element.labels?.[0]?.textContent ?? element.textContent).trim()

  /** Where to press a button, or why that isn't possible. */
  async function find(name) {
    const buttons = [...front().querySelectorAll('button, label, a, [role=option]')].filter(shown)
    const button = buttons.find(one => nameOf(one) === name) ?? buttons.find(one => nameOf(one).startsWith(name))
    if (!button) return { problem: `no button ${name}, only ${buttons.map(nameOf).join(' | ')}` }
    button.scrollIntoView({ block: 'center' })
    await frame()
    const box = boxOf(button)
    const at = { x: box.left + box.width / 2, y: box.top + box.height / 2 }
    const hit = document.elementFromPoint(at.x, at.y)
    return button.contains(hit) ? at : { problem: `${name} lies under ${hit?.className || hit?.textContent}` }
  }

  let pointer = { x: 0, y: 0 }
  addEventListener('mousemove', ({ clientX: x, clientY: y }) => (pointer = { x, y }), true)

  /** Says where the highlight lies when that isn't the row under the pointer. */
  function astray() {
    const row = boxOf(document.elementFromPoint(pointer.x, pointer.y).closest('button, label, a, [role=option]'))
    const glides = all('.glide[data-on]').map(boxOf)
    const lies = glides.some(({ top, bottom }) => Math.abs(top - row.top) <= 1 && Math.abs(bottom - row.bottom) <= 1)
    const places = glides.map(({ top, bottom }) => `${top} to ${bottom}`).join(', ')
    return lies ? '' : `the highlight lies at ${places || 'no place'}, and the row at ${row.top} to ${row.bottom}`
  }

  /** Where the first line of a button's text is, as left, top, width and height. */
  async function words(name) {
    const { problem, x, y } = await find(name)
    if (problem) return { problem }
    const button = document.elementFromPoint(x, y).closest('button, label, a, [role=option]')
    const texts = [button, ...button.querySelectorAll('*')].filter(one => ownTexts(one).length > 0 && !one.closest('.hidden'))
    const [[left, top, right, bottom]] = linesOf(texts[0])
    return { left, top, width: right - left, height: bottom - top }
  }

  /** Whether the keyboard has reached this button. */
  const reached = name => nameOf(document.activeElement).startsWith(name)

  function colour(text) {
    const numbers = text.match(/[\d.]+/g)?.map(Number) ?? [0, 0, 0, 0]
    const [red, green, blue, alpha = 1] = numbers
    return text.startsWith('color(srgb') ? [red * 255, green * 255, blue * 255, alpha] : [red, green, blue, alpha]
  }
  const over = (top, below) => below.map((value, i) => top[i] * top[3] + value * (1 - top[3]))

  function behind(element) {
    const layers = []
    for (let at = element; at; at = at.parentElement) {
      layers.push(colour(getComputedStyle(at).backgroundColor))
      if (layers.at(-1)[3] >= 0.99) break
    }
    return layers.reverse().reduce((below, layer) => over(layer, below), [255, 255, 255])
  }

  function contrast(front, back) {
    const [dark, light] = [front, back]
      .map(rgb => {
        const [red, green, blue] = rgb.map(value => {
          const part = value / 255
          return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4
        })
        return 0.2126 * red + 0.7152 * green + 0.0722 * blue
      })
      .sort((a, b) => a - b)
    return (light + 0.05) / (dark + 0.05)
  }

  const ownTexts = element =>
    [...element.childNodes].filter(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim())

  /** Where the text of an element can be seen, as left, top, right and bottom of each line. */
  function linesOf(element) {
    const edges = ({ left, top, right, bottom }) => [left, top, right, bottom]
    let lines = ownTexts(element).flatMap(node => {
      const range = document.createRange()
      range.selectNodeContents(node)
      return [...range.getClientRects()].map(edges)
    })
    for (let at = element; at && !at.matches('.scroll'); at = at.parentElement) {
      if (getComputedStyle(at).overflow === 'visible') continue
      const limits = edges(boxOf(at))
      lines = lines.map(line => line.map((edge, i) => (i < 2 ? Math.max : Math.min)(edge, limits[i])))
    }
    return lines
  }

  const meet = (one, other) =>
    Math.min(one[2], other[2]) - Math.max(one[0], other[0]) > halfStep &&
    Math.min(one[3], other[3]) - Math.max(one[1], other[1]) > halfStep

  function* crossed(elements) {
    const scrolled = all('.scroll').some(({ scrollTop }) => scrollTop > 0)
    const floats = ['.dock', '.notes', ...(scrolled ? ['.bar'] : [])].join()
    const texts = elements
      .filter(element => !element.closest(floats) && colour(getComputedStyle(element).color)[3] > 0)
      .map(element => [element, linesOf(element)])
      .filter(([, lines]) => lines.length > 0)
    for (const [nth, [element, lines]] of texts.entries()) {
      const under = texts.slice(nth + 1).find(([, others]) => lines.some(line => others.some(other => meet(line, other))))
      if (under) yield `“${element.textContent.slice(0, 32)}” lies on “${under[0].textContent.slice(0, 32)}”`
    }
  }

  /** The part of an element that its scrolling parents leave in view, as left, top, right and bottom. */
  function viewOf(element) {
    let { left, top, right, bottom } = boxOf(element)
    for (let at = element.parentElement; at; at = at.parentElement) {
      if (getComputedStyle(at).overflowY === 'visible') continue
      const limits = boxOf(at)
      left = Math.max(left, limits.left)
      top = Math.max(top, limits.top)
      right = Math.min(right, limits.right)
      bottom = Math.min(bottom, limits.bottom)
    }
    return [left, top, right, bottom]
  }

  /** A control, or anything else with a shape of its own, such as a card. */
  function isItem(element) {
    if (element.matches(controls)) return !element.matches('.cite')
    const style = getComputedStyle(element)
    const filled = colour(style.backgroundColor)[3] > 0 || element.matches('.glass')
    const shaped = filled && parseFloat(style.borderRadius) > 0 && style.display !== 'inline'
    return shaped && boxOf(element).height >= 24 && !element.closest(`${controls}, .glide`)
  }

  /** What floats or is scrolled may come near to anything else. */
  function layerOf(element) {
    let at = element.parentElement
    while (at && !at.matches(floating) && !at.scrollTop) at = at.parentElement
    return at
  }

  const within = (one, other) => one.every((edge, i) => (i < 2 ? edge >= other[i] - 1 : edge <= other[i] + 1))

  /** Items that touch look like one, above all when both are filled. A text keeps away from them, too. */
  function* crowded(elements) {
    const items = elements
      .map(element => ({ element, item: isItem(element) }))
      .filter(({ element, item }) => item || (ownTexts(element).length > 0 && !element.closest(controls)))
      .map(one => ({ ...one, layer: layerOf(one.element), box: viewOf(one.element) }))
      .filter(({ box: [left, top, right, bottom] }) => right - left > 1 && bottom - top > 1)
    for (const [nth, { element, item, layer, box }] of items.entries()) {
      for (const next of items.slice(nth + 1)) {
        if (next.layer !== layer || !(item || next.item) || within(box, next.box) || within(next.box, box)) continue
        const gaps = [0, 1].map(i => Math.max(box[i], next.box[i]) - Math.min(box[i + 2], next.box[i + 2]))
        if (Math.min(...gaps) > -1 || Math.max(...gaps) >= apart - 0.5) continue
        const names = [element, next.element].map(one => `${one.localName}.${[...one.classList].join('.')} “${nameOf(one).slice(0, 24)}”`)
        yield `${Math.max(...gaps).toFixed(1)} px between ${names.join(' and ')}`
      }
    }
  }

  const scrolls = element =>
    /auto|scroll/.test(getComputedStyle(element).overflowY) && element.scrollHeight > element.clientHeight + 1

  /** A question shows its buttons without scrolling, has one scrollbar at most, and keeps everything inside. */
  function* badlyHeld(box) {
    const { top, bottom, left, right } = boxOf(box)
    if (top < 0 || bottom > innerHeight + 1) yield 'leaves the window'
    const inside = [...box.querySelectorAll('*')].filter(shown)
    const scrollers = inside.filter(scrolls)
    if (scrollers.length > 1) yield `${scrollers.length} scrollbars`
    for (const ends of box.querySelectorAll('.ends')) {
      if (boxOf(ends).bottom > bottom + 1 || scrollers.some(one => one.contains(ends))) yield 'the buttons leave the view'
    }
    const out = inside.find(one => boxOf(one).left < left - 1 || boxOf(one).right > right + 1)
    if (out) yield `“${nameOf(out).slice(0, 32)}” sticks out`
    const [title, question] = ['header h3', '.about label'].map(part => box.querySelector(part)).map(one => one && boxOf(one).left)
    if (title && question && Math.abs(title - question) > 1) yield 'the title doesn’t stand above its question'
  }

  function* broken(element, smallest) {
    const style = getComputedStyle(element)
    for (const space of spaces) {
      const size = Math.abs(parseFloat(style[space]))
      if (size % apart && size !== halfStep) yield `${space} ${style[space]}`
    }
    if (ownTexts(element).length > 0) {
      const size = `${style.fontSize}/${style.lineHeight}`
      if (!textSizes.includes(size)) yield `text size ${size}`
      if (element.scrollWidth > element.clientWidth + 1 && style.display !== 'inline' && style.textOverflow !== 'ellipsis') {
        yield 'text is cut off'
      }
      // What is behind glass changes, and a photo of the page is needed to measure it.
      if (!element.closest('.glass, :disabled')) {
        const marked = element.matches('mark[data-on]')
        const back = marked ? colour(getComputedStyle(element).backgroundImage.match(/rgb\([^)]*\)/)[0]) : behind(element)
        const ratio = contrast(over(colour(style.color), back), back)
        if (ratio < textContrast) yield `contrast ${ratio.toFixed(1)}`
      }
    }
    if (element.matches('.mark') && !element.closest('.glass')) {
      const ratio = contrast(colour(style.stroke), behind(element))
      if (ratio < signContrast) yield `contrast ${ratio.toFixed(1)}`
    }
    if (element.matches(controls) && !element.matches('.cite')) {
      const { width, height } = boxOf(element)
      if (width < smallest || height < smallest) yield `target ${Math.round(width)} × ${Math.round(height)}`
      if (!nameOf(element)) yield 'no name'
    }
    if (element.matches('.tick, .round')) {
      const [outer, inner] = [element, element.querySelector('.icon') ?? element].map(boxOf)
      const off = Math.max(
        Math.abs(outer.left + outer.width / 2 - inner.left - inner.width / 2),
        Math.abs(outer.top + outer.height / 2 - inner.top - inner.height / 2),
      )
      if (off > 1) yield `the sign is ${off.toFixed(1)} px off the middle`
    }
    if (element.matches(asks)) yield* badlyHeld(element)
    if (element.matches('.scroll') && element.scrollWidth > element.clientWidth + 1) yield 'scrolls sideways'
  }

  /** Everything on the screen that breaks a rule of the design. */
  function rules(touch) {
    const seen = all('.app, .app *').filter(
      element => !element.closest('.hidden, [aria-hidden=true]') || element.matches('.mark'),
    )
    const found = new Set([...crossed(seen), ...crowded(seen)])
    for (const element of seen) {
      const kind = [element.localName, ...element.classList].join('.')
      for (const problem of broken(element, touch ? 43.5 : 31.5)) found.add(`${kind}: ${problem}`)
    }
    return [...found]
  }

  return { astray, still, reads, find, words, reached, rules }
})()
