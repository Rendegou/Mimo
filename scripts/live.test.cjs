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
    open: false,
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
      } else if (html.includes('class="mini-at"')) {
        const line = createNode('line'); line.className = 'mini-at'
        line.hidden = true
        node.append(line)
      } else if (html.includes('<b>')) {
        node.append(createNode('span'), createNode('b'))
        if (html.includes('class="mini-spark"')) {
          const spark = createNode('svg'); spark.className = 'mini-spark'
          node.append(spark)
        }
      }
    },
    get innerHTML() { return html },
    setAttribute(k, v) { attrMap.set(k, String(v)) },
    getAttribute(k) { return attrMap.get(k) ?? null },
    removeAttribute(k) { attrMap.delete(k) },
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
    showModal() { node.open = true },
    close() { node.open = false; node.onclose?.() },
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

function createHarness(fetchImpl, opts = {}) {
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
  const modeBadge = reg('span', 'mode-badge')
  const exportBtn = reg('button', 'export')
  const readoutMain = reg('div', 'readout-main')
  const readoutSizer = createNode('data'); readoutSizer.className = 'slot-sizer'
  readoutMain.append(readoutSizer, createNode('strong'), createNode('span'))
  const peakChips = reg('div', 'peak-chips')
  const momentBar = reg('div', 'moment-bar')
  const momentText = reg('span', 'moment-text')
  const resumeLive = reg('button', 'resume-live')
  resumeLive.hidden = true
  momentBar.append(momentText, resumeLive)
  const wave = reg('div', 'wave')
  const peaksLayer = createNode('div'); peaksLayer.className = 'peaks-layer'
  const vernierRuler = createNode('div'); vernierRuler.className = 'vernier-ruler'
  const marker = createNode('div'); marker.className = 'marker'
  const zoomReset = reg('button', 'zoom-reset')
  wave.append(createNode('svg'), peaksLayer, vernierRuler, marker, zoomReset)
  const ticks = createNode('div'); ticks.className = 'ticks'
  const tick1 = createNode('span'), tickMid1 = createNode('span'), tick2 = createNode('span'), tickMid2 = createNode('span'), tick3 = createNode('span')
  tickMid1.className = 'tick-mid'; tick2.className = 'tick-context'; tickMid2.className = 'tick-mid'
  ticks.append(tick1, tickMid1, tick2, tickMid2, tick3)
  const back = reg('button', 'back')
  const play = reg('button', 'play')
  const forward = reg('button', 'forward')
  const summary = reg('div', 'summary')
  for (const id of ['average', 'highest', 'processes', 'threads']) {
    const b = reg('button', id)
    const slot = createNode('span'); slot.className = 'num-slot'
    const sizer = createNode('data'); sizer.className = 'slot-sizer'
    slot.append(sizer, createNode('b'))
    b.append(slot)
    summary.append(b)
  }
  const peaksToggle = reg('button', 'peaks-toggle')
  const peaksMenu = reg('div', 'peaks-menu')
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
  const scrubTether = reg('div', 'scrub-tether')
  scrubTether.hidden = true
  const tetherBeam = createNode('div'); tetherBeam.className = 'tether-beam'
  const tetherPill = createNode('div'); tetherPill.className = 'tether-pill'
  const tetherScale = createNode('span'); tetherScale.className = 'tether-scale'
  const tetherTier = createNode('span'); tetherTier.className = 'tether-tier'
  const tetherTierSizer = createNode('data'); tetherTierSizer.className = 'slot-sizer'
  tetherTier.append(tetherTierSizer, createNode('b'))
  const tetherRes = createNode('span'); tetherRes.className = 'tether-res'
  tetherRes.append(createNode('data'), createNode('span'))
  tetherPill.append(tetherScale, tetherTier, tetherRes)
  scrubTether.append(tetherBeam, tetherPill)
  const notice = reg('div', 'notice')
  const gpuMenu = reg('div', 'gpu-menu')

  const processDialog = reg('dialog', 'process-detail')
  reg('h2', 'proc-name')
  reg('small', 'proc-meta')
  reg('span', 'proc-badge')
  reg('button', 'proc-close')
  reg('div', 'proc-path-wrap')
  reg('code', 'proc-path')
  reg('button', 'proc-copy-path')
  reg('div', 'proc-cmd-wrap')
  reg('code', 'proc-cmd')
  reg('button', 'proc-copy-cmd')
  reg('p', 'proc-note')
  reg('button', 'proc-reveal')

  const rangeButtons = [60, 300, 900, 1800].map(r => {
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
    if (sel === '[data-range]') return rangeButtons
    if (sel === '[data-rank]') return rankButtons
    if (sel === '#summary button') return summary.children
    if (sel === '.ticks .tick-mid') return [tickMid1, tickMid2]
    if (sel === 'i[data-icon]:empty') return []
    return []
  }
  const querySelector = sel => {
    if (sel.startsWith('#') && !sel.includes(' ')) return byId.get(sel.slice(1)) ?? null
    if (sel === '#readout-main strong') return readoutMain.querySelector('strong')
    if (sel === '#readout-main span') return readoutMain.querySelector('span')
    if (sel === '#processes b') return byId.get('processes').querySelector('b')
    if (sel === '#threads b') return byId.get('threads').querySelector('b')
    if (sel === '#average b') return byId.get('average').querySelector('b')
    if (sel === '#highest b') return byId.get('highest').querySelector('b')
    if (sel === '#rank-filter input') return filterInput
    if (sel === '.ticks span') return tick1
    if (sel === '.ticks .tick-context' || sel === '.ticks span:nth-child(2)') return tick2
    if (sel === '.ticks span:last-child') return tick3
    if (sel === '#summary .pinned') return null
    if (sel === 'dialog[open]') return processDialog.open ? processDialog : null
    return null
  }

  const context = {
    console,
    Math,
    Date,
    Number,
    String,
    Boolean,
    Object,
    Array,
    Map,
    Set,
    WeakMap,
    Promise,
    Error,
    Intl,
    encodeURIComponent,
    URLSearchParams,
    Blob,
    Response,
    CompressionStream,
    DecompressionStream,
    AbortController,
    AbortSignal,
    performance: { now: () => opts.now ? opts.now() : 1000 },
    innerWidth: 1280,
    innerHeight: 800,
    location: { search: '' },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    navigator: { clipboard: { writeText: async () => {} } },
    matchMedia: () => ({ matches: opts.reducedMotion ?? true }),
    setTimeout: () => 1,
    clearTimeout() {},
    setInterval: () => 1,
    requestAnimationFrame: opts.raf || (cb => { cb(1000); return 1 }),
    cancelAnimationFrame: opts.cancelRaf || (() => {}),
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
    historyLimit: opts.historyLimit,
    rateSettings: opts.rateSettings,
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

  const files = ['common.js', 'history.js', 'live.js']
  vm.createContext(context)
  for (const f of files) {
    const src = fs.readFileSync(require.resolve('../cmd/mimo/web/' + f), 'utf8')
    vm.runInContext(src, context, { filename: f })
  }
  const api = vm.runInContext(`({
    poll, render, lock, resume, switchResource, selectField, findPeaks, bucketMax, buildPeaksMenu, openProcessDetail, parts, formatMemoryBytes,
    clock, getTimePrecision, setTimePrecision, zoomAround, resetZoom,
    getState: () => ({
      frames, visible, chosen, hover, paused, lockedSeq, lockedExpired,
      connected, renderError, span, rank, valueField, orderBy, zoom,
      historyLimit, currentPeaks, colors: [...colors],
      slotWater: { ...slotWater },
      scrub: { ...scrub }
    }),
    setHover: v => { hover = v },
    setSpan: v => { span = v },
    setRender: fn => { render = fn }
  })`, context)

  return { context, api, byId, readoutMain, modeBadge, peakChips, momentBar, momentText, resumeLive, rows, notice, body, wave, peaksLayer, vernierRuler, bubble, scrubTether, tetherPill, peaksMenu, peaksToggle, zoomReset, rangeButtons, resources, processDialog }
}

function makeFrame(seq, sec, topList, cpu = 45) {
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
    Host: { Value: cpu, Valid: true },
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

  h.api.lock(1)
  assert.equal(h.api.getState().lockedSeq, 2)
  assert.equal(h.api.getState().chosen, 1)

  await h.api.poll()
  let st = h.api.getState()
  assert.equal(st.frames.length, 4)
  assert.equal(st.visible[st.chosen].Sequence, 2)
  assert.equal(st.lockedExpired, false)

  h.api.setHover(2)
  await h.api.poll()
  st = h.api.getState()
  assert.equal(st.frames.length, 5)
  assert.equal(st.visible[st.hover].Sequence, 3)

  h.api.setHover(null)
  h.api.setSpan(60)
  await h.api.poll()
  st = h.api.getState()
  assert.equal(st.lockedExpired, true)
  assert.equal(h.notice.hidden, false)
  assert.equal(h.notice.textContent, '所选时间已超出当前范围，点击播放返回实时')

  h.api.setSpan(300)
  h.api.render()
  st = h.api.getState()
  assert.equal(st.lockedExpired, false)
  assert.equal(st.visible[st.chosen].Sequence, 2)
})

test('CPU ranking row colors stay bound to top-5 CPU processes even when re-sorted', async () => {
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

  const palette = Array.from(h.api.getState().colors)
  const rowColorByName = () => new Map(
    h.rows.children.map(el => [el.querySelector('.name span').textContent, el.style.getPropertyValue('--key')])
  )
  let map = rowColorByName()
  assert.equal(map.get('zeta.exe'), palette[0])
  assert.equal(map.get('alpha.exe'), palette[1])
  assert.equal(map.get('mid.exe'), palette[2])
  assert.equal(map.get('beta.exe'), palette[3])
  assert.equal(map.get('gamma.exe'), palette[4])
  assert.equal(map.get('tail.exe'), 'var(--muted)')

  h.api.selectField('Name')
  await new Promise(r => setImmediate(r))
  map = rowColorByName()
  assert.equal(map.get('zeta.exe'), palette[0])
  assert.equal(map.get('alpha.exe'), palette[1])
  assert.equal(map.get('tail.exe'), 'var(--muted)')
})

test('historyLimit adapts range buttons and preserves 30-minute capacity', async () => {
  const hLegacy = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: 0 }, Samples: [] } }
  }))
  assert.equal(hLegacy.api.getState().historyLimit, 300)
  assert.equal(hLegacy.rangeButtons[2].hidden, true)
  assert.equal(hLegacy.rangeButtons[3].hidden, true)

  const hFull = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: 0 }, Samples: [] } }
  }), { historyLimit: 1800 })
  assert.equal(hFull.api.getState().historyLimit, 1800)
  assert.equal(hFull.rangeButtons[2].hidden, false)
  assert.equal(hFull.rangeButtons[3].hidden, false)

  // bucketMax retains spike value during downsampling
  const longSeries = Array.from({ length: 1800 }, (_, i) => (i === 912 ? 98 : 10))
  const reduced = hFull.api.bucketMax(longSeries, 60)
  assert.equal(reduced.length, 60)
  assert.ok(reduced.includes(98))
})

test('multi-peak markers, peak menu jump and sidebar sparkline indicator', async () => {
  const values = [10, 12, 85, 20, 15, 14, 18, 62, 22, 12, 10, 14, 92, 18, 10]
  const batch = values.map((v, i) => makeFrame(i + 1, i + 1, [{ PID: 100 + i, Created: String(i + 1), Name: `proc${i}.exe`, CPU: v }], v))
  const h = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: batch.length }, Samples: batch } }
  }), { historyLimit: 1800 })
  await new Promise(r => setImmediate(r))

  const st = h.api.getState()
  assert.equal(st.currentPeaks.length, 3)
  assert.deepEqual(Array.from(st.currentPeaks, p => p.index), [12, 2, 7])
  assert.equal(h.peaksLayer.children.length, 3)
  assert.equal(h.peaksToggle.hidden, false)

  // Sidebar CPU sparkline rendered and locator line toggles on lock
  const cpuSpark = h.resources.children[0].querySelector('.mini-spark')
  assert.ok(cpuSpark.innerHTML.includes('<path'))
  assert.equal(cpuSpark.querySelector('.mini-at').hidden, true)
  assert.equal(h.modeBadge.dataset.mode, 'live')
  assert.equal(h.resumeLive.hidden, true)

  // Quick-jump peak chips render up to 3 spikes and lock on click
  const chipButtons = h.peakChips.children.filter(c => c.tagName === 'BUTTON')
  assert.equal(chipButtons.length, 3)
  chipButtons[0].onclick()
  assert.equal(h.api.getState().paused, true)
  assert.equal(h.api.getState().lockedSeq, 13)
  assert.equal(h.modeBadge.dataset.mode, 'replay')
  assert.equal(h.momentBar.classList.contains('is-replay'), true)
  assert.equal(h.resumeLive.hidden, false)
  assert.equal(h.momentText.querySelector('.moment-leader').querySelector('b').textContent, 'proc12.exe')

  // Resume live pill returns cleanly to live mode
  h.resumeLive.onclick()
  assert.equal(h.api.getState().paused, false)
  assert.equal(h.modeBadge.dataset.mode, 'live')
  assert.equal(h.resumeLive.hidden, true)

  h.api.buildPeaksMenu()
  const menuButtons = h.peaksMenu.children.filter(c => c.tagName === 'BUTTON')
  assert.equal(menuButtons.length, 3)
  menuButtons[1].onclick()
  assert.equal(h.api.getState().paused, true)
  assert.equal(h.api.getState().lockedSeq, 3)
  assert.equal(cpuSpark.querySelector('.mini-at').hidden, false)
})

test('process detail modal handles running, reveal, exited and legacy 404 fallback', async () => {
  const calls = []
  let mode = 'running'
  const h = createHarness(async (url, init) => {
    calls.push({ url, init })
    if (url.startsWith('/api/samples')) {
      return {
        ok: true,
        async json() {
          return {
            Started: 's1',
            Status: { Running: true, Sequence: 1 },
            Samples: [makeFrame(1, 1, [{ PID: 4242, Created: '99999', Name: 'node.exe', CPU: 38 }])]
          }
        }
      }
    }
    if (url.startsWith('/api/process/4242/reveal')) {
      return { ok: true, status: 204 }
    }
    if (url.startsWith('/api/process/4242')) {
      if (mode === '404') return { ok: false, status: 404 }
      if (mode === 'exited') {
        return {
          ok: true, status: 200,
          async json() { return { PID: 4242, Status: 'exited', Path: '', CommandLine: '', CommandLineDenied: false, CanReveal: false } }
        }
      }
      return {
        ok: true, status: 200,
        async json() {
          return {
            PID: 4242,
            Status: 'running',
            Path: 'C:\\Program Files\\nodejs\\node.exe',
            CommandLine: 'node.exe server.js',
            CommandLineDenied: false,
            CanReveal: true
          }
        }
      }
    }
    return { ok: false, status: 404 }
  })
  await new Promise(r => setImmediate(r))

  // Click rendered row to open detail modal
  const rowEl = h.rows.children[0]
  assert.equal(rowEl.classList.contains('inspectable'), true)
  rowEl.onclick()
  await new Promise(r => setImmediate(r))
  assert.equal(h.processDialog.open, true)
  assert.equal(h.byId.get('proc-badge').dataset.state, 'running')
  assert.equal(h.byId.get('proc-path').textContent, 'C:\\Program Files\\nodejs\\node.exe')
  assert.equal(h.byId.get('proc-cmd').textContent, 'node.exe server.js')
  assert.equal(h.byId.get('proc-reveal').hidden, false)

  // Trigger reveal and verify header + created query
  await h.byId.get('proc-reveal').onclick({ currentTarget: h.byId.get('proc-reveal') })
  const revealCall = calls.find(c => c.url.includes('/reveal'))
  assert.ok(revealCall)
  assert.equal(revealCall.url, '/api/process/4242/reveal?created=99999')
  assert.equal(revealCall.init.method, 'POST')
  assert.equal(revealCall.init.headers['X-Mimo-Reveal'], '1')

  // Exited process state
  mode = 'exited'
  rowEl.onclick()
  await new Promise(r => setImmediate(r))
  assert.equal(h.byId.get('proc-badge').dataset.state, 'exited')
  assert.equal(h.byId.get('proc-reveal').hidden, true)
  assert.equal(h.byId.get('proc-note').hidden, false)

  // Legacy backend 404 graceful degradation
  mode = '404'
  rowEl.onclick()
  await new Promise(r => setImmediate(r))
  assert.equal(h.byId.get('proc-badge').hidden, true)
  assert.equal(h.byId.get('proc-note').textContent, '当前版本后端暂不支持进程路径查询')
})

test('all non-percentage unit conversions work for disk, network, memory, temp and power', async () => {
  const rateSettings = {
    current: { Disk: 'GB/s', Network: 'Kbps', Memory: 'GB', Temp: '°F', Power: 'mW' },
    Disk: [{ Label: 'auto', Divisor: 0 }, { Label: 'GB/s', Divisor: 1e9 }],
    Network: [{ Label: 'auto', Divisor: 0 }, { Label: 'Kbps', Divisor: 125 }],
    Memory: [{ Label: 'auto', Divisor: 0 }, { Label: 'GB', Divisor: 1e9 }],
    Temp: [{ Label: '°C', Divisor: 0 }, { Label: '°F', Divisor: 0 }, { Label: 'K', Divisor: 0 }],
    Power: [{ Label: 'W', Divisor: 1 }, { Label: 'mW', Divisor: 1e-3 }]
  }
  const h = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: 0 }, Samples: [] } }
  }), { rateSettings })
  assert.deepEqual(Array.from(h.api.parts(2.5e9, 3)), ['2.50', 'GB/s'])
  assert.deepEqual(Array.from(h.api.parts(250, 5)), ['2.00', 'Kbps'])
  assert.deepEqual(Array.from(h.api.parts(50, 7)), ['122', '°F'])
  assert.deepEqual(Array.from(h.api.parts(14.3, 8)), ['14300', 'mW'])
  assert.equal(h.api.formatMemoryBytes(2.5e9), '2.50 GB')

  rateSettings.current.Temp = 'K'
  assert.deepEqual(Array.from(h.api.parts(27, 10)), ['300', 'K'])
})

test('millisecond clock precision and timeline zoom focus/reset work accurately', async () => {
  const batch = Array.from({ length: 60 }, (_, i) => ({
    ...makeFrame(i + 1, i + 1, [{ PID: 100, Created: '1', Name: 'app.exe', CPU: 20 + (i % 10) }], 20 + (i % 10)),
    UnixMS: 1700000000342 + i * 1000,
    IntervalNS: 1002e6
  }))
  const h = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: 60 }, Samples: batch } }
  }))
  await new Promise(r => setImmediate(r))

  assert.equal(h.api.getTimePrecision(), 'ms')
  assert.match(h.api.clock(batch[0]), /\.\d{3}$/)
  h.api.setTimePrecision('s')
  assert.equal(h.api.getTimePrecision(), 's')
  assert.doesNotMatch(h.api.clock(batch[0]), /\.\d{3}$/)
  h.api.setTimePrecision('ms')

  // Zoom around midpoint shrinks visible window and reveals reset pill
  assert.equal(h.api.getState().visible.length, 60)
  assert.equal(h.zoomReset.hidden, true)
  h.api.zoomAround(0.5, 0.4)
  let st = h.api.getState()
  assert.ok(st.zoom !== null)
  assert.ok(st.visible.length < 30 && st.visible.length >= 10)
  assert.equal(h.zoomReset.hidden, false)

  // Reset restores full span
  h.api.resetZoom()
  st = h.api.getState()
  assert.equal(st.zoom, null)
  assert.equal(st.visible.length, 60)
  assert.equal(h.zoomReset.hidden, true)
})

test('main readout smoothly interpolates in live mode and snaps immediately when hovering', async () => {
  let now = 1000
  const rafQueue = []
  let cancelled = 0
  const queue = [
    [makeFrame(1, 1, [{ PID: 10, Created: '1', Name: 'a.exe', CPU: 20 }], 20)],
    [makeFrame(2, 2, [{ PID: 10, Created: '1', Name: 'a.exe', CPU: 60 }], 60)]
  ]
  const h = createHarness(async () => {
    const batch = queue.shift() || []
    return { ok: true, async json() { return { Started: 's1', Status: { Running: true, Sequence: batch[0]?.Sequence ?? 2 }, Samples: batch } } }
  }, {
    reducedMotion: false,
    now: () => now,
    raf: cb => { rafQueue.push(cb); return rafQueue.length },
    cancelRaf: () => { cancelled++ }
  })
  await new Promise(r => setImmediate(r))
  assert.equal(h.readoutMain.querySelector('strong').textContent, '20.0')

  // Second live sample starts smooth tween from 20.0 -> 60.0
  await h.api.poll()
  assert.equal(rafQueue.length, 1)
  now = 1110
  rafQueue.shift()(now)
  const midVal = parseFloat(h.readoutMain.querySelector('strong').textContent)
  assert.ok(midVal > 20 && midVal < 60, `expected intermediate readout value, got ${midVal}`)

  // Hovering interrupts tween immediately and snaps directly to hovered frame
  h.api.setHover(0)
  h.api.render(true)
  assert.ok(cancelled > 0)
  assert.equal(h.readoutMain.querySelector('strong').textContent, '20.0')
})

test('zero-jitter width watermarks ratchet monotonically and keep moment bar slots stable during rapid hover', async () => {
  const rateSettings = {
    current: { Disk: 'MB/s', Network: 'MB/s', Memory: 'GB', Temp: '°C', Power: 'W' },
    Disk: [{ Label: 'auto', Divisor: 0 }, { Label: 'MB/s', Divisor: 1e6 }],
    Network: [{ Label: 'auto', Divisor: 0 }, { Label: 'MB/s', Divisor: 1e6 }],
    Memory: [{ Label: 'auto', Divisor: 0 }, { Label: 'GB', Divisor: 1e9 }],
    Temp: [{ Label: '°C', Divisor: 0 }],
    Power: [{ Label: 'W', Divisor: 1 }]
  }
  const writeBytes = [0, 3000, 12000, 23100000, 14500000000, 0]
  const intervals = [996e6, 1008e6, 998e6, 1004e6, 999e6, 1005e6]
  const batch = writeBytes.map((w, i) => ({
    ...makeFrame(i + 1, i + 1, [{ PID: 100 + i, Created: '1', Name: `disk${i}.exe`, CPU: 10 }], 10),
    UnixMS: 1700000000125 + i * 1000,
    IntervalNS: intervals[i],
    Resources: {
      ...makeFrame(i + 1, i + 1, []).Resources,
      WriteBPS: w,
      IOWriteTop: [{ PID: 100 + i, TID: 0, Created: '1', Name: `disk${i}.exe`, Value: w }]
    }
  }))
  const h = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: batch.length }, Samples: batch } }
  }), { rateSettings })
  await new Promise(r => setImmediate(r))

  // Switch to Disk Write (index 4)
  h.api.switchResource(4)
  const initialSizer = h.readoutMain.querySelector('.slot-sizer').textContent
  assert.equal(initialSizer, '88888') // ratcheted to 14500 MB/s spike
  assert.equal(h.api.getState().slotWater.inlineText, '88888MB/s')

  // Rapid hover across 0 -> <0.01 -> 0.01 -> 23.1 -> 14500 -> 0 never shrinks sizers or recreates moment nodes
  h.api.setHover(0)
  h.api.render(true)
  const clockNodeRef = h.momentText.querySelector('.moment-clock')
  const valNodeRef = h.momentText.querySelector('.moment-val')
  const deltaSizer = h.momentText.querySelector('.moment-delta-slot').querySelector('.slot-sizer')
  assert.equal(deltaSizer.textContent, 'Δ8888ms')

  for (const idx of [1, 2, 3, 4, 5, 0]) {
    h.api.setHover(idx)
    h.api.render(true)
    assert.equal(h.readoutMain.querySelector('.slot-sizer').textContent, '88888')
    assert.equal(h.momentText.querySelector('.moment-clock'), clockNodeRef)
    assert.equal(h.momentText.querySelector('.moment-val'), valNodeRef)
    assert.equal(h.momentText.querySelector('.moment-val-slot').querySelector('.slot-sizer').textContent, '88888MB/s')
  }

  // Switching back to CPU resets metric sizer cleanly to CPU baseline
  h.api.switchResource(0)
  assert.equal(h.readoutMain.querySelector('.slot-sizer').textContent, '888.8')
  assert.equal(h.api.getState().slotWater.inlineText, '888.8%')
})

test('hold-and-pull-down smoothly stretches timeline from seconds to ms and locks exact fine-scrubbed sample', async () => {
  let now = 1000
  const rafQueue = []
  const batch = Array.from({ length: 120 }, (_, i) => ({
    ...makeFrame(i + 1, i + 1, [{ PID: 200 + i, Created: '1', Name: `p${i}.exe`, CPU: i === 61 ? 95 : 15 }], i === 61 ? 95 : 15),
    UnixMS: 1700000000000 + i * 1000,
    IntervalNS: 1000e6
  }))
  const h = createHarness(async () => ({
    ok: true,
    async json() { return { Started: 's1', Status: { Running: true, Sequence: batch.length }, Samples: batch } }
  }), {
    reducedMotion: false,
    now: () => now,
    raf: cb => { rafQueue.push(cb); return rafQueue.length }
  })
  await new Promise(r => setImmediate(r))

  // Start in seconds precision mode to verify pull-down upgrades display to milliseconds
  h.api.setTimePrecision('s')
  const flushFrames = (count, stepMS = 16) => {
    for (let i = 0; i < count && rafQueue.length; i++) {
      now += stepMS
      const batchCbs = rafQueue.splice(0, rafQueue.length)
      batchCbs.forEach(cb => cb(now))
    }
  }

  // Press midpoint of #wave (rect left=100, width=400 -> x=300 => ratio=0.5 => ~60s)
  h.wave.onpointerdown({ button: 0, pointerId: 1, clientX: 300, clientY: 140 })
  const grabNS = h.api.getState().scrub.scrubNS
  assert.equal(h.wave.classList.contains('is-scrubbing'), true)
  assert.equal(h.bubble.querySelector('.bubble-ms').classList.contains('is-collapsed'), true)

  // Small downward drift inside deadzone (16px < 24px) keeps 1x seconds mode
  h.wave.onpointermove({ clientX: 300, clientY: 156 })
  flushFrames(5)
  assert.equal(h.api.getState().scrub.pullTarget, 0)
  assert.equal(h.api.getState().scrub.pull, 0)

  // Pull downward past threshold (dy = 184px -> pullTarget = 1.0)
  h.wave.onpointermove({ clientX: 300, clientY: 324 })
  assert.equal(h.api.getState().scrub.pullTarget, 1)
  flushFrames(40)

  const stretched = h.api.getState().scrub
  assert.ok(stretched.pull > 0.95, `expected spring pull near 1, got ${stretched.pull}`)
  assert.ok(stretched.viewDurNS <= 4.5e9, `expected optical lens window <= 4.5s, got ${stretched.viewDurNS}`)
  assert.ok(Math.abs(stretched.scrubNS - grabNS) < 1e6, 'straight downward pull must keep playhead anchored')
  assert.equal(h.wave.classList.contains('is-fine-scrub'), true)
  assert.equal(h.scrubTether.hidden, false)
  assert.ok(h.vernierRuler.children.length > 4, 'vernier ruler should render millisecond ticks')
  assert.equal(h.bubble.querySelector('.bubble-ms').classList.contains('is-collapsed'), false)
  assert.equal(h.bubble.querySelector('.bubble-ms').classList.contains('is-hot'), true)

  // Fine horizontal move (+100px out of 400px in a 4s lens => +1.0s => moves ~1 sample, not ~30 samples!)
  h.wave.onpointermove({ clientX: 400, clientY: 324 })
  flushFrames(4)
  const afterFine = h.api.getState().scrub
  const deltaSec = (afterFine.scrubNS - grabNS) / 1e9
  assert.ok(deltaSec > 0.8 && deltaSec < 1.25, `expected ~1s fine movement, got ${deltaSec.toFixed(3)}s`)
  const expectedLockedIdx = h.api.getState().hover

  // Release locks onto the fine-scrubbed sample (not raw unzoomed clientX=400 which would be idx ~90)
  h.wave.onpointerup({ clientX: 400, clientY: 324 })
  assert.equal(h.api.getState().paused, true)
  assert.equal(h.api.getState().chosen, expectedLockedIdx)
  assert.ok(expectedLockedIdx < 65, `expected fine-scrubbed lock near index 60-61, got ${expectedLockedIdx}`)
  assert.equal(h.api.getState().scrub.releasing, true)
  assert.equal(h.scrubTether.hidden, true)

  // Release spring smoothly returns pull to 0 and clears vernier ruler
  flushFrames(50)
  assert.equal(h.api.getState().scrub.releasing, false)
  assert.equal(h.api.getState().scrub.pull, 0)
  assert.equal(h.vernierRuler.children.length, 0)
})
