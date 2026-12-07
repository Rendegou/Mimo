const page = document.body.className
const overview = page === 'index'
const replay = page === 'replay'
const compare = page === 'compare'
const views = [
  ['index','compass','系统总览'],
  ['replay','history','峰值回放'],
  ['compare','layers','进程对比']
]
const nav = '<nav>' + views.map(([key, glyph, label]) =>
  `<a href="${key}.html" ${key===page?'aria-current="page"':''}>${icon(glyph)}${label}</a>`).join('') + '</nav>'
const exportBtn = `<button data-act="export" title="导出当前时间范围的 CSV">${icon('download')}导出数据</button>`
const statusBar = `<div class="status"><em></em><span id="mode"></span><time></time></div>`
const playback = '<button id="toggle" data-act="toggle"></button>'
const periods = `<div class="periods">${[60,180,300].map(n =>
  `<button data-range="${n}">${n/60} 分钟</button>`).join('')}</div>`
const plot = `<div id="plot" tabindex="0" role="slider" aria-label="采样时间，方向键移动，回车锁定"></div>`
const heading = (glyph, title) => `<h2>${icon(glyph)}${title}</h2>`
if(replay) selected=peaks[0].t
const rank = '<div id="rank"></div>'
const peakList = '<div id="peaks"></div>'
const footer = '<footer><span>模拟数据</span><span>每秒采样 1 次</span><span id="count"></span></footer>'
function layout() {
  if(overview) return `<aside>${logo}<small>监控</small>${nav}<small>近期峰值</small>${peakList}
    <div class="machine">${icon('monitor')}<div>本机 <small>Windows 11 · 模拟数据</small></div></div></aside>
    <main><header><h1>系统总览</h1>${statusBar}<div class="tools">${playback}${exportBtn}</div></header>
    <section class="surface"><div class="row">${heading('cpu','CPU 使用率')}${periods}</div>
    <div class="overview-chart"><div id="gauge"></div>${plot}</div><div id="stats"></div></section>
    <section class="table"><div class="row">${heading('layers','活跃进程')}<span id="stamp"></span></div>${rank}</section>${footer}</main>`
  const top = `<div class="top">${logo}${nav}<div class="tools">${exportBtn}</div></div>`
  if(replay) return top+`<main><header><h1>峰值回放</h1>${statusBar}<div class="tools">${periods}${playback}</div></header>
    <div class="tape"><div id="readout"></div>${plot}<div class="scrub"><button data-act="prev">${icon('chevron-left')}上一秒</button><strong id="position"></strong><button data-act="next">下一秒${icon('chevron-right')}</button></div></div>
    <div class="split"><section><div class="row">${heading('mountain','区间峰值')}<span>按占用排序</span></div>${peakList}</section>
    <section><div class="row">${heading('layers','当时的进程')}<span id="stamp"></span></div>${rank}</section></div>${footer}</main>`
  return top+`<main><header><h1>进程对比</h1>${statusBar}<div class="tools">${periods}${playback}</div></header>
    <section class="console"><div class="legend"><div class="row">${heading('layers','进程')}<button data-act="all">显示全部</button></div><div id="choices"></div></div>
    <div class="scope"><div id="readout"></div>${plot}</div></section>
    <div class="row heat-title">${heading('grid','负载热力图')}<span>低 <b class="scale"></b> 高</span></div>
    <div id="heat"></div>${footer}</main>`
}
$('#app').innerHTML=layout()
mountIcons()
function showGauge(s) {
  const ticks = Array.from({length:84},(_,i)=>`<path transform="rotate(${-145+i*290/83} 110 110)" d="M110 10v${i%7?13:18}" stroke="${i<Math.round(s.cpu*.84)?'var(--accent)':'var(--rule)'}" stroke-width="3.4" stroke-linecap="round"/>`).join('')
  $('#gauge').innerHTML=`<svg viewBox="0 0 220 202">${ticks}</svg><div><strong>${s.cpu.toFixed(1)}<sub>%</sub></strong><span>${selected===null?'当前占用':'选中时刻'}</span></div>`
  $('#stats').innerHTML=[['区间平均',pct(avg(samples.map(p=>p.cpu)))],['最高占用',pct(peaks[0].cpu)],['进程数',s.processes],['线程数',s.threads.toLocaleString('en-US')]].map(([k,v])=>`<div>${k}<strong>${v}</strong></div>`).join('')
}
function drawChart(s) {
  const w=1000,h=200
  const x=i=>w*i/(span-1)
  const y=v=>h-v*2
  const at = s.t-samples[0].t
  const point = x(at)
  const layers = compare?(focus===null?[0,1,2,3,4]:[focus]):[-1]
  let base = samples.map(()=>0)
  let shapes=''
  if(replay) {
    shapes=samples.map((p,i)=>`<path d="M${x(i)} 200V${y(p.cpu)}" stroke="${i===at?'#342b20':p.cpu>55?'#bf481c':'#e38a54'}" stroke-width="${Math.min(9,730/span)}"/>`).join('')
  } else {
    for(const k of layers) {
      const value = samples.map((p,i)=>base[i]+(k<0?p.cpu:p.values[k]))
      const line = value.map((v,i)=>x(i)+','+y(v)).join(' ')
      const bottom=base.map((v,i)=>x(i)+','+y(v)).reverse().join(' ')
      const color=k<0?'var(--accent)':apps[k][3]
      shapes+=`<polygon points="${line} ${bottom}" fill="${k<0?'url(#wash)':color}" opacity="${compare?.84:1}"/><polyline points="${line}" fill="none" stroke="${color}" stroke-linejoin="round" stroke-width="${compare?1:2}" vector-effect="non-scaling-stroke"/>`
      base=value
    }
  }
  const peak=peaks[0], px=(peak.t-samples[0].t)*100/(span-1)
  const grid=[100,75,50,25,0].map(v=>`<span class="gridline" style="top:${100-v}%"><small>${v}%</small></span>`).join('')
  const labels=Array.from({length:6},(_,i)=>`<span>${time(samples[Math.round((span-1)*i/5)].t)}</span>`).join('')
  const el=$('#plot')
  el.setAttribute('aria-valuemin',0)
  el.setAttribute('aria-valuemax',span-1)
  el.setAttribute('aria-valuenow',at)
  el.setAttribute('aria-valuetext',time(s.t))
  el.innerHTML=`${grid}<svg class="graph" viewBox="0 0 1000 200" preserveAspectRatio="none">
    <defs><linearGradient id="wash" x2="0" y2="1"><stop stop-color="#31ab8c" stop-opacity=".35"/><stop offset="1" stop-color="#31ab8c" stop-opacity=".025"/></linearGradient></defs>${shapes}</svg>
    ${overview?`<button class="pin" data-time="${peak.t}" style="left:${px}%;top:${100-peak.cpu}%">${pct(peak.cpu)}</button>`:''}
    <div class="cursor" style="left:${point/10}%;--pos:${100-(replay?s.cpu:base[at])}%"></div>
    <div class="axis">${labels}</div><div class="tip" hidden></div>`
}
function showRanking(s) {
  $('#stamp').textContent='Top 5  ·  '+time(s.t)
  $('#rank').innerHTML=`<div class="rank-row labels"><span>进程名称</span><span>PID</span><span>区间趋势</span><span>CPU ↓</span><span></span></div>`+order(s).map(i=>
    `<button class="rank-row" data-info="${i}">${appName(i)}<span>${apps[i][1]}</span>${spark(samples.map(p=>p.values[i]),replay?'#bb582b':'#16856e')}<strong>${pct(s.values[i])}</strong>${icon('chevron-right')}</button>`).join('')
  $('#peaks').innerHTML=peaks.slice(0,overview?3:5).map(p=>`<button data-time="${p.t}" class="${selected===p.t?'active':''}">${overview?icon('history'):appName(order(p)[0])}<span>${time(p.t)}</span><strong>${pct(p.cpu)}</strong></button>`).join('')
  mountIcons($('#rank'))
  mountIcons($('#peaks'))
}
function showCompare(s) {
  $('#choices').innerHTML=apps.map(([name,pid,,color],i)=>`<button data-focus="${i}" aria-pressed="${i===focus}" style="--key:${color}">${appName(i)}<strong>${pct(s.values[i])}</strong><span>PID ${pid}</span></button>`).join('')
  const bins=Math.min(60,span)
  $('#heat').innerHTML=apps.map(([name,,,c],i)=>{
    const cells=Array.from({length:bins},(_,j)=>{
      const group=samples.slice(j*span/bins,(j+1)*span/bins)
      const p=maxBy(group,p=>p.values[i])
      const on=group.some(v=>v===s)
      return `<button data-time="${p.t}" data-owner="${i}" title="${name} · ${time(p.t)} · ${pct(p.values[i])}" class="${on?'chosen':''}" style="--power:${Math.min(100,8+Math.sqrt(p.values[i]/40)*92)}%"></button>`
    }).join('')
    return `<div style="--key:${c}" class="${focus!==null&&focus!==i?'dim':''}"><button data-focus="${i}">${name}</button>${cells}</div>`
  }).join('')
  $('#heat').insertAdjacentHTML('beforeend',`<p><span>${time(samples[0].t)}</span>每格 ${span/bins} 秒内最高值<span>${time(end)}</span></p>`)
}
function render() {
  const s=current()
  const live=selected===null
  $('#mode').textContent=live?'实时':'已锁定'
  $('time').textContent=time(s.t)
  $('.status').classList.toggle('paused',!live)
  const toggle=$('#toggle')
  if(toggle.dataset.live!==String(live)){
    toggle.dataset.live=live
    toggle.innerHTML=live?icon('pause')+'暂停':icon('play')+'回到实时'
    mountIcons(toggle)
  }
  document.querySelectorAll('[data-range]').forEach(b=>b.setAttribute('aria-pressed',Number(b.dataset.range)===span))
  $('#count').textContent=span+' 个样本'
  drawChart(s)
  if(hoverPoint) showTip(hoverPoint)
  if(overview) showGauge(s)
  else {
    const value = p=>replay?p.cpu:focus===null?p.values.reduce((a,b)=>a+b):p.values[focus]
    const label=replay?'整机 CPU':focus===null?'Top 5 合计':apps[focus][0]
    $('#readout').innerHTML=`<div><strong>${value(s).toFixed(1)}<sub>%</sub></strong>${label}</div><div>区间平均 <b>${pct(avg(samples.map(value)))}</b></div><div>区间最高 <b>${pct(value(maxBy(samples,value)))}</b></div>`
  }
  if(compare) showCompare(s)
  else showRanking(s)
  if(replay) {
    $('#position').textContent=time(s.t)
    $('[data-act="prev"]').disabled=s===samples[0]
    $('[data-act="next"]').disabled=s===samples.at(-1)
  }
}
function lock(t) {
  selected=Math.min(end,Math.max(samples[0].t,t))
  render()
}
function detail(i) {
  const p=maxBy(samples,s=>s.values[i])
  const d=$('dialog')
  d.innerHTML=`<div class="row"><h2 id="details">${appName(i)}</h2><button data-act="close">关闭</button></div>
    <p>${apps[i][2]} · PID ${apps[i][1]}</p>${spark(samples.map(s=>s.values[i]),'var(--accent)')}
    <p>区间平均 <b>${pct(avg(samples.map(s=>s.values[i])))}</b></p>
    <p>最高占用 <b>${pct(p.values[i])}</b></p>
    <button class="primary" data-time="${p.t}">定位到 ${time(p.t)} ${icon('arrow-right')}</button>`
  mountIcons(d)
  d.showModal()
}
document.addEventListener('click',e=>{
  const b=e.target.closest('button')
  if(!b) return
  const {act,range,time:t,info,owner,focus:id}=b.dataset
  if(act==='export') return download()
  if(act==='close') return $('dialog').close()
  if(info!==undefined) return detail(+info)
  if(t!==undefined) {
    if(owner!==undefined) focus=+owner
    $('dialog').close()
    return lock(+t)
  }
  if(range) {
    span=+range
    collect()
    if(selected!==null && selected<samples[0].t) selected=peaks[0].t
  }
  if(id!==undefined) focus=focus===+id?null:+id
  if(act==='all') focus=null
  if(act==='prev'||act==='next') return lock(current().t+(act==='prev'?-1:1))
  if(act==='toggle') {
    if(selected===null) return lock(end)
    selected=null
    end=Math.floor(Date.now()/1000)
    collect()
  }
  render()
})
const chart=$('#plot')
function locate(e) {
  const box=chart.getBoundingClientRect()
  return samples[Math.max(0,Math.min(span-1,Math.round((e.clientX-box.left)/box.width*(span-1))))]
}
let hoverPoint=null
let dragging=false
chart.onpointerdown=e=>{
  if(e.button!==0 || e.target.closest('button')) return
  chart.setPointerCapture(e.pointerId)
  dragging=true
  lock(locate(e).t)
}
chart.onlostpointercapture=()=>{dragging=false}
function showTip(e) {
  const p=locate(e)
  const tip=$('.tip')
  tip.hidden=false
  tip.style.left=(p.t-samples[0].t)*100/(span-1)+'%'
  tip.dataset.side=p.t>end-span/2?'left':'right'
  const v=compare?(focus===null?p.values.reduce((a,b)=>a+b):p.values[focus]):p.cpu
  tip.innerHTML=`<span>${time(p.t)} <b>${pct(v)}</b></span>`
}
chart.onpointermove=e=>{
  hoverPoint={clientX:e.clientX}
  if(dragging && locate(e).t!==selected) lock(locate(e).t)
  else showTip(e)
}
chart.onpointerleave=()=>{
  hoverPoint=null
  $('.tip').hidden=true
}
chart.onkeydown=e=>{
  if(['ArrowLeft','ArrowRight','Enter'].includes(e.key)){
    e.preventDefault()
    lock(current().t+(e.key==='Enter'?0:e.key==='ArrowLeft'?-1:1))
  }
}
render()
setInterval(()=>{
  if(selected!==null||document.hidden||$('dialog').open) return
  end=Math.floor(Date.now()/1000)
  collect()
  render()
},1000)
