const { test } = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')

function createNode(tag = 'div', id = '', attrs = {}) {
  const styles = new Map()
  const attrMap = new Map(Object.entries(attrs))
  const classes = new Set()
  const children = []
  let text = ''
  let html = ''
  const node = {
    tagName: tag.toUpperCase(),
    id,
    hidden: false,
    disabled: false,
    value: '',
    title: '',
    scrollTop: 0,
    offsetTop: 0,
    parentElement: null,
    isConnected: false,
    dataset: {},
    children,
    style: {
      setProperty(k, v) { styles.set(k, String(v)) },
      getPropertyValue(k) { return styles.get(k) ?? '' },
      _map: styles
    },
    classList: {
      add(...xs) { xs.forEach(x => classes.add(x)) },
      remove(...xs) { xs.forEach(x => classes.delete(x)) },
      contains(x) { return classes.has(x) },
      toggle(x, force) {
        if (force === undefined) {
          if (classes.has(x)) { classes.delete(x); return false }
          classes.add(x); return true
        }
        if (force) classes.add(x); else classes.delete(x)
        return Boolean(force)
      }
    },
    set className(v) {
      classes.clear()
      String(v).split(/\s+/).filter(Boolean).forEach(x => classes.add(x))
    },
    get className() { return [...classes].join(' ') },
    set textContent(v) { text = String(v ?? ''); children.length = 0 },
    get textContent() { return text },
    set innerHTML(v) {
      html = String(v ?? '')
      children.length = 0
      if (html.includes('<g ')) {
        const g = createNode('g')
        for (let i = 0; i < 6; i++) g.append(createNode('circle'))
        node.append(g)
      } else if (html.includes('class="name"')) {
        const name = createNode('div'); name.className = 'name'
        name.append(createNode('u'), createNode('span'))
        const small = createNode('small')
        const meter = createNode('div'); meter.className = 'rank-meter'
        meter.append(createNode('div'))
        const strong = createNode('strong')
        node.append(name, small, meter, strong)
      } else if (html.includes('class="progress"')) {
        const progress = createNode('path'); progress.className = 'progress'
        const bead = createNode('circle'); bead.className = 'bead'
        const hand = createNode('path'); hand.className = 'hand'
        node.append(progress, bead, hand)
      } else if (html.includes('<b>')) {
        node.append(createNode('span'), createNode('b'))
      }
    },
    get innerHTML() { return html },
    setAttribute(k, v) { attrMap.set(k, String(v)) },
    getAttribute(k) { return attrMap.get(k) ?? null },
    append(...items) {
      for (const item of items) {
        if (typeof item === 'string') { text += item; continue }
        if (item.parentElement) item.remove()
        item.parentElement = node
        item.isConnected = true
        children.push(item)
      }
    },
    replaceChildren(...items) {
      children.forEach(c => { c.parentElement = null; c.isConnected = false })
      children.length = 0
      text = ''
      node.append(...items)
    },
    insertBefore(item, ref) {
      if (item.parentElement) item.remove()
      item.parentElement = node
      item.isConnected = true
      const idx = ref ? children.indexOf(ref) : -1
      if (idx >= 0) children.splice(idx, 0, item)
      else children.push(item)
    },
    remove() {
      if (!node.parentElement) return
      const list = node.parentElement.children
      const idx = list.indexOf(node)
      if (idx >= 0) list.splice(idx, 1)
      node.parentElement = null
      node.isConnected = false
    },
    insertAdjacentHTML(_pos, markup) {
      if (markup.includes('metric-tip')) {
        const tip = createNode('span'); tip.className = 'metric-tip'
        tip.append(createNode('small'), createNode('svg'))
        node.append(tip)
      }
    },
    getBoundingClientRect() { return { left: 100, top: 100, right: 500, bottom: 200, width: 400, height: 100 } },
    getAnimations() { return [] },
    animate() { return { cancel() {} } },
    focus() {},
    hidePopover() {},
    matches() { return false },
    querySelector(sel) { return node.querySelectorAll(sel)[0] ?? null },
    querySelectorAll(sel) {
      const results = []
      const walk = cur => {
        for (const c of cur.children) {
          if (matchesSimple(c, sel)) results.push(c)
          walk(c)
        }
      }
      walk(node)
      return results
    }
  }
  return node
}

function matchesSimple(el, sel) {
  if (sel === 'g circle') return el.tagName === 'CIRCLE' && el.parentElement?.tagName === 'G'
  if (sel === '.name span') return el.tagName === 'SPAN' && el.parentElement?.classList.contains('name')
  if (sel === '.rank-meter div') return el.tagName === 'DIV' && el.parentElement?.classList.contains('rank-meter')
  if (sel === '.metric-tip svg') return el.tagName === 'SVG' && el.parentElement?.classList.contains('metric-tip')
  if (sel.startsWith('#')) return el.id === sel.slice(1)
  if (sel.startsWith('.')) return el.classList.contains(sel.slice(1))
  if (sel.startsWith('[') && sel.endsWith(']')) return el.getAttribute(sel.slice(1, -1)) !== null
  return el.tagName === sel.toUpperCase()
}

function createHarness(fetchImpl) {
  const byId = new Map()
  const reg = (tag, id, attrs) => {
    const n = createNode(tag, id, attrs)
    if (id) byId.set(id, n)
    return n
  }

  const body = createNode('body')
  const loader = reg('div', 'loader')
  const resources = reg('nav', 'resources')
  const title = reg('span', 'title')
  const signal = reg('span', 'signal')
  const exportBtn = reg('button', 'export')
  const dial = reg('div', 'dial')
  dial.append(createNode('svg'), createNode('strong'), createNode('span'))
  const wave = reg('div', 'wave')
  const marker = createNode('div'); marker.className = 'marker'
  wave.append(createNode('svg'), marker)
  const ticks = createNode('div'); ticks.className = 'ticks'
  const tick1 = createNode('span'), tick2 = createNode('span'), tick3 = createNode('span')
  ticks.append(tick1, tick2, tick3)
  const back = reg('button', 'back')
  const play = reg('button', 'play')
  const forward = reg('button', 'forward')
  const summary = reg('div', 'summary')
  for (const id of ['average', 'highest', 'processes', 'threads']) {
    const b = reg('button', id)
    b.append(createNode('b'))
    summary.append(b)
  }
  const rankTools = reg('div', 'rank-tools')
  const sortField = reg('button', 'sort-field')
  sortField.append(createNode('span'))
  const rankSort = reg('button', 'rank-sort')
  const filterToggle = reg('button', 'filter-toggle')
  const sortMenu = reg('div', 'sort-menu')
  const filterFold = reg('div', 'filter-fold')
  const rankFilter = reg('div', 'rank-filter')
  const filterInput = createNode('input')
  rankFilter.append(filterInput)
  const rankCount = reg('span', 'rank-count')
  const activeOnlyBtn = reg('button', 'active-only')
  const filterClose = reg('button', 'filter-close')
  const rows = reg('div', 'rows')
  const bubble = reg('div', 'bubble')
  const notice = reg('div', 'notice')
  const gpuMenu = reg('div', 'gpu-menu')

  const faceButtons = ['arc', 'ring', 'needle', 'meter'].map(f => {
    const b = createNode('button', '', { 'data-face': f })
    b.dataset.face = f
    return b
  })
  const rangeButtons = [60, 180, 300].map(r => {
    const b = createNode('button', '', { 'data-range': String(r) })
    b.dataset.range = String(r)
    return b
  })
  const rankButtons = ['cpu', 'thread', 'memory', 'quality', 'watch'].map(r => {
    const b = createNode('button', '', { 'data-rank': r })
    b.dataset.rank = r
    return b
  })

  const querySelectorAll = sel => {
    if (sel === '[data-face]') return faceButtons
    if (sel === '[data-range]') return rangeButtons
    if (sel === '[data-rank]') return rankButtons
    if (sel === '#summary button') return summary.children
    if (sel === 'i[data-icon]:empty') return []
    return []
  }
  const querySelector = sel => {
    if (sel.startsWith('#') && !sel.includes(' ')) return byId.get(sel.slice(1)) ?? null
    if (sel === '#dial strong') return dial.querySelector('strong')
    if (sel === '#dial span') return dial.querySelector('span')
    if (sel === '#processes b') return byId.get('processes').querySelector('b')
    if (sel === '#threads b') return byId.get('threads').querySelector('b')
    if (sel === '#average b') return byId.get('average').querySelector('b')
    if (sel === '#highest b') return byId.get('highest').querySelector('b')
    if (sel === '#rank-filter input') return filterInput
    if (sel === '.ticks span') return tick1
    if (sel === '.ticks span:nth-child(2)') return tick2
    if (sel === '.ticks span:last-child') return tick3
    if (sel === '#summary .pinned') return null
    if (sel === 'dialog[open]') return null
    return null
  }

  const context = {
    console,
    Math,
    Date,
    Number,
    String,
    Object,
    Array,
    Map,
    Set,
    WeakMap,
    Promise,
    Error,
    Intl,
    URLSearchParams,
    Blob,
    Response,
    CompressionStream,
    DecompressionStream,
    AbortSignal,
    performance: { now: () => 1000 },
    innerWidth: 1280,
    innerHeight: 800,
    location: { search: '' },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    matchMedia: () => ({ matches: true }),
    setTimeout: () => 1,
    clearTimeout() {},
    setInterval: () => 1,
    requestAnimationFrame: cb => { cb(); return 1 },
    cancelAnimationFrame() {},
    fetch: fetchImpl,
    document: {
      hidden: false,
      title: 'Mimo',
      documentElement: { lang: 'zh-CN' },
      body,
      createElement: tag => createNode(tag),
      querySelector,
      querySelectorAll,
      addEventListener() {}
    },
    window: null,
    tr: s => s,
    hostOS: 'windows',
    watched: [],
    watchKey: t => JSON.stringify([t.Name, t.PID, t.TID, t.Created]),
    threadDialog: { open: false },
    element(tag, cls, txt) {
      const n = createNode(tag)
      n.className = cls
      if (txt != null) n.textContent = txt
      return n
    },
    emptyList(root, heading) {
      const panel = createNode('div'); panel.className = 'list-empty'
      panel.textContent = heading
      root.replaceChildren(panel)
    },
    makeIcon: () => createNode('svg')
  }
  context.window = context
  context.window.addEventListener = () => {}

  const files = ['common.js', 'dial.js', 'history.js', 'live.js']
  vm.createContext(context)
  for (const f of files) {
    const src = fs.readFileSync(require.resolve('../cmd/mimo/web/' + f), 'utf8')
    vm.runInContext(src, context, { filename: f })
  }
  const api = vm.runInContext(`({
    poll, render, lock, resume, setFace, selectField,
    getState: () => ({
      frames, visible, chosen, hover, paused, lockedSeq, lockedExpired,
      connected, renderError, span, rank, valueField, orderBy, colors: [...colors]
    }),
    setHover: v => { hover = v },
    setSpan: v => { span = v },
    setRender: fn => { render = fn }
  })`, context)

  return { context, api, byId, dial, rows, notice, body, wave }
}

function makeFrame(seq, sec, topList) {
  const top = topList.slice(0, 5).map(p => ({
    PID: p.PID, Created: p.Created, Name: p.Name, CPU: { Value: p.CPU, Valid: true }
  }))
  const processTop = topList.map(p => ({
    PID: p.PID, TID: 0, Created: p.Created, Name: p.Name, CPU: p.CPU
  }))
  return {
    Sequence: seq,
    UnixMS: 1700000000000 + sec * 1000,
    ElapsedNS: sec * 1e9,
    Host: { Value: 45, Valid: true },
    RankingValid: true,
    Processes: 100,
    Threads: 1000,
    Top: top,
    Resources: {
      ProcessTop: processTop,
      MemoryTotal: 16 * 2 ** 30,
      MemoryUsed: 8 * 2 ** 30
    }
  }
}

test('render failure does not mark sampler disconnected', async () => {
  let calls = 0
  const h = createHarness(async () => {
    calls++
    return {
      ok: true,
      async json() {
        return {
          Started: 's1',
          Status: { Running: true, Sequence: calls },
          Samples: [makeFrame(calls, calls, [{ PID: 10, Created: '1', Name: 'a.exe', CPU: 20 }])]
        }
      }
    }
  })
  await new Promise(r => setImmediate(r))
  assert.equal(h.api.getState().connected, true)
  assert.equal(h.api.getState().renderError, false)
  assert.equal(h.notice.hidden, true)

  const origConsoleError = console.error
  console.error = () => {}
  try {
    h.api.setRender(() => { throw new Error('boom') })
    await h.api.poll()
  } finally {
    console.error = origConsoleError
  }

  const st = h.api.getState()
  assert.equal(st.connected, true)
  assert.equal(st.renderError, true)
  assert.equal(h.body.classList.contains('offline'), false)
  assert.equal(h.notice.hidden, false)
  assert.equal(h.notice.textContent, '界面渲染异常，采集仍在继续')
})

test('polling continues while locked or hovering and preserves Sequence anchor', async () => {
  const queue = [
    [makeFrame(1, 1, [{ PID: 10, Created: '1', Name: 'a.exe', CPU: 10 }]),
     makeFrame(2, 2, [{ PID: 20, Created: '2', Name: 'b.exe', CPU: 50 }]),
     makeFrame(3, 3, [{ PID: 30, Created: '3', Name: 'c.exe', CPU: 15 }])],
    [makeFrame(4, 4, [{ PID: 40, Created: '4', Name: 'd.exe', CPU: 12 }])],
    [makeFrame(5, 5, [{ PID: 50, Created: '5', Name: 'e.exe', CPU: 11 }])],
    [makeFrame(6, 70, [{ PID: 60, Created: '6', Name: 'f.exe', CPU: 9 }])]
  ]
  const h = createHarness(async () => {
    const batch = queue.shift() || []
    const lastSeq = batch.at(-1)?.Sequence ?? 6
    return {
      ok: true,
      async json() {
        return { Started: 's1', Status: { Running: true, Sequence: lastSeq }, Samples: batch }
      }
    }
  })
  await new Promise(r => setImmediate(r))
  assert.equal(h.api.getState().frames.length, 3)

  // Lock on Sequence 2 (index 1)
  h.api.lock(1)
  assert.equal(h.api.getState().lockedSeq, 2)
  assert.equal(h.api.getState().chosen, 1)

  // Poll new frame while locked
  await h.api.poll()
  let st = h.api.getState()
  assert.equal(st.frames.length, 4)
  assert.equal(st.visible[st.chosen].Sequence, 2)
  assert.equal(st.lockedExpired, false)

  // Hover on Sequence 3 (index 2) while polling new frame
  h.api.setHover(2)
  await h.api.poll()
  st = h.api.getState()
  assert.equal(st.frames.length, 5)
  assert.equal(st.visible[st.hover].Sequence, 3)

  // Clear hover, narrow span to 60s, poll frame at t=70s so Sequence 2 (t=2s) slides out
  h.api.setHover(null)
  h.api.setSpan(60)
  await h.api.poll()
  st = h.api.getState()
  assert.equal(st.lockedExpired, true)
  assert.equal(h.notice.hidden, false)
  assert.equal(h.notice.textContent, '所选时间已超出当前范围，点击播放返回实时')

  // Switch back to 300s span: Sequence 2 re-enters visible window and expiry clears
  h.api.setSpan(300)
  h.api.render()
  st = h.api.getState()
  assert.equal(st.lockedExpired, false)
  assert.equal(st.visible[st.chosen].Sequence, 2)
})

test('ring gauge colors match CPU ranking rows even when re-sorted', async () => {
  const procs = [
    { PID: 1000, Created: '1', Name: 'zeta.exe', CPU: 40 },
    { PID: 1005, Created: '2', Name: 'alpha.exe', CPU: 25 },
    { PID: 1010, Created: '3', Name: 'mid.exe', CPU: 15 },
    { PID: 1015, Created: '4', Name: 'beta.exe', CPU: 10 },
    { PID: 1020, Created: '5', Name: 'gamma.exe', CPU: 5 },
    { PID: 1025, Created: '6', Name: 'tail.exe', CPU: 2 }
  ]
  const h = createHarness(async () => ({
    ok: true,
    async json() {
      return {
        Started: 's1',
        Status: { Running: true, Sequence: 1 },
        Samples: [makeFrame(1, 1, procs)]
      }
    }
  }))
  await new Promise(r => setImmediate(r))

  h.api.setFace('ring')
  h.api.render()
  await new Promise(r => setImmediate(r))

  const circles = h.dial.querySelectorAll('g circle')
  const ringColors = circles.map(c => c.getAttribute('stroke'))
  const palette = Array.from(h.api.getState().colors)
  assert.deepEqual(ringColors.slice(0, 5), palette)
  assert.equal(ringColors[5], 'var(--muted)')

  // Check initial CPU-sorted rows match ring segment colors
  const rowColorByName = () => new Map(
    h.rows.children.map(el => [el.querySelector('.name span').textContent, el.style.getPropertyValue('--key')])
  )
  let map = rowColorByName()
  assert.equal(map.get('zeta.exe'), ringColors[0])
  assert.equal(map.get('alpha.exe'), ringColors[1])
  assert.equal(map.get('mid.exe'), ringColors[2])
  assert.equal(map.get('beta.exe'), ringColors[3])
  assert.equal(map.get('gamma.exe'), ringColors[4])
  assert.equal(map.get('tail.exe'), 'var(--muted)')

  // Sort by Name: Top 5 processes must still keep their ring segment colors
  h.api.selectField('Name')
  await new Promise(r => setImmediate(r))
  map = rowColorByName()
  assert.equal(map.get('zeta.exe'), ringColors[0])
  assert.equal(map.get('alpha.exe'), ringColors[1])
  assert.equal(map.get('tail.exe'), 'var(--muted)')
})
