const wave = $('#wave')
const colors = ['#69b4ff','#a5a2ff','#f4b575','#e299bd','#67cbb6']
let stacked = false
let blocks = true
let preview = null
let dragging = null
$('#logo').innerHTML = logo
$('#events').innerHTML = [0,1,2].map(i=>`<button data-peak="${i}"></button>`).join('')
$('#rows').innerHTML = apps.map(([name,pid],i)=>`
  <div class="lane" style="--key:${colors[i]}">
    <button data-app="${i}" title="${name} · PID ${pid}">${appName(i)}<strong></strong></button>
    <div class="timeline strip" data-i="${i}" role="slider" tabindex="0" aria-label="${name} 时间轴">
      <div class="marks"></div><div class="marker"></div>
    </div>
  </div>`).join('')
mountIcons()
const lanes = [...document.querySelectorAll('.lane')]
const tracks = [...document.querySelectorAll('.timeline')]
setFace(face)
const metrics=[...document.querySelectorAll('#summary button')]
for(const metric of metrics){
  const tip=document.createElement('span')
  tip.className='metric-tip'
  tip.setAttribute('aria-hidden','true')
  metric.append(tip)
  metric.addEventListener('click',()=>{
    if(metric.id==='highest') return
    const pin=!metric.classList.contains('pinned')
    metrics.forEach(el=>el.classList.remove('pinned'))
    metric.classList.toggle('pinned',pin)
  })
}
document.addEventListener('pointerdown',e=>{
  metrics.forEach(el=>{if(!el.contains(e.target)) el.classList.remove('pinned')})
})
function updateMetrics(){
  for(const el of metrics){
    const key=el.id==='average'||el.id==='highest'?'cpu':el.id
    const line=samples.map(s=>s[key])
    const text=el.id==='highest'?time(peaks[0].t):el.id==='average'?span/60+' min':Math.min(...line)+' – '+Math.max(...line)
    el.querySelector('.metric-tip').innerHTML=`<span>${el.dataset.tip}<small>${text}</small></span>${spark(line,el.id==='highest'?'var(--orange)':'var(--accent)')}`
  }
}
function value(p){
  if(focus!==null) return p.values[focus]
  return stacked?p.values.reduce((a,b)=>a+b,0):p.cpu
}
function drawWave(){
  const x=i=>1000*i/(span-1)
  const y=v=>200-v*2
  let svg=''
  if(stacked && focus===null){
    let base=samples.map(()=>0)
    apps.forEach((app,i)=>{
      const top=samples.map((p,j)=>base[j]+p.values[i])
      const points=top.map((v,j)=>x(j)+','+y(v))
      const bottom=base.map((v,j)=>x(j)+','+y(v)).reverse()
      svg+=`<polygon points="${points.join(' ')} ${bottom.join(' ')}" fill="${colors[i]}" opacity=".82"/>`
      base=top
    })
  }else{
    const color=focus===null?'var(--accent)':colors[focus]
    const line=samples.map((p,i)=>x(i)+','+y(value(p))).join(' ')
    svg+=`<defs><linearGradient id="fade" x2="0" y2="1"><stop stop-color="${color}" stop-opacity=".24"/><stop offset="1" stop-color="${color}" stop-opacity=".015"/></linearGradient></defs>
      <polygon points="0,200 ${line} 1000,200" fill="url(#fade)"/>`
    const bars=samples.map((p,i)=>`M${x(i)} 200V${y(value(p))}`).join('')
    svg+=`<path d="${bars}" stroke="${color}" opacity=".28" stroke-width="${Math.min(6,520/span)}"/>
      <polyline points="${line}" fill="none" stroke="${color}" stroke-width="1.9" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>`
  }
  wave.querySelector('svg').innerHTML=svg
  wave.querySelectorAll('.peak').forEach(node=>node.remove())
  if(!stacked && focus===null) for(const p of peaks.slice(0,3)){
    const spot=document.createElement('button')
    spot.className='peak'
    spot.dataset.at=p.t
    spot.style.left=(p.t-samples[0].t)*100/(span-1)+'%'
    spot.style.top=100-p.cpu+'%'
    spot.setAttribute('aria-label',time(p.t)+' · '+pct(p.cpu))
    wave.append(spot)
  }
}
function drawStrips(){
  const count=Math.min(span,window.innerWidth<680?36:72)
  lanes.forEach((lane,i)=>{
    const marks=lane.querySelector('.marks')
    if(!blocks){
      marks.innerHTML=spark(samples.map(p=>p.values[i]),colors[i])
      return
    }
    if(marks.childElementCount!==count) marks.innerHTML='<u></u>'.repeat(count)
    for(let j=0;j<count;j++){
      const group=samples.slice(Math.floor(j*span/count),Math.floor((j+1)*span/count))
      const max=Math.max(...group.map(p=>p.values[i]))
      const intensity=Math.min(98,5+Math.sqrt(max/50)*93)
      marks.children[j].style.setProperty('--heat',intensity.toFixed(1)+'%')
    }
  })
}
function readout(){
  const s=preview??current()
  const v=value(s)
  const color=focus===null?'var(--accent)':colors[focus]
  dial.style.setProperty('--dial',color)
  paintFace(s,v,focus,stacked,colors)
  $('#dial strong').innerHTML=v.toFixed(1)+'<sub>%</sub>'
  $('#dial span').textContent=focus!==null?apps[focus][0]:stacked?'Top 5':''
  const x=100*(s.t-samples[0].t)/(span-1)
  document.body.style.setProperty('--at',x+'%')
  wave.style.setProperty('--height',100-v+'%')
  for(const el of tracks){
    el.setAttribute('aria-valuemax',span-1)
    el.setAttribute('aria-valuenow',s.t-samples[0].t)
    el.setAttribute('aria-valuetext',time(s.t)+' '+pct(el===wave?v:s.values[+el.dataset.i]))
  }
  lanes.forEach((el,i)=>{
    el.querySelector('strong').textContent=pct(s.values[i])
    el.classList.toggle('dim',focus!==null&&focus!==i)
    el.querySelector('button').setAttribute('aria-pressed',focus===i)
  })
  $('#processes b').textContent=s.processes
  $('#threads b').textContent=s.threads.toLocaleString('en-US')
  const bubble=$('#bubble')
  bubble.hidden=!preview && selected===null
  if(!bubble.hidden){
    bubble.textContent=time(s.t)
    const box=wave.getBoundingClientRect()
    bubble.style.left=Math.min(innerWidth-49,Math.max(49,box.left+box.width*x/100))+'px'
    bubble.style.top=Math.max(6,box.top-33)+'px'
  }
}
function render(){
  const live=selected===null
  document.body.classList.toggle('locked',!live)
  $('#signal').title=live?'实时采样':'已暂停'
  $('#signal').setAttribute('aria-label',$('#signal').title)
  $('#play').title=live?'暂停':'回到实时'
  $('#play').setAttribute('aria-label',$('#play').title)
  $('#back').disabled=current()===samples[0]
  $('#forward').disabled=current()===samples.at(-1)
  const view=stacked?'stack':live?'host':'past'
  document.querySelectorAll('[data-view]').forEach(el=>el.setAttribute('aria-pressed',el.dataset.view===view))
  document.querySelectorAll('[data-range]').forEach(el=>el.setAttribute('aria-pressed',+el.dataset.range===span))
  document.querySelectorAll('[data-style]').forEach(el=>el.setAttribute('aria-pressed',(el.dataset.style==='blocks')===blocks))
  document.querySelectorAll('[data-peak]').forEach((el,i)=>{
    const p=peaks[i]
    const k=order(p)[0]
    el.title=time(p.t)+' · '+apps[k][0]
    el.innerHTML=appName(k)+'<strong>'+pct(p.cpu)+'</strong>'
    el.setAttribute('aria-pressed',selected===p.t)
  })
  $('.ticks span').textContent='−'+span/60+' min'
  $('.ticks span:last-child').textContent='0'
  $('#average b').textContent=pct(avg(samples.map(p=>p.cpu)))
  $('#highest b').textContent=pct(peaks[0].cpu)
  updateMetrics()
  drawWave()
  drawStrips()
  readout()
}
function resume(){
  selected=null
  end=Math.floor(Date.now()/1000)
  collect()
}
function lock(t){
  preview=null
  selected=Math.max(samples[0].t,Math.min(t,end))
  render()
}
function jump(p){
  stacked=false
  focus=null
  lock(p.t)
}
document.addEventListener('click',e=>{
  const b=e.target.closest('button')
  if(!b) return
  const {view,range,style,app,peak,at}=b.dataset
  preview=null
  if(b.dataset.face){
    setFace(b.dataset.face)
    readout()
    const url=new URL(location.href)
    url.searchParams.set('face',face)
    history.replaceState(null,'',url)
    return
  }
  if(b.id==='export') return download()
  if(b.id==='back') return lock(current().t-1)
  if(b.id==='forward') return lock(current().t+1)
  if(b.id==='highest'||view==='past') return jump(peaks[0])
  if(at) return jump(sample(+at))
  if(peak!==undefined) return jump(peaks[+peak])
  if(view){
    focus=null
    stacked=view==='stack'
    if(!stacked) resume()
  }
  if(b.id==='play'){
    if(selected===null) return lock(end)
    resume()
  }
  if(app!==undefined){
    focus=focus===+app?null:+app
    stacked=true
  }
  if(range){
    span=+range
    collect()
    if(selected!==null && selected<samples[0].t) selected=peaks[0].t
  }
  if(style) blocks=style==='blocks'
  render()
})
for(const el of tracks){
  function locate(e){
    const box=el.getBoundingClientRect()
    const ratio=Math.max(0,Math.min(1,(e.clientX-box.left)/box.width))
    return samples[Math.round(ratio*(span-1))]
  }
  el.onpointerdown=e=>{
    if(e.button!==0||e.target.closest('button')) return
    dragging=el
    el.setPointerCapture(e.pointerId)
    lock(locate(e).t)
  }
  el.onpointermove=e=>{
    const p=locate(e)
    if(dragging){
      selected=p.t
      $('#back').disabled=p===samples[0]
      $('#forward').disabled=p===samples.at(-1)
    }else preview=p
    readout()
  }
  el.onlostpointercapture=()=>{
    dragging=null
    render()
  }
  el.onpointerleave=()=>{
    preview=null
    readout()
  }
  el.onkeydown=e=>{
    if(!['ArrowLeft','ArrowRight','Home','End','Enter',' '].includes(e.key)) return
    e.preventDefault()
    const t=current().t
    lock(({ArrowLeft:t-1,ArrowRight:t+1,Home:samples[0].t,End:end})[e.key]??t)
  }
}
window.addEventListener('resize',render)
window.addEventListener('scroll',readout,{passive:true})
document.addEventListener('keydown',e=>{
  if(e.key==='Escape'){
    metrics.forEach(el=>el.classList.remove('pinned'))
    preview=null
    focus=null
    resume()
    render()
  }
})
render()
setInterval(()=>{
  if(document.hidden||selected!==null||preview) return
  resume()
  render()
},1000)
