const wave=$('#wave')

const colors=['#74b5ff','#a5a2ff','#f4b575','#e299bd','#67cbb6']
const resources=[
  ['CPU','cpu','cpu','%',100],
  ['GPU','monitor','GPUPercent','%',100],
  [tr('内存'),'layers','memory','%',100],
  [tr('磁盘读取'),'folder','ReadBPS','B/s'],
  [tr('磁盘写入'),'folder','WriteBPS','B/s'],
  [tr('网络下载'),'download','ReceiveBPS','B/s'],
  [tr('网络上传'),'activity','SendBPS','B/s'],
  [tr('GPU 温度'),'timer','TemperatureC','°C'],
  [tr('GPU 功耗'),'audio-lines','PowerW','W'],
  [tr('CPU 功耗'),'cpu','PackagePowerW','W'],
  [tr('热区温度'),'timer','ThermalZoneC','°C']
]
const labels=[tr('区间平均'),tr('定位最高值'),tr('进程数'),tr('线程数')]
const metrics=[...document.querySelectorAll('#summary button')]
const valid=Number.isFinite
const percent=p=>p?.Valid?p.Value:null
const resourceButtons=[]
let frames=[],visible=[],index=0,span=300,rank=watched.length?'watch':'cpu'
let paused=false,chosen=0,hover=null,drag=false,peak=0,scale=100
let session='',connected=false

let pageMotion
function switchResource(next){
  if(index===next)return
  const direction=next>index?1:-1
  index=next
  unpin()
  cancelPreview()
  render()
  pageMotion?.forEach(animation=>animation.cancel())
  if(matchMedia('(prefers-reduced-motion: reduce)').matches)return
  // Move the content in sidebar order. The window chrome stays anchored.
  pageMotion=['header h1','.instrument','.matrix'].map((selector,i)=>
    $(selector).animate([
      {opacity:.18,transform:'translateY('+direction*(8+i*4)+'px)'},
      {opacity:1,transform:'translateY(0)'}
    ],{id:'resource',duration:290,delay:i*27,fill:'backwards',easing:'cubic-bezier(.2,.8,.22,1)'}))
}
for(const [i,[name,glyph]] of resources.entries()){
  const b=document.createElement('button')
  b.hidden=window.hostOS!=='windows'&&(i===1||i>=7)
  b.innerHTML=icon(glyph)+'<span>'+name+'</span><b>—</b>'
  b.style.setProperty('--key',colors[i%5])
  b.onclick=()=>switchResource(i)
  $('#resources').append(b)
  resourceButtons.push(b)
}
metrics.forEach((b,i)=>{
  b.setAttribute('aria-label',labels[i])
  b.insertAdjacentHTML('beforeend','<span class="metric-tip"><span>'+labels[i]+'<small></small></span><svg viewBox="0 0 300 28" preserveAspectRatio="none"></svg></span>')
  b.setAttribute('aria-pressed','false')
  b.onclick=()=>{
    const pin=!b.classList.contains('pinned')
    unpin()
    if(pin){
      b.classList.add('pinned')
      b.setAttribute('aria-pressed','true')
      if(i===1 && peak>=0)lock(peak)
    }
  }
})
function unpin(){
  for(const b of metrics){
    b.classList.remove('pinned')
    b.setAttribute('aria-pressed','false')
  }
}
document.addEventListener('pointerdown',e=>{if(!e.target.closest('#summary'))unpin()})
function metricCards(series){
  metrics.forEach((b,i)=>{
    const values=i<2?series:visible.map(s=>s.ProcessesUnavailable?null:i===2?s.Processes:s.Threads)
    const data=values.filter(valid)
    const min=Math.min(...data),max=Math.max(...data)
    const summary=i===0?resources[index][0]:i===1&&peak>=0?clock(visible[peak]):min+' – '+max
    b.querySelector('small').textContent=data.length?summary:'—'
    const points=values.map(v=>valid(v)?v-min:null)
    b.querySelector('.metric-tip svg').innerHTML=plot(points,Math.max(.001,max-min),i===1?'var(--orange)':'var(--accent)')
  })
}
mountIcons()
setFace(face)
const getValue=(s,i=index)=>{
  const key=resources[i][2]
  if(key==='cpu') return percent(s.Host)
  const r=s.Resources
  if(key==='memory') return r?.MemoryTotal?100*r.MemoryUsed/r.MemoryTotal:null
  return r?.[key]??null
}
function parts(n,i=index){
  if(!valid(n)) return ['—','']
  const unit=resources[i][3]
  if(unit==='B/s'){
    const level=Math.min(3,Math.floor(Math.log(Math.max(n,1))/Math.log(1024)))
    const value=n/1024**level
    return [value.toFixed(value>=100||!level?0:1),['B/s','KiB/s','MiB/s','GiB/s'][level]]
  }
  return [n.toFixed(unit==='°C'?0:1),unit]
}
const format=(n,i)=>parts(n,i).join('')
const clock=s=>time(s.UnixMS/1000)
const gib=n=>(n/2**30).toFixed(1)+' GiB'
const cpuText=p=>p?.Valid?p.Value.toFixed(2)+'%':'—'
function plot(values,max,color,large=false){
  const width=large?1000:300,height=large?200:28
  const step=width/Math.max(1,values.length-1)
  let line='',fill='',previous=false
  values.forEach((v,i)=>{
    if(!valid(v)){previous=false;return}
    const x=(step*i).toFixed(2)
    const y=(height-height*v/max).toFixed(2)
    line+=(previous?'L':'M')+x+' '+y
    if(!previous) fill+='M'+x+' '+height
    fill+='L'+x+' '+y
    if(!valid(values[i+1])){
      fill+='L'+x+' '+height+'Z'
      if(!previous) line+='h0.1'
    }
    previous=true
  })
  return `<path d="${fill}" fill="${color}" opacity=".12"/><path d="${line}" fill="none" stroke="${color}" stroke-width="${large?2:1.5}" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>`
}
function ranking(s){
  if(rank==='watch')return watched.map(t=>({...t,...s.Watch?.[watchKey(t)]}))
  if(rank==='cpu' && s.Resources?.ProcessTop)return s.Resources.ProcessTop
  if(rank==='thread')return s.Resources?.ThreadTop
  if(rank==='memory')return s.Resources?.MemoryTop
  return s.RankingValid?s.Top:null
}
function rowValue(row){
  if(!row)return null
  if(rank==='thread'||rank==='watch'||typeof row.CPU==='number')return row.CPU
  if(rank==='memory')return row.Bytes/2**20
  return percent(row.CPU)
}
function showRows(s){
  const root=$('#rows')
  const changed=root.dataset.rank!==rank
  if(changed||rank==='quality'){root.replaceChildren();root.scrollTop=0}
  if(changed)root.dataset.rank=rank
  root.classList.toggle('quality',rank==='quality')
  if(rank==='quality'){
    const diagnostics=[
      [tr('新增进程'),s.New],[tr('无效进程'),s.Invalid],[tr('跳过采样'),s.Skipped],
      [tr('采样缺口'),s.Gap?tr('有'):tr('无')],[tr('进程归因'),cpuText(s.Accounted)],[tr('未归因 CPU'),cpuText(s.Unexplained)],
      [tr('CPU 采集'),s.CaptureUS+' µs'],[tr('扩展采集'),s.Resources?s.Resources.CaptureUS+' µs':'—'],
      [tr('进程榜'),s.RankingValid?tr('有效'):tr('不可用')],[tr('采集源'),s.Source],
      [tr('区间缺口'),visible.filter(f=>f.Gap).length],[tr('无效 CPU 样本'),visible.filter(f=>!f.Host.Valid).length]
    ]
    for(const [key,val] of diagnostics){
      const item=document.createElement('div')
      item.textContent=key
      const b=document.createElement('b')
      b.textContent=val
      item.append(b)
      root.append(item)
    }
    return
  }
  const rows=ranking(s)
  if(!rows?.length){
    root.textContent=rows?tr('当前没有上榜记录'):tr('本次采样不可用')
    return
  }
  const maximum=Math.max(.001,...rows.map(rowValue).filter(valid))
  const motion=!changed && !paused && !matchMedia('(prefers-reduced-motion: reduce)').matches
  const prior=new Map([...root.children].map(node=>[node.dataset.key,{node,y:node.offsetTop}]))
  if(!prior.size)root.replaceChildren()
  const next=rows.map((row,i)=>{
    const key=rank==='watch'?watchKey(row):[row.PID,row.TID,row.Created].join(':')
    const old=prior.get(key)
    prior.delete(key)
    const item=old?.node||document.createElement('div')
    if(!old){
      item.className='entry'
      item.dataset.key=key
      const seed=row.TID||row.PID||i
      item.style.setProperty('--key',colors[seed%colors.length])
      item.innerHTML='<div class="name"><u></u><span></span></div><small></small><div class="rank-meter"><div></div></div><strong></strong>'
      item.querySelector('.name span').textContent=row.Name||'PID '+row.PID
      item.querySelector('.rank-meter').title=tr('相对于当前榜首')
    }
    const detail=row.PID?'PID '+row.PID+(row.TID?' · TID '+row.TID:''):tr('应用')+(row.Count?' · '+row.Count:'')
    item.querySelector('small').textContent=detail
    item.title=(row.Name||'')+' · '+detail+(row.PID?tr(' · 创建标识 ')+row.Created:'')
    const v=rowValue(row)
    item.querySelector('.rank-meter div').style.transform='scaleX('+(valid(v)?v/maximum:0)+')'
    item.querySelector('strong').textContent=!valid(v)?(row.Count===0?tr('已退出'):'—'):rank==='memory'?v.toFixed(1)+' MiB':v.toFixed(row.TID?3:2)+'%'
    return {item,y:old?.y}
  })
  for(const {node} of prior.values())node.remove()
  next.forEach(({item},i)=>{if(root.children[i]!==item)root.insertBefore(item,root.children[i]||null)})
  if(!motion)return
  for(const {item,y} of next){
    const dy=y===undefined?12:y-item.offsetTop
    if(!dy)continue
    item.getAnimations().forEach(a=>a.cancel())
    item.animate([
      {transform:'translateY('+dy+'px)',opacity:y===undefined?0:1},
      {transform:'translateY('+(-Math.sign(dy)*1.5)+'px)',opacity:1,offset:.78},
      {transform:'translateY(0)',opacity:1}
    ],{id:'reorder',duration:420,easing:'cubic-bezier(.22,.7,.28,1)'})
  }
}
function readout(){
  if(!visible.length)return
  const at=hover??chosen
  const s=visible[at]
  const r=s.Resources
  const n=getValue(s)
  const [digits,unit]=parts(n)
  const color=colors[index%5]
  const percentOfScale=valid(n)?n*100/scale:0
  dial.style.setProperty('--dial',color)
  dial.dataset.wide=unit!=='%'
  const values=s.Top.map(p=>percent(p.CPU)??0)
  paintFace({values,cpu:n??0},percentOfScale,index===0?null:index%5,false,colors)
  $('#dial strong').innerHTML=digits+'<sub>'+unit+'</sub>'
  $('#dial span').textContent=valid(n)?'':tr('不可用')
  resourceButtons.forEach((b,i)=>b.querySelector('b').textContent=format(getValue(s,i),i))
  $('#processes b').textContent=s.ProcessesUnavailable?'—':s.Processes
  $('#threads b').textContent=s.ProcessesUnavailable?'—':s.Threads.toLocaleString('en-US')
  $('#back').disabled=at===0
  $('#forward').disabled=at===visible.length-1
  const pos=at*100/Math.max(1,visible.length-1)
  wave.style.setProperty('--at',pos+'%')
  wave.style.setProperty('--height',100-percentOfScale+'%')
  wave.querySelector('.marker').hidden=!valid(n)
  wave.setAttribute('aria-valuenow',at)
  wave.setAttribute('aria-valuetext',clock(s)+' '+format(n))
  const bubble=$('#bubble')
  bubble.hidden=!paused && hover===null
  const rect=wave.getBoundingClientRect()
  bubble.style.left=Math.max(49,Math.min(innerWidth-49,rect.left+rect.width*pos/100))+'px'
  bubble.style.top=Math.max(6,rect.top-32)+'px'
  bubble.textContent=clock(s)
  const gpu=index===1||index===7||index===8
  let context=gpu?r?.GPUName:index===2&&r?.MemoryTotal?gib(r.MemoryUsed)+' / '+gib(r.MemoryTotal):''
  if(index===9) context='CPU Package 0'
  if(index===10) context=tr('ACPI 最高热区')
  if(resources[index][3]==='B/s'||index>=7) context=(context?context+' · ':'')+tr('满刻度 ')+format(scale)
  $('.ticks span:nth-child(2)').textContent=context||''
}
function render(){
  if(!frames.length)return
  const last=frames.at(-1)
  visible=frames.filter(f=>last.ElapsedNS-f.ElapsedNS<span*1e9)
  chosen=paused?Math.min(chosen,visible.length-1):visible.length-1
  hover=null
  const series=visible.map(f=>getValue(f))
  const data=series.filter(valid)
  const maximum=Math.max(...data)
  peak=series.lastIndexOf(maximum)
  scale=resources[index][4]||Math.max(1,maximum)
  const color=colors[index%5]
  wave.style.setProperty('--accent',color)
  wave.querySelector('svg').innerHTML=plot(series,scale,color,true)
  wave.setAttribute('aria-valuemax',visible.length-1)
  wave.setAttribute('aria-label',resources[index][0]+tr(' 时间轴'))
  $('#title').textContent=resources[index][0]
  const pageTitle='Mimo · '+resources[index][0]
  if(document.title!==pageTitle)document.title=pageTitle
  $('.ticks span').textContent='−'+Math.round((last.ElapsedNS-visible[0].ElapsedNS)/1e9)+' s'
  $('.ticks span:last-child').textContent='0'
  $('#average b').textContent=data.length?format(avg(data)):'—'
  $('#highest b').textContent=format(maximum)
  $('#highest').disabled=peak<0
  metricCards(series)
  document.body.classList.toggle('locked',paused)
  $('#play').title=paused?tr('回到实时'):tr('暂停')
  $('#play').setAttribute('aria-label',$('#play').title)
  resourceButtons.forEach((b,i)=>b.setAttribute('aria-pressed',i===index))
  document.querySelectorAll('[data-range]').forEach(b=>b.setAttribute('aria-pressed',+b.dataset.range===span))
  document.querySelectorAll('[data-rank]').forEach(b=>b.setAttribute('aria-pressed',b.dataset.rank===rank))
  readout()
  showRows(visible[chosen])
}
function lock(at){
  if(!visible.length)return
  chosen=Math.max(0,Math.min(visible.length-1,at))
  paused=true
  render()
}
function resume(){
  paused=false
  render()
  poll()
}
function locate(e){
  const rect=wave.getBoundingClientRect()
  return Math.max(0,Math.min(visible.length-1,Math.round((visible.length-1)*(e.clientX-rect.left)/rect.width)))
}
let pendingMove=0
function cancelPreview(){
  cancelAnimationFrame(pendingMove)
  pendingMove=0
  hover=null
}
wave.onpointerdown=e=>{
  if(!visible.length||e.button!==0)return
  cancelPreview()
  wave.setPointerCapture(e.pointerId)
  drag=true
  hover=locate(e)
  readout()
}
wave.onpointerup=e=>{
  if(!drag)return
  drag=false
  cancelPreview()
  lock(locate(e))
}
wave.onlostpointercapture=()=>{
  if(drag){drag=false;cancelPreview();readout()}
}
wave.onpointermove=e=>{
  if(!visible.length)return
  const at=locate(e)
  if(hover===at)return
  hover=at
  if(!pendingMove)pendingMove=requestAnimationFrame(()=>{
    pendingMove=0
    readout()
  })
}
wave.onpointerleave=()=>{if(!drag){cancelPreview();readout()}}
wave.onkeydown=e=>{
  if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){
    e.preventDefault()
    lock(({ArrowLeft:chosen-1,ArrowRight:chosen+1,Home:0,End:visible.length-1})[e.key])
  }
}
$('#play').onclick=()=>paused?resume():lock(chosen)
$('#back').onclick=()=>lock(chosen-1)
$('#forward').onclick=()=>lock(chosen+1)
faceButtons.forEach(b=>b.onclick=()=>{setFace(b.dataset.face);readout()})
document.querySelectorAll('[data-rank]').forEach(b=>b.onclick=()=>{rank=b.dataset.rank;render()})
document.querySelectorAll('[data-range]').forEach(b=>b.onclick=()=>{
  const seq=visible[chosen]?.Sequence
  span=+b.dataset.range
  render()
  if(paused)lock(Math.max(0,visible.findIndex(s=>s.Sequence===seq)))
})
$('#export').onclick=()=>{
  if(!visible.length)return
  const a=document.createElement('a')
  const payload=JSON.stringify({Version:1,Session:session,Samples:visible})
  a.href=URL.createObjectURL(new Blob([payload],{type:'application/json'}))
  a.download='Mimo-'+visible.at(-1).UnixMS+'.json'
  a.click()
  setTimeout(()=>URL.revokeObjectURL(a.href),2000)
}
document.onkeydown=e=>{
  if(e.key!=='Escape'||$('dialog').open)return
  if($('#summary .pinned'))unpin()
  else resume()
}
window.addEventListener('resize',readout)
window.addEventListener('scroll',()=>{if(visible.length && !$('#bubble').hidden)$('#bubble').style.top=Math.max(6,wave.getBoundingClientRect().top-32)+'px'})
let busy=false
const bootTime=performance.now()
let finishing=false
function finishBoot(){
  if(finishing)return
  finishing=true
  clearTimeout(bootTimeout)
  const loader=$('#loader')
  setTimeout(()=>{
    loader.classList.add('ready')
    setTimeout(()=>loader.remove(),200)
  },Math.max(0,660-(performance.now()-bootTime)))
}
const bootTimeout=setTimeout(finishBoot,4000)
async function poll(){
  if(busy||paused||document.hidden||hover!==null||$('dialog').open)return
  busy=true
  try{
    const after=frames.at(-1)?.Sequence??0
    const targets=watched
    const res=await fetch('/api/samples?after='+after,{signal:AbortSignal.timeout(4000),
      ...(targets.length?{method:'POST',body:JSON.stringify(targets)}:{})})
    if(!res.ok)throw Error()
    const {Started,Status:status,Samples:batch,Watch}=await res.json()
    if(paused||hover!==null||$('dialog').open)return
    if(!status.Running)throw Error()
    if(session && (session!==Started||status.Sequence<after)){
      frames=[]
      visible=[]
      session=''
      return
    }
    session=Started
    connected=true

    $('#signal').title=tr('每秒采样')
    if(batch?.length){
      finishBoot()
      if(Watch)batch.at(-1).Watch=Object.fromEntries(targets.map((t,i)=>[watchKey(t),Watch[i]]))
      frames=frames.concat(batch).slice(-300)
      render()
    }
    $('#notice').hidden=!!frames.length
    $('#notice').textContent=tr('等待首个采样…')
  }catch{
    finishBoot()
    connected=false

    $('#notice').hidden=false
    $('#notice').textContent=tr('采集器连接中断，正在重试')
  }finally{
    document.body.classList.toggle('offline',!connected)
    busy=false
  }
}
document.addEventListener('visibilitychange',poll)
poll()
setInterval(poll,1000)
