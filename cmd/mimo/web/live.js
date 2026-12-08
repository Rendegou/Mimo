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
const metrics=['#average','#highest','#processes','#threads'].map($)
const historyLimit=Math.max(60,Number(window.historyLimit)||300)
const valid=Number.isFinite
const percent=p=>p?.Valid?p.Value:null
const resourceButtons=[]
let frames=[],visible=[],index=0,span=Math.min(300,historyLimit),rank=watched.length?'watch':'cpu'
let paused=false,chosen=0,hover=null,drag=false,peak=0,scale=100,currentPeaks=[],zoom=null
let lockedSeq=null,lockedFrame=null,lockedExpired=false
let session='',connected=false,renderError=false,gpuSyncError=false
const peaksLayer=wave.querySelector('.peaks-layer')
const vernierRuler=wave.querySelector('.vernier-ruler')
const scrubTether=$('#scrub-tether')
const tetherBeam=scrubTether?.querySelector('.tether-beam')
const tetherPill=scrubTether?.querySelector('.tether-pill')
const tetherScale=scrubTether?.querySelector('.tether-scale')
const tetherTierText=scrubTether?.querySelector('.tether-tier')?.querySelector('b')
const tetherTierSizer=scrubTether?.querySelector('.tether-tier')?.querySelector('.slot-sizer')
const tetherResText=scrubTether?.querySelector('.tether-res')?.querySelector('span')
const peaksToggle=$('#peaks-toggle'),peaksMenu=$('#peaks-menu'),zoomReset=$('#zoom-reset')
const modeBadge=$('#mode-badge'),peakChips=$('#peak-chips'),momentBar=$('#moment-bar'),momentText=$('#moment-text'),resumeLive=$('#resume-live')
const readoutMain=$('#readout-main')
const processDialog=$('#process-detail')
let lastSeries=[]
let timePrecision='ms'
try{
  const savedPrecision=localStorage.getItem('mimo.timePrecision')
  if(savedPrecision==='s'||savedPrecision==='ms')timePrecision=savedPrecision
}catch{}
function getTimePrecision(){return timePrecision}
function setTimePrecision(next){
  if(next!=='s'&&next!=='ms'||next===timePrecision)return
  timePrecision=next
  try{localStorage.setItem('mimo.timePrecision',next)}catch{}
  render(true)
}
function zoomAround(anchorRatio,factor){
  if(frames.length<3)return
  cancelScrubLens()
  const last=frames.at(-1)
  const full=frames.filter(f=>last.ElapsedNS-f.ElapsedNS<span*1e9)
  if(full.length<3)return
  const fullStart=full[0].ElapsedNS,fullEnd=full.at(-1).ElapsedNS
  const fullDur=Math.max(1e9,fullEnd-fullStart)
  const curStart=zoom?zoom.startNS:fullStart
  const curEnd=zoom?zoom.endNS:fullEnd
  const curDur=Math.max(1e9,curEnd-curStart)
  const minDur=Math.min(fullDur,10e9)
  const nextDur=Math.max(minDur,Math.min(fullDur,curDur*factor))
  if(nextDur>=fullDur*0.97){
    if(zoom){zoom=null;render(true)}
    return
  }
  const ratio=Math.max(0,Math.min(1,anchorRatio))
  const anchorNS=curStart+curDur*ratio
  let nextStart=anchorNS-nextDur*ratio
  let nextEnd=nextStart+nextDur
  if(nextStart<fullStart){nextStart=fullStart;nextEnd=fullStart+nextDur}
  if(nextEnd>fullEnd){nextEnd=fullEnd;nextStart=Math.max(fullStart,fullEnd-nextDur)}
  zoom={startNS:nextStart,endNS:nextEnd}
  render(true)
}
function resetZoom(){
  if(!zoom)return
  cancelScrubLens()
  zoom=null
  render(true)
}
if(zoomReset){
  zoomReset.onpointerdown=e=>e.stopPropagation()
  zoomReset.onclick=e=>{e.stopPropagation();resetZoom()}
}
document.querySelectorAll('[data-range]').forEach(b=>{
  const r=+b.dataset.range
  b.hidden=r>historyLimit
})
function agoLabel(seconds){
  const s=Math.max(0,Math.round(seconds))
  if(s<120)return '−'+s+' s'
  const m=Math.floor(s/60),rem=s%60
  return rem?'−'+m+'m '+rem+'s':'−'+m+' m'
}
function bucketMax(values,maxPoints=60){
  if(values.length<=maxPoints)return values
  const out=new Array(maxPoints)
  for(let i=0;i<maxPoints;i++){
    const start=Math.floor(i*values.length/maxPoints)
    const end=Math.max(start+1,Math.floor((i+1)*values.length/maxPoints))
    let best=null
    for(let j=start;j<end;j++){
      const v=values[j]
      if(valid(v)&&(best===null||v>best))best=v
    }
    out[i]=best
  }
  return out
}
function miniPlot(values,max,color){
  const pts=bucketMax(values,60)
  const w=120,h=16,step=w/Math.max(1,pts.length-1)
  let line='',fill='',prev=false
  pts.forEach((v,i)=>{
    if(!valid(v)){prev=false;return}
    const x=(step*i).toFixed(1)
    const y=(h-1-(h-2)*Math.min(1,Math.max(0,v/max))).toFixed(1)
    line+=(prev?'L':'M')+x+' '+y
    if(!prev)fill+='M'+x+' '+h
    fill+='L'+x+' '+y
    if(!valid(pts[i+1])){
      fill+='L'+x+' '+h+'Z'
      if(!prev)line+='h0.1'
    }
    prev=true
  })
  return `<path d="${fill}" fill="${color}" opacity=".14"/><path d="${line}" fill="none" stroke="${color}" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke"/><line class="mini-at" x1="0" y1="0" x2="0" y2="${h}" hidden/>`
}
function peakLeader(frame,metricIndex=index){
  if(!frame)return ''
  if(metricIndex===0)return frame.Top?.[0]?.Name||frame.Resources?.ProcessTop?.[0]?.Name||''
  const r=frame.Resources
  if(!r)return ''
  if(metricIndex===1)return selectedCard(r)?.Top?.[0]?.Name||''
  if(metricIndex===2)return r.MemoryTop?.[0]?.Name||''
  if(metricIndex===3)return r.IOReadTop?.[0]?.Name||''
  if(metricIndex===4)return r.IOWriteTop?.[0]?.Name||''
  if(metricIndex===5)return r.DownloadTop?.[0]?.Name||''
  if(metricIndex===6)return r.UploadTop?.[0]?.Name||''
  return ''
}
function findPeaks(list,series,maxCount=5){
  if(!list.length)return []
  const candidates=[]
  for(let i=0;i<series.length;i++){
    const v=series[i]
    if(!valid(v)||v<=0)continue
    let end=i
    while(end+1<series.length&&series[end+1]===v)end++
    let left=i-1
    while(left>=0&&!valid(series[left]))left--
    let right=end+1
    while(right<series.length&&!valid(series[right]))right++
    const gtLeft=left<0||v>series[left]
    const gtRight=right>=series.length||v>series[right]
    if(gtLeft&&gtRight&&(left>=0||right<series.length)){
      candidates.push({index:end,value:v,frame:list[end]})
    }
    i=end
  }
  if(!candidates.length){
    let best=-1
    for(let i=0;i<series.length;i++){
      if(valid(series[i])&&series[i]>0&&(best<0||series[i]>=series[best]))best=i
    }
    if(best>=0)candidates.push({index:best,value:series[best],frame:list[best]})
  }
  candidates.sort((a,b)=>b.value-a.value||b.index-a.index)
  const minGap=Math.max(4,Math.floor(list.length/25))
  const picked=[]
  for(const item of candidates){
    if(picked.every(p=>Math.abs(p.index-item.index)>=minGap)){
      picked.push(item)
      if(picked.length>=maxCount)break
    }
  }
  return picked
}
function renderSideSparks(){
  resourceButtons.forEach((b,i)=>{
    if(b.hidden)return
    const svg=b.querySelector('.mini-spark')
    if(!svg)return
    const values=visible.map(f=>getValue(f,i))
    const data=values.filter(valid)
    const max=resources[i][4]||Math.max(1,...data)
    svg.innerHTML=data.length?miniPlot(values,max,colors[i%5]):''
  })
}
function renderPeakMarkers(){
  if(peaksToggle)peaksToggle.hidden=!currentPeaks.length
  const activeIndex=hover===null&&paused&&lockedExpired?-1:(hover??chosen)
  if(peaksLayer){
    const denom=Math.max(1,visible.length-1)
    peaksLayer.replaceChildren(...currentPeaks.map(p=>{
      const b=document.createElement('button')
      b.type='button'
      b.className='peak'
      const pos=p.index*100/denom
      const topPct=Math.max(0,Math.min(100,100-p.value*100/scale))
      b.style.left=pos+'%'
      b.style.top=topPct+'%'
      const leader=peakLeader(p.frame)
      const label=clock(p.frame)+' · '+format(p.value)+(leader?' · '+leader:'')
      b.title=label
      b.setAttribute('aria-label',label)
      b.setAttribute('aria-pressed',String(activeIndex===p.index))
      b.onpointerdown=e=>e.stopPropagation()
      b.onclick=()=>lock(p.index)
      return b
    }))
  }
  if(peakChips){
    const chips=currentPeaks.slice(0,3)
    peakChips.hidden=!chips.length
    if(!chips.length){peakChips.replaceChildren();return}
    const labelEl=element('span','peak-chips-label',tr('峰值定位'))
    peakChips.replaceChildren(labelEl,...chips.map(p=>{
      const b=document.createElement('button')
      b.type='button'
      b.className='peak-chip'
      b.dataset.index=String(p.index)
      b.setAttribute('aria-pressed',String(activeIndex===p.index))
      b.textContent=clock(p.frame,false)+' · '+format(p.value)
      const leader=peakLeader(p.frame)
      const tip=clock(p.frame)+' · '+format(p.value)+(leader?' · '+leader:'')
      b.title=tip
      b.setAttribute('aria-label',tip)
      b.onclick=()=>lock(p.index)
      return b
    }))
  }
}
function buildPeaksMenu(){
  if(!peaksMenu)return
  peaksMenu.replaceChildren()
  if(!currentPeaks.length)return
  peaksMenu.append(element('small','',tr('显著峰值')+' · '+resources[index][0]))
  const activeSeq=currentFrame()?.Sequence
  for(const p of currentPeaks){
    const b=document.createElement('button')
    b.setAttribute('aria-pressed',String(p.frame.Sequence===activeSeq))
    const t=element('span','pk-time',clock(p.frame))
    const proc=element('span','pk-proc',peakLeader(p.frame)||'—')
    const val=element('span','pk-val',format(p.value))
    b.append(t,proc,val)
    b.onclick=()=>{peaksMenu.hidePopover();lock(p.index)}
    peaksMenu.append(b)
    if(!peakLeader(p.frame)&&archives.has(p.frame)){
      fullFrame(p.frame).then(full=>{
        const name=peakLeader(full)
        if(name&&proc.isConnected)proc.textContent=name
      })
    }
  }
}
if(peaksMenu&&peaksToggle){
  peaksMenu.onbeforetoggle=e=>{
    if(e.newState!=='open')return
    buildPeaksMenu()
    const r=peaksToggle.getBoundingClientRect()
    const up=r.top>innerHeight-r.bottom
    peaksMenu.style.left=Math.max(8,Math.min(innerWidth-328,r.left-140))+'px'
    peaksMenu.style.top=up?'auto':r.bottom+6+'px'
    peaksMenu.style.bottom=up?innerHeight-r.top+6+'px':'auto'
  }
  window.addEventListener('resize',()=>peaksMenu.hidePopover())
}
async function copyText(text,button,defaultLabel){
  try{
    try{await navigator.clipboard.writeText(text)}
    catch{
      const tmp=document.createElement('textarea')
      tmp.value=text
      ;(processDialog?.open?processDialog:document.body).append(tmp)
      tmp.select()
      const ok=document.execCommand('copy')
      tmp.remove()
      if(!ok)throw Error()
    }
    if(button){
      button.textContent=tr('已复制')
      setTimeout(()=>{button.textContent=tr(defaultLabel)},1500)
    }
  }catch{
    if(button){
      button.textContent=tr('复制失败')
      setTimeout(()=>{button.textContent=tr(defaultLabel)},1500)
    }
  }
}
let procReqID=0,procController=null,procCurrent=null
function setProcNote(text){
  const el=$('#proc-note')
  if(!el)return
  el.textContent=text
  el.hidden=!text
}
async function openProcessDetail(meta){
  if(!processDialog||!meta?.row?.PID)return
  const {row,frame,displayValue}=meta
  procController?.abort()
  const controller=procController=new AbortController()
  const reqId=++procReqID
  procCurrent={pid:row.PID,created:row.Created}
  $('#proc-name').textContent=row.Name||'PID '+row.PID
  const idPart='PID '+row.PID+(row.TID?' · TID '+row.TID:'')
  $('#proc-meta').textContent=idPart+(frame?' · '+clock(frame):'')+(displayValue?' · '+displayValue:'')
  const badge=$('#proc-badge')
  badge.dataset.state=''
  badge.textContent=tr('查询中…')
  badge.hidden=false
  $('#proc-path-wrap').hidden=true
  $('#proc-cmd-wrap').hidden=true
  $('#proc-reveal').hidden=true
  $('#proc-reveal').disabled=false
  setProcNote('')
  if(!processDialog.open)processDialog.showModal()
  const qs=row.Created&&row.Created!=='0'?'?created='+encodeURIComponent(row.Created):''
  try{
    const res=await fetch('/api/process/'+encodeURIComponent(row.PID)+qs,{signal:controller.signal,cache:'no-store'})
    if(reqId!==procReqID)return
    if(res.status===404||res.status===405||res.status===501){
      badge.hidden=true
      setProcNote(tr('当前版本后端暂不支持进程路径查询'))
      return
    }
    if(!res.ok)throw Error()
    const info=await res.json()
    if(reqId!==procReqID)return
    const state=info.Status||'exited'
    badge.dataset.state=state
    badge.textContent=tr(state==='running'?'运行中':state==='denied'?'权限受限':'已退出')
    if(info.Path){
      $('#proc-path').textContent=info.Path
      $('#proc-path-wrap').hidden=false
    }
    if(info.CommandLine){
      $('#proc-cmd').textContent=info.CommandLine
      $('#proc-cmd-wrap').hidden=false
    }
    $('#proc-reveal').hidden=!info.CanReveal
    if(state==='exited')setProcNote(tr('该进程已退出或 PID 已被新进程复用，无法读取实时路径与命令行。'))
    else if(state==='denied')setProcNote(tr('当前权限不足，无法读取该进程的路径与命令行。'))
    else if(info.CommandLineDenied)setProcNote(tr('当前权限不足，无法读取命令行参数。'))
  }catch(err){
    if(err?.name==='AbortError'||reqId!==procReqID)return
    badge.hidden=true
    setProcNote(tr('无法读取进程详情，请稍后重试'))
  }
}
if(processDialog){
  $('#proc-close').onclick=()=>processDialog.close()
  processDialog.onclick=e=>{
    if(e.target!==processDialog)return
    const r=processDialog.getBoundingClientRect()
    if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)processDialog.close()
  }
  processDialog.onclose=()=>{procController?.abort();procController=null;procCurrent=null}
  $('#proc-copy-path').onclick=e=>copyText($('#proc-path').textContent,e.currentTarget,'复制路径')
  $('#proc-copy-cmd').onclick=e=>copyText($('#proc-cmd').textContent,e.currentTarget,'复制命令')
  $('#proc-reveal').onclick=async e=>{
    if(!procCurrent)return
    const btn=e.currentTarget
    btn.disabled=true
    const qs=procCurrent.created&&procCurrent.created!=='0'?'?created='+encodeURIComponent(procCurrent.created):''
    try{
      const res=await fetch('/api/process/'+encodeURIComponent(procCurrent.pid)+'/reveal'+qs,{
        method:'POST',headers:{'X-Mimo-Reveal':'1'}
      })
      if(res.status===404)setProcNote(tr('进程已退出或可执行文件不存在'))
      else if(!res.ok)setProcNote(tr('无法打开文件位置'))
    }catch{
      setProcNote(tr('无法打开文件位置'))
    }finally{btn.disabled=false}
  }
}
const processKey=row=>row.PID+':'+row.Created
const otherColor='var(--muted)'
function topProcessColors(s){
  const map=new Map()
  if(s?.Top){
    s.Top.forEach((p,i)=>{
      if(i<colors.length)map.set(processKey(p),colors[i])
    })
  }
  return map
}
function currentFrame(){
  if(hover!==null)return visible[hover]
  if(paused&&lockedExpired&&lockedFrame)return lockedFrame
  return visible[chosen]
}
function updateNotice(){
  const el=$('#notice')
  let text=''
  if(!connected&&(frames.length||finishing))text=tr('采集器连接中断，正在重试')
  else if(!frames.length)text=tr('等待首个采样…')
  else if(renderError)text=tr('界面渲染异常，采集仍在继续')
  else if(lockedExpired)text=tr('所选时间已超出当前范围，点击播放返回实时')
  else if(gpuSyncError)text=tr('显卡选择同步失败，请重试')
  el.textContent=text
  el.hidden=!text
  if(modeBadge&&!connected&&(frames.length||finishing)){
    modeBadge.dataset.mode='offline'
    modeBadge.textContent=tr('已断开')
  }
}

let pageMotion
function switchResource(next){
  if(index===next)return
  const direction=next>index?1:-1
  cancelScrubLens()
  index=next
  if(rank!=='watch' && rank!=='quality'){
    if(index===2)rank='memory'
    else if(rank==='memory')rank='cpu'
  }
  resetSort()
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
  b.innerHTML=icon(glyph)+'<span>'+name+'</span><b>—</b><svg class="mini-spark" viewBox="0 0 120 16" preserveAspectRatio="none" aria-hidden="true"></svg>'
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
let gpuID='',gpuCards=[],gpuKey='',gpuVersion=0,gpuPending=0
let gpuWrite=Promise.resolve()
function chooseGPU(id){
  gpuID=id
  const version=++gpuVersion
  gpuPending++
  gpuWrite=gpuWrite.then(async()=>{
    try{
      const res=await fetch('/api/gpu',{method:'POST',headers:{'X-Mimo-GPU':id},signal:AbortSignal.timeout(4000)})
      if(!res.ok)throw Error()
      try{localStorage.removeItem('mimo.gpu')}catch{}
      if(version===gpuVersion){
        gpuSyncError=false
        updateNotice()
      }
    }catch{
      if(version===gpuVersion){
        gpuSyncError=true
        updateNotice()
      }
    }finally{gpuPending--}
  })
}
const selectedCard=r=>r?.GPUs?.find(a=>a.ID===gpuID)
const gpuMenu=$('#gpu-menu'),gpuCaption=$('.ticks .tick-context')||$('.ticks span:nth-child(2)')
const gpuButton=document.createElement('button')
gpuButton.setAttribute('popovertarget','gpu-menu')
gpuButton.id='gpu-picker'
const cardLabel=a=>gpuCards.filter(b=>b.Name===a.Name).length>1?a.Name+' · '+(gpuCards.indexOf(a)+1):a.Name
function syncCards(cards){
  if(!cards?.length)return
  gpuCards=cards
  if(!selectedCard({GPUs:cards}))gpuID=cards.reduce((a,b)=>a.Percent>=b.Percent?a:b).ID
  const key=cards.map(a=>a.ID+a.Name).join('|')+gpuID
  if(key===gpuKey)return
  gpuKey=key
  gpuButton.textContent=cardLabel(selectedCard({GPUs:cards}))
  gpuMenu.replaceChildren(...cards.map(a=>{
    const b=document.createElement('button')
    b.textContent=cardLabel(a)
    b.setAttribute('aria-pressed',a.ID===gpuID)
    b.onclick=()=>{
      gpuMenu.hidePopover()
      chooseGPU(a.ID)
      syncCards(gpuCards)
      render()
    }
    return b
  }))
}
gpuMenu.onbeforetoggle=e=>{
  if(e.newState!=='open')return
  const r=gpuButton.getBoundingClientRect()
  gpuMenu.style.left=Math.max(8,Math.min(innerWidth-338,r.left+r.width/2-165))+'px'
  gpuMenu.style.top=Math.max(6,Math.min(innerHeight-18-40*gpuCards.length,r.bottom+6))+'px'
}
window.addEventListener('resize',()=>gpuMenu.hidePopover())
const getValue=(s,i=index)=>{
  const key=resources[i][2]
  if(key==='cpu') return percent(s.Host)
  const r=s.Resources
  if(key==='GPUPercent'&&gpuID)return selectedCard(r)?.Percent??null
  if(key==='memory') return r?.MemoryTotal?100*r.MemoryUsed/r.MemoryTotal:null
  return r?.[key]??null
}
function parts(n,i=index){
  if(!valid(n)) return ['—','']
  const unit=resources[i][3]
  if(unit==='B/s'){
    const key=i===5||i===6?'Network':'Disk'
    const selected=window.rateSettings?.[key]?.find(u=>u.Label===rateSettings.current[key])
    if(selected?.Divisor){
      const value=n/selected.Divisor
      return [value>0&&value<0.01?'<0.01':value.toFixed(value>=1000||!value?0:value>=10?1:2),selected.Label]
    }
    const level=Math.min(3,Math.floor(Math.log(Math.max(n,1))/Math.log(1024)))
    const value=n/1024**level
    return [value.toFixed(value>=100||!level?0:1),['B/s','KiB/s','MiB/s','GiB/s'][level]]
  }
  if(unit==='°C'){
    const tUnit=window.rateSettings?.current?.Temp||'°C'
    if(tUnit==='°F') return [Math.round(n*9/5+32).toString(),'°F']
    if(tUnit==='K') return [Math.round(n+273.15).toString(),'K']
    return [n.toFixed(0),'°C']
  }
  if(unit==='W'){
    const pUnit=window.rateSettings?.current?.Power||'W'
    if(pUnit==='mW') return [Math.round(n*1000).toString(),'mW']
    return [n.toFixed(1),'W']
  }
  return [n.toFixed(1),unit]
}
const format=(n,i)=>parts(n,i).join('')
function formatClockMS(unixMS,precise){
  const d=new Date(unixMS)
  const base=d.toLocaleTimeString('en-GB',{hour12:false})
  return precise?base+'.'+String(d.getMilliseconds()).padStart(3,'0'):base
}
const clock=(s,precise=timePrecision==='ms')=>formatClockMS(s.UnixMS,precise)
function intervalLabel(s){
  if(!s?.IntervalNS)return ''
  const ms=Math.round(s.IntervalNS/1e6)
  if(timePrecision==='ms'||s.Gap||ms<800||ms>1250){
    return ms>=2000?'Δ'+(ms/1000).toFixed(2)+'s':'Δ'+ms+'ms'
  }
  return ''
}
function formatMemoryBytes(bytes){
  if(!valid(bytes))return '—'
  const selected=window.rateSettings?.Memory?.find(u=>u.Label===rateSettings.current.Memory)
  if(selected?.Divisor){
    const value=bytes/selected.Divisor
    return (value>0&&value<0.01?'<0.01':value.toFixed(value>=1000||!value?0:value>=10?1:2))+' '+selected.Label
  }
  if(bytes>=2**30)return (bytes/2**30).toFixed(1)+' GiB'
  return (bytes/2**20).toFixed(1)+' MiB'
}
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
function detailMetric(){
  return ['GPUProcess','Download','Upload'].includes(valueField)?valueField:''
}
async function authorizeNetwork(e){
  const btn=e.currentTarget
  btn.disabled=true
  btn.textContent=tr('等待系统授权…')
  try{
    const response=await fetch('/api/network/authorize',{method:'POST',headers:{'X-Mimo-Network':'request'}})
    if(!response.ok)throw Error()
    btn.textContent=tr('正在采集进程数据…')
  }catch{
    btn.textContent=tr('重新授权')
    btn.disabled=false
    btn.parentElement?.querySelector('span')?.replaceChildren(tr('授权取消或采集器未启动，整机流量仍可查看。'))
  }
}
function detailNotice(s,root){
  if(!detailMetric())return false
  const gpu=valueField==='GPUProcess'
  const state=gpu?s.Resources?.GPUState:s.Resources?.NetworkState
  if(state==='ready')return false
  const historical=paused||hover!==null
  const [title,help]=({
    denied:['进程流量需要授权','仅临时网络采集器需要管理员权限，整机流量仍可查看。'],
    unavailable:[gpu?'GPU 引擎不可用':'网络事件不可用',''],
    gap:['本次采样不完整',''],
    warming:['正在采集进程数据…','']
  })[state]||[historical?'此时未采集进程数据':'正在采集进程数据…','']
  $('#rank-count').textContent='—'
  if(root.dataset.empty!==title+historical||!root.querySelector('.list-empty')){
    root.dataset.empty=title+historical
    if(state==='denied'&&!historical){
      emptyList(root,tr(title),tr(help),tr('授权采集'),authorizeNetwork)
    }else emptyList(root,tr(title),help?tr(help):'',tr('返回实时'),historical&&state!=='unavailable'?resume:null)
  }
  return true
}
function ranking(s){
  if(rank==='watch')return watched.map(t=>{
    const v=s.Watch?.[watchKey(t)]
    return {...t,...v,GPUProcess:v?.GPUs?.[gpuID]}
  })
  if(valueField==='GPUProcess')return selectedCard(s.Resources)?.Top??[]
  if(extraMetrics[valueField])return s.Resources?.[valueField+'Top']
  if(rank==='cpu' && s.Resources?.ProcessTop)return s.Resources.ProcessTop
  if(rank==='thread')return s.Resources?.ThreadTop
  if(rank==='memory')return s.Resources?.MemoryTop
  return s.RankingValid?s.Top:null
}
const filterBar=$('#rank-filter'),filterInput=$('#rank-filter input')
const fold=$('#filter-fold'),sortMenu=$('#sort-menu'),sortField=$('#sort-field')
const extraMetrics={ThreadCount:tr('线程数'),IORead:tr('I/O 读取'),IOWrite:tr('I/O 写入')}
if(window.hostOS==='windows'){
  extraMetrics.GPUProcess='GPU'
  extraMetrics.Download=tr('网络下载')
  extraMetrics.Upload=tr('网络上传')
}
const fieldLabels={CPU:'CPU',Bytes:tr('内存'),...extraMetrics,Name:tr('名称'),PID:'PID',TID:'TID',Count:tr('进程数')}
const collator=new Intl.Collator(document.documentElement.lang,{numeric:true,sensitivity:'base'})
let activeOnly=false,ascending=false,valueField='CPU',orderBy='CPU'
const memoryRows=()=>valueField==='Bytes'
function resetSort(){
  valueField=rank==='memory'||(rank==='watch'&&index===2)?'Bytes':'CPU'
  if(window.hostOS==='windows'&&(rank==='cpu'||rank==='watch')){
    valueField=({1:'GPUProcess',5:'Download',6:'Upload'})[index]||valueField
  }
  if(rank==='cpu'||rank==='watch')valueField=({3:'IORead',4:'IOWrite'})[index]||valueField
  orderBy=valueField
  ascending=false
}
function selectField(key){
  if(key==='Name'||key==='PID'||key==='TID'||key==='Count'){
    orderBy=key
  }else{
    valueField=orderBy=key
    if(rank!=='watch'&&rank!=='thread')rank=key==='Bytes'?'memory':'cpu'
  }
  ascending=['Name','PID','TID'].includes(key)
  sortMenu.hidePopover()
  render()
  sortField.focus()
}
function buildSortMenu(){
  const fields=rank==='thread'?['CPU']:['CPU','Bytes',...Object.keys(extraMetrics)]
  const identifiers=['Name','PID']
  if(rank==='thread'||rank==='watch')identifiers.push('TID')
  if(rank==='watch')identifiers.push('Count')
  sortMenu.replaceChildren()
  for(const [label,keys] of [[tr('指标'),fields],[tr('当前列表'),identifiers]]){
    const group=element('div','sort-group')
    group.append(element('small','',label))
    for(const key of keys){
      const b=element('button','',fieldLabels[key])
      b.dataset.field=key
      b.setAttribute('aria-pressed',key===orderBy)
      b.onclick=()=>selectField(key)
      group.append(b)
    }
    sortMenu.append(group)
  }
}
sortMenu.onbeforetoggle=e=>{
  if(e.newState!=='open')return
  buildSortMenu()
  const r=sortField.getBoundingClientRect()
  const up=r.top>innerHeight-r.bottom
  sortMenu.style.left=Math.max(8,Math.min(innerWidth-192,r.right-180))+'px'
  sortMenu.style.top=up?'auto':r.bottom+6+'px'
  sortMenu.style.bottom=up?innerHeight-r.top+6+'px':'auto'
  sortMenu.style.maxHeight=Math.max(90,(up?r.top:innerHeight-r.bottom)-16)+'px'
  sortMenu.style.transformOrigin=up?'bottom right':'top right'
}
window.addEventListener('resize',()=>sortMenu.hidePopover())
function sortValue(row){
  if(orderBy===valueField)return rowValue(row)
  if(orderBy==='Count')return row.PID?null:row.Count
  return row[orderBy]||null
}
function compareRows(a,b){
  const x=sortValue(a),y=sortValue(b)
  if(x==null||y==null)return Number(y!=null)-Number(x!=null)
  const diff=orderBy==='Name'?collator.compare(x,y):x-y
  return (ascending?diff:-diff)||a.PID-b.PID||a.TID-b.TID
}
function resetFilter(){
  filterInput.value=''
  activeOnly=false
  $('#active-only').setAttribute('aria-pressed','false')
  fold.inert=true
  $('#filter-toggle').setAttribute('aria-expanded','false')
}
function refreshRows(){
  const s=currentFrame()
  if(s)showRows(s)
}
function closeFilter(){
  resetFilter()
  refreshRows()
  $('#filter-toggle').focus()
}
$('#filter-toggle').onclick=()=>{
  if(!fold.inert)return closeFilter()
  fold.inert=false
  $('#filter-toggle').setAttribute('aria-expanded','true')
  filterInput.focus({preventScroll:true})
}
$('#filter-close').onclick=closeFilter
filterInput.oninput=refreshRows
filterInput.onkeydown=e=>{if(e.key==='Escape'){e.preventDefault();e.stopPropagation();closeFilter()}}
$('#active-only').onclick=()=>{
  activeOnly=!activeOnly
  $('#active-only').setAttribute('aria-pressed',activeOnly)
  refreshRows()
}
$('#rank-sort').onclick=()=>{ascending=!ascending;refreshRows()}
function rowValue(row){
  if(!row)return null
  if(extraMetrics[valueField])return rank==='watch'?row[valueField]:row.Value
  if(memoryRows())return valid(row.Bytes)?row.Bytes/2**20:null
  if(rank==='thread'||rank==='watch'||typeof row.CPU==='number')return row.CPU
  return percent(row.CPU)
}
let rowRequest=0
async function showRows(s){
  const id=++rowRequest
  if(archives.has(s)&&rank!=='watch'&&rank!=='quality'){
    s=await fullFrame(s)
    if(id!==rowRequest)return
  }
  const root=$('#rows')
  const metric=fieldLabels[valueField]
  $('#rank-tools').hidden=rank==='quality'
  const label=fieldLabels[orderBy]
  sortField.querySelector('span').textContent=orderBy===valueField?label:metric+' · '+label
  sortField.setAttribute('aria-label',tr('排序依据')+' · '+label)
  sortField.title=valueField==='GPUProcess'?gpuButton.textContent||'GPU':detailMetric()?tr('按进程统计 TCP 和 UDP，包含本机通信'):tr('排序依据')
  $('#rank-sort').classList.toggle('ascending',ascending)
  $('#rank-sort').title=label+' · '+tr(ascending?'从低到高':'从高到低')
  $('#rank-sort').setAttribute('aria-label',$('#rank-sort').title)
  const changed=root.dataset.rank!==rank||root.dataset.metric!==metric
  root.dataset.metric=metric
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
  if(detailNotice(s,root))return
  const source=ranking(s)??(detailMetric()?[]:null)
  const q=filterInput.value.trim().toLowerCase()
  const rows=(source||[]).filter(r=>{
    if(activeOnly&&!(rowValue(r)>0))return false
    return !q||[r.Name,r.PID||'',r.TID||'',r.PID?'PID '+r.PID:'',r.TID?'TID '+r.TID:''].some(v=>String(v??'').toLowerCase().includes(q))
  }).sort(compareRows)
  $('#rank-count').textContent=rows.length+' / '+(source?.length??0)
  if(!rows.length){
    if(!root.querySelector('.list-empty')||root.dataset.empty!==String(!!source?.length)){
      root.dataset.empty=String(!!source?.length)
      if(source?.length)emptyList(root,tr('没有匹配项'),'',tr('清除筛选'),closeFilter)
      else emptyList(root,tr(source?'当前没有上榜记录':'本次采样不可用'))
    }
    return
  }
  if(root.querySelector('.list-empty'))root.replaceChildren()
  const systemScale=rank==='watch'&&(!extraMetrics[valueField]||valueField==='GPUProcess')
  const maximum=systemScale?(memoryRows()?s.Resources?.MemoryTotal/2**20:100):Math.max(.001,...source.map(rowValue).filter(valid))
  const motion=hover===null && !changed && !paused && !matchMedia('(prefers-reduced-motion: reduce)').matches
  const prior=new Map([...root.children].map(node=>[node.dataset.key,{node,y:node.offsetTop}]))
  if(!prior.size)root.replaceChildren()
  const cpuTopColors=rank==='cpu'&&valueField==='CPU'?topProcessColors(s):null
  const watchSlotColors=rank==='watch'?new Map(watched.map((t,i)=>[watchKey(t),colors[i%colors.length]])):null
  const metricColor=colors[index%5]
  const next=rows.map((row,i)=>{
    const key=rank==='watch'?watchKey(row):[row.PID,row.TID,row.Created].join(':')
    const old=prior.get(key)
    prior.delete(key)
    const item=old?.node||document.createElement('div')
    if(!old){
      item.className='entry'
      item.dataset.key=key
      item.innerHTML='<div class="name"><u></u><span></span></div><small></small><div class="rank-meter"><div></div></div><strong></strong>'
      item.querySelector('.name span').textContent=row.Name||'PID '+row.PID
      item.querySelector('.rank-meter').title=tr(systemScale?'占系统总量':'相对于当前榜首')
      item.onclick=()=>{if(item._rowMeta?.row?.PID)openProcessDetail(item._rowMeta)}
      item.onkeydown=e=>{
        if((e.key==='Enter'||e.key===' ')&&item._rowMeta?.row?.PID){
          e.preventDefault()
          openProcessDetail(item._rowMeta)
        }
      }
    }
    const rowColor=cpuTopColors?(cpuTopColors.get(processKey(row))??otherColor)
      :watchSlotColors?(watchSlotColors.get(key)??metricColor)
      :metricColor
    item.style.setProperty('--key',rowColor)
    const detail=row.PID?'PID '+row.PID+(row.TID?' · TID '+row.TID:''):tr('应用')+(row.Count?' · '+row.Count:'')
    item.querySelector('small').textContent=detail
    item.title=(row.Name||'')+' · '+detail+(row.PID?tr(' · 创建标识 ')+row.Created:'')
    const v=rowValue(row)
    item.querySelector('.rank-meter div').style.transform='scaleX('+(valid(v)&&maximum?Math.min(1,v/maximum):0)+')'
    const result=item.querySelector('strong')
    if(!valid(v))result.textContent=row.Count===0?tr('已退出'):memoryRows()&&row.TID?tr('进程共享'):'—'
    else if(memoryRows())result.textContent=formatMemoryBytes(row.Bytes)
    else if(valueField==='ThreadCount')result.textContent=v.toLocaleString()
    else if(['IORead','IOWrite','Download','Upload'].includes(valueField))result.textContent=parts(v,valueField==='Download'||valueField==='Upload'?5:3).join(' ')
    else result.textContent=v.toFixed(row.TID?3:2)+'%'
    const canInspect=Boolean(row.PID)
    item.classList.toggle('inspectable',canInspect)
    if(canInspect){
      item.setAttribute('tabindex','0')
      item.setAttribute('role','button')
      item.setAttribute('aria-haspopup','dialog')
      item._rowMeta={row,frame:s,displayValue:result.textContent}
    }else{
      item.removeAttribute?.('tabindex')
      item.removeAttribute?.('role')
      item.removeAttribute?.('aria-haspopup')
      item._rowMeta=null
    }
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
const readoutStrong=$('#readout-main strong')
const readoutNote=$('#readout-main span')
const readoutSizer=readoutMain?.querySelector('.slot-sizer')
const summarySizers={
  average:$('#average')?.querySelector('.slot-sizer'),
  highest:$('#highest')?.querySelector('.slot-sizer'),
  processes:$('#processes')?.querySelector('.slot-sizer'),
  threads:$('#threads')?.querySelector('.slot-sizer')
}
const readoutTween={raf:0,value:null,metric:-1,unit:''}
const slotWater={
  key:'',
  readoutScore:0,
  readoutDigits:'100.0',
  readoutUnit:'%',
  inlineScore:0,
  inlineText:'100.0%',
  procScore:4,
  procText:'8888',
  threadScore:5.42,
  threadText:'88,888'
}
function normalizeDigits(text){
  return String(text??'').replace(/\d/g,'8')
}
function textWidthScore(text){
  let score=0
  for(const ch of String(text??'')){
    if(ch>='0'&&ch<='9')score+=1
    else if(ch==='.'||ch===','||ch===':'||ch===' ')score+=0.42
    else if(ch==='<'||ch==='>')score+=1.35
    else if(ch==='+'||ch==='-'||ch==='Δ')score+=0.95
    else if(ch==='W'||ch==='M'||ch==='G'||ch==='K'||ch==='%')score+=1.12
    else score+=0.86
  }
  return score
}
function metricSlotKey(metricIndex=index){
  const cur=window.rateSettings?.current
  const unitTag=cur?[cur.Disk,cur.Network,cur.Memory,cur.Temp,cur.Power].join('/'):'auto'
  return metricIndex+'|'+unitTag
}
function metricBaselineParts(metricIndex=index){
  const unit=resources[metricIndex]?.[3]||'%'
  if(unit==='%')return ['100.0','%']
  if(unit==='B/s'){
    const key=metricIndex===5||metricIndex===6?'Network':'Disk'
    const selected=window.rateSettings?.[key]?.find(u=>u.Label===rateSettings.current[key])
    if(selected?.Divisor)return ['<8.88',selected.Label]
    return ['888.8','MiB/s']
  }
  if(unit==='°C')return ['888',window.rateSettings?.current?.Temp||'°C']
  if(unit==='W')return (window.rateSettings?.current?.Power||'W')==='mW'?['88888','mW']:['888.8','W']
  return ['888.8',unit]
}
function applyMetricSizers(){
  if(readoutSizer){
    let sub=readoutSizer.querySelector('sub')
    if(!sub)sub=document.createElement('sub')
    sub.textContent=slotWater.readoutUnit
    readoutSizer.replaceChildren(slotWater.readoutDigits,sub)
  }
  if(summarySizers.average)summarySizers.average.textContent=slotWater.inlineText
  if(summarySizers.highest)summarySizers.highest.textContent=slotWater.inlineText
  if(momentNodes?.valSizer)momentNodes.valSizer.textContent=slotWater.inlineText
}
function resetMetricWatermarks(metricIndex=index){
  const [baseDigits,baseUnit]=metricBaselineParts(metricIndex)
  const normDigits=normalizeDigits(baseDigits)
  const inlineText=normDigits+baseUnit
  slotWater.key=metricSlotKey(metricIndex)
  slotWater.readoutDigits=normDigits
  slotWater.readoutUnit=baseUnit
  slotWater.readoutScore=textWidthScore(normDigits)+textWidthScore(baseUnit)*0.48
  slotWater.inlineText=inlineText
  slotWater.inlineScore=textWidthScore(inlineText)
  applyMetricSizers()
}
function ratchetMetricParts(digits,unit){
  if(!digits||digits==='—')return
  const key=metricSlotKey()
  if(slotWater.key!==key)resetMetricWatermarks()
  const normDigits=normalizeDigits(digits)
  const rScore=textWidthScore(normDigits)+textWidthScore(unit)*0.48
  const inlineCandidate=normDigits+unit
  const iScore=textWidthScore(inlineCandidate)
  let changed=false
  if(rScore>slotWater.readoutScore+0.01){
    slotWater.readoutScore=rScore
    slotWater.readoutDigits=normDigits
    slotWater.readoutUnit=unit
    changed=true
  }
  if(iScore>slotWater.inlineScore+0.01){
    slotWater.inlineScore=iScore
    slotWater.inlineText=inlineCandidate
    changed=true
  }
  if(changed)applyMetricSizers()
}
function ratchetCounts(procs,threads){
  if(valid(procs)){
    const t=normalizeDigits(String(procs))
    const s=textWidthScore(t)
    if(s>slotWater.procScore+0.01){
      slotWater.procScore=s
      slotWater.procText=t
      if(summarySizers.processes)summarySizers.processes.textContent=t
    }
  }
  if(valid(threads)){
    const t=normalizeDigits(threads.toLocaleString('en-US'))
    const s=textWidthScore(t)
    if(s>slotWater.threadScore+0.01){
      slotWater.threadScore=s
      slotWater.threadText=t
      if(summarySizers.threads)summarySizers.threads.textContent=t
    }
  }
}
function syncSlotWatermarks(series){
  const key=metricSlotKey()
  if(slotWater.key!==key)resetMetricWatermarks()
  let maxVal=null
  for(const v of series){
    if(valid(v)&&(maxVal===null||v>maxVal))maxVal=v
  }
  if(maxVal!==null){
    const [d,u]=parts(maxVal)
    ratchetMetricParts(d,u)
  }
  let maxP=null,maxT=null
  for(const f of visible){
    if(f.ProcessesUnavailable)continue
    if(maxP===null||f.Processes>maxP)maxP=f.Processes
    if(maxT===null||f.Threads>maxT)maxT=f.Threads
  }
  if(maxP!==null||maxT!==null)ratchetCounts(maxP,maxT)
}
function formatClockParts(unixMS){
  const d=new Date(unixMS)
  return [d.toLocaleTimeString('en-GB',{hour12:false}),'.'+String(d.getMilliseconds()).padStart(3,'0')]
}
function paintReadoutDigits(digits,unit){
  let suffix=readoutStrong.querySelector('sub')
  if(!suffix)suffix=document.createElement('sub')
  suffix.textContent=unit
  readoutStrong.replaceChildren(digits,suffix)
  if(readoutSizer&&digits&&digits!=='—'){
    const liveW=readoutStrong.getBoundingClientRect?.().width||0
    const sizerW=readoutSizer.getBoundingClientRect?.().width||0
    if(liveW>sizerW+0.5){
      const norm=normalizeDigits(digits)
      slotWater.readoutDigits=norm
      slotWater.readoutUnit=unit
      slotWater.readoutScore=Math.max(slotWater.readoutScore,textWidthScore(norm)+textWidthScore(unit)*0.48)
      applyMetricSizers()
    }
  }
}
function updateReadoutDigits(n,digits,unit,animate){
  ratchetMetricParts(digits,unit)
  if(readoutTween.raf){cancelAnimationFrame(readoutTween.raf);readoutTween.raf=0}
  const canTween=animate&&valid(n)&&valid(readoutTween.value)
    &&readoutTween.metric===index&&readoutTween.unit===unit
    &&digits!=='<0.01'&&Math.abs(n-readoutTween.value)>1e-4
    &&!matchMedia('(prefers-reduced-motion: reduce)').matches
  readoutTween.metric=index
  readoutTween.unit=unit
  if(!canTween){
    readoutTween.value=valid(n)?n:null
    paintReadoutDigits(digits,unit)
    return
  }
  const from=readoutTween.value,to=n,metricIndex=index,start=performance.now(),duration=220
  const step=now=>{
    const t=Math.min(1,Math.max(0,(now-start)/duration))
    const eased=1-(1-t)**3
    const current=t>=1?to:from+(to-from)*eased
    readoutTween.value=current
    const [text,curUnit]=t>=1?[digits,unit]:parts(current,metricIndex)
    paintReadoutDigits(curUnit===unit?text:digits,unit)
    if(t<1)readoutTween.raf=requestAnimationFrame(step)
    else readoutTween.raf=0
  }
  readoutTween.raf=requestAnimationFrame(step)
}
let momentNodes=null,momentMounted=false
function ensureMomentNodes(){
  if(momentNodes)return momentNodes
  const clockSlot=element('span','num-slot moment-clock-slot')
  const clockSizer=element('data','slot-sizer','88:88:88.888')
  clockSizer.setAttribute('aria-hidden','true')
  const clockEl=element('b','moment-clock')
  const clockHMS=element('span','clock-hms')
  const clockMS=element('span','clock-ms')
  clockEl.append(clockHMS,clockMS)
  clockSlot.append(clockSizer,clockEl)

  const deltaSlot=element('span','num-slot num-slot-end moment-delta-slot')
  const deltaSizer=element('data','slot-sizer','Δ8888ms')
  deltaSizer.setAttribute('aria-hidden','true')
  const deltaEl=element('span','moment-delta')
  deltaSlot.append(deltaSizer,deltaEl)

  const gapPill=element('span','moment-gap-pill',tr('缺口'))
  gapPill.hidden=true

  const sep1=element('span','moment-sep','·')
  const metricWrap=element('span','moment-metric')
  const metricName=element('span','moment-metric-name')
  const valSlot=element('span','num-slot moment-val-slot')
  const valSizer=element('data','slot-sizer',slotWater.inlineText)
  valSizer.setAttribute('aria-hidden','true')
  const valEl=element('b','moment-val')
  valSlot.append(valSizer,valEl)
  metricWrap.append(metricName,valSlot)

  const sep2=element('span','moment-sep','·')
  const leaderWrap=element('span','moment-leader')
  const leaderLabel=element('span','moment-leader-label',tr('最高占用')+' ')
  const leaderName=element('b','')
  leaderWrap.append(leaderLabel,leaderName)

  momentNodes={clockSlot,clockSizer,clockEl,clockHMS,clockMS,deltaSlot,deltaSizer,deltaEl,gapPill,sep1,metricWrap,metricName,valSlot,valSizer,valEl,sep2,leaderWrap,leaderLabel,leaderName}
  return momentNodes
}
function updateMomentBar(s,n,replay,displayUnixMS=s?.UnixMS,fineActive=false){
  if(!momentBar||!momentText)return
  momentBar.classList.toggle('is-replay',replay)
  if(resumeLive)resumeLive.hidden=!paused
  if(!replay){
    momentMounted=false
    momentText.textContent=tr('实时快照 · 拖拽曲线或点击峰值回看对应时刻')
    return
  }
  const m=ensureMomentNodes()
  if(!momentMounted){
    momentMounted=true
    momentText.replaceChildren(m.clockSlot,m.deltaSlot,m.gapPill,m.sep1,m.metricWrap,m.sep2,m.leaderWrap)
  }
  const showMS=timePrecision==='ms'||fineActive
  const [hms,msPart]=formatClockParts(displayUnixMS??s.UnixMS)
  m.clockSizer.textContent=showMS?'88:88:88.888':'88:88:88'
  m.clockHMS.textContent=hms
  m.clockMS.textContent=showMS?msPart:''
  m.clockMS.classList.toggle('is-hot',fineActive)

  const delta=intervalLabel(s)
  const showDelta=Boolean(delta)
  m.deltaSlot.hidden=!showDelta
  m.deltaEl.textContent=delta
  m.deltaEl.classList.toggle('moment-gap',Boolean(s.Gap))
  m.gapPill.hidden=!s.Gap

  m.metricName.textContent=resources[index][0]
  m.valSizer.textContent=slotWater.inlineText
  m.valEl.textContent=format(n)

  const leader=peakLeader(s)
  if(leader){
    m.sep2.hidden=false
    m.leaderWrap.hidden=false
    m.leaderName.textContent=leader
  }else{
    m.sep2.hidden=true
    m.leaderWrap.hidden=true
    m.leaderName.textContent=''
    if(archives.has(s)){
      const targetFrame=s
      fullFrame(s).then(full=>{
        if(currentFrame()!==targetFrame||!(paused||hover!==null)||!momentMounted)return
        const name=peakLeader(full)
        if(!name)return
        m.sep2.hidden=false
        m.leaderWrap.hidden=false
        m.leaderName.textContent=name
      })
    }
  }
}
let bubbleNodes=null
function ensureBubbleNodes(bubble){
  if(bubbleNodes)return bubbleNodes
  const clockSlot=element('span','num-slot bubble-clock-slot')
  const clockSizer=element('data','slot-sizer','88:88:88.888')
  clockSizer.setAttribute('aria-hidden','true')
  const clockWrap=element('span','bubble-clock')
  const hms=element('span','bubble-hms')
  const ms=element('span','bubble-ms')
  clockWrap.append(hms,ms)
  clockSlot.append(clockSizer,clockWrap)

  const badge=element('span','bubble-badge','')
  badge.hidden=true

  const deltaSlot=element('span','num-slot num-slot-end bubble-delta-slot')
  const deltaSizer=element('data','slot-sizer','Δ8888ms')
  deltaSizer.setAttribute('aria-hidden','true')
  const deltaEl=element('span','bubble-span')
  deltaSlot.append(deltaSizer,deltaEl)

  bubble.replaceChildren(clockSlot,badge,deltaSlot)
  bubbleNodes={clockSlot,clockSizer,hms,ms,badge,deltaSlot,deltaSizer,deltaEl}
  return bubbleNodes
}

/* Hold-and-pull-down optical millisecond fine-scrubbing */
const PULL_DEADZONE=24
const PULL_RANGE=160
const scrub={
  active:false,
  releasing:false,
  grabX:0,
  grabY:0,
  lastX:0,
  lastY:0,
  pullDY:0,
  pullTarget:0,
  pull:0,
  pullVel:0,
  tier:0,
  scrubNS:0,
  scrubUnixMS:0,
  screenRatio:0.5,
  viewStartNS:0,
  viewDurNS:0,
  baseStartNS:0,
  baseEndNS:0,
  raf:0,
  lastTick:0,
  cueTimer:0,
  detentTimer:0
}
function clamp(v,lo,hi){return Math.max(lo,Math.min(hi,v))}
function rubberband(overshoot,dim=120,k=0.55){
  return (overshoot*dim*k)/(dim+k*Math.abs(overshoot))
}
function scrubTierForPull(p){
  if(p<0.16)return 0
  if(p<0.48)return 1
  if(p<0.82)return 2
  return 3
}
function targetFineDurNS(baseDurNS){
  if(baseDurNS<=2e9)return Math.max(0.5e9,baseDurNS*0.4)
  return Math.max(1.5e9,Math.min(4e9,baseDurNS*0.22))
}
function isOpticalLensActive(){
  return scrub.pull>0.002&&visible.length>=2
}
function sampleAtNS(ns){
  if(!visible.length)return null
  const lastIdx=visible.length-1
  if(lastIdx===0){
    const f=visible[0]
    return {i0:0,i1:0,frac:0,nearestIndex:0,unixMS:f.UnixMS,frame:f,curveVal:getValue(f)}
  }
  const firstNS=visible[0].ElapsedNS,lastNS=visible[lastIdx].ElapsedNS
  const clamped=clamp(ns,firstNS,lastNS)
  let lo=0,hi=lastIdx
  while(lo+1<hi){
    const mid=(lo+hi)>>1
    if(visible[mid].ElapsedNS<=clamped)lo=mid
    else hi=mid
  }
  const f0=visible[lo],f1=visible[hi]
  const spanNS=Math.max(1,f1.ElapsedNS-f0.ElapsedNS)
  const frac=clamp((clamped-f0.ElapsedNS)/spanNS,0,1)
  const nearestIndex=frac<0.5?lo:hi
  const unixMS=Math.round(f0.UnixMS+(f1.UnixMS-f0.UnixMS)*frac)
  const v0=getValue(f0),v1=getValue(f1)
  const curveVal=valid(v0)&&valid(v1)?v0+(v1-v0)*frac:getValue(visible[nearestIndex])
  return {i0:lo,i1:hi,frac,nearestIndex,unixMS,frame:visible[nearestIndex],curveVal}
}
function chooseVernierStep(viewDurMS){
  if(viewDurMS>120000)return {majorMS:30000,midMS:10000,minorMS:5000,showMS:false}
  if(viewDurMS>45000)return {majorMS:10000,midMS:5000,minorMS:2000,showMS:false}
  if(viewDurMS>18000)return {majorMS:5000,midMS:1000,minorMS:1000,showMS:false}
  if(viewDurMS>8000)return {majorMS:2000,midMS:1000,minorMS:500,showMS:true}
  if(viewDurMS>3200)return {majorMS:1000,midMS:500,minorMS:100,showMS:true}
  if(viewDurMS>1400)return {majorMS:500,midMS:200,minorMS:100,showMS:true}
  return {majorMS:200,midMS:100,minorMS:50,showMS:true}
}
function formatResPerPx(msPerPx){
  if(msPerPx>=1000)return (msPerPx/1000).toFixed(1)+'s/px'
  if(msPerPx>=10)return Math.round(msPerPx)+'ms/px'
  return Math.max(0.5,msPerPx).toFixed(1)+'ms/px'
}
function triggerScrubDetent(){
  if(matchMedia('(prefers-reduced-motion: reduce)').matches)return
  const marker=wave.querySelector('.marker')
  marker?.classList.remove('detent-pulse')
  tetherPill?.classList.remove('detent-pulse')
  clearTimeout(scrub.detentTimer)
  void marker?.offsetWidth
  marker?.classList.add('detent-pulse')
  tetherPill?.classList.add('detent-pulse')
  scrub.detentTimer=setTimeout(()=>{
    marker?.classList.remove('detent-pulse')
    tetherPill?.classList.remove('detent-pulse')
  },360)
}
function renderOpticalWaveform(series){
  if(!visible.length)return
  const svg=wave.querySelector('svg')
  if(!svg)return
  const viewStartNS=scrub.viewStartNS
  const viewDurNS=Math.max(1e6,scrub.viewDurNS)
  const viewEndNS=viewStartNS+viewDurNS
  const viewDurMS=viewDurNS/1e6
  const color=colors[index%5]
  const width=1000,height=200

  // Align oscilloscope timebase lines & vernier ruler ticks to real wall-clock boundaries.
  const {majorMS,midMS,minorMS,showMS}=chooseVernierStep(viewDurMS)
  const originUnixMS=visible[0].UnixMS-visible[0].ElapsedNS/1e6
  const startUnixMS=originUnixMS+viewStartNS/1e6
  const endUnixMS=originUnixMS+viewEndNS/1e6
  const firstTickMS=Math.ceil(startUnixMS/minorMS)*minorMS
  const gridOpacity=clamp((scrub.pull-0.06)/0.35,0,1)

  let gridMarkup=''
  const vernierItems=[]
  const waveWidth=Math.max(240,wave.getBoundingClientRect().width||800)
  const minLabelPx=showMS?56:52
  let lastLabelX=-999
  for(let tMS=firstTickMS,guard=0;tMS<=endUnixMS&&guard<120;tMS+=minorMS,guard++){
    const pct=(tMS-startUnixMS)/viewDurMS
    if(pct<-0.01||pct>1.01)continue
    const isMajor=Math.abs(tMS%majorMS)<1||Math.abs(tMS%majorMS-majorMS)<1
    const isMid=!isMajor&&(Math.abs(tMS%midMS)<1||Math.abs(tMS%midMS-midMS)<1)
    if((isMajor||isMid)&&gridOpacity>0.02){
      const gx=(pct*width).toFixed(2)
      gridMarkup+=`<line class="timebase-line${isMajor?' is-major':''}" x1="${gx}" y1="0" x2="${gx}" y2="${height}" style="opacity:${(gridOpacity*(isMajor?0.75:0.35)).toFixed(2)}"/>`
    }
    const pxX=pct*waveWidth
    let label=''
    if(isMajor||(showMS&&isMid)){
      if(pxX-lastLabelX>=minLabelPx&&pxX>26&&pxX<waveWidth-26){
        const rem=Math.round(((tMS%1000)+1000)%1000)
        if(rem===0){
          const d=new Date(tMS)
          const hms=d.toLocaleTimeString('en-GB',{hour12:false})
          label=viewDurMS<=2500?hms+'.000':hms
        }else{
          label='.'+String(rem).padStart(3,'0')
        }
        lastLabelX=pxX
      }
    }
    vernierItems.push({pct:pct*100,isMajor,isMid,label})
  }

  // Find frame slice overlapping [viewStartNS, viewEndNS] with 1-frame padding on each edge.
  let lo=0,hi=visible.length-1
  while(lo<hi&&visible[lo].ElapsedNS<viewStartNS)lo++
  if(lo>0)lo--
  while(hi>lo&&visible[hi].ElapsedNS>viewEndNS)hi--
  if(hi<visible.length-1)hi++

  let line='',fill='',prev=false
  let nodesPath='',activePath=''
  const activeIdx=hover??chosen
  const showNodes=scrub.pull>0.16&&(hi-lo)<=72
  const nodeOpacity=clamp((scrub.pull-0.16)/0.38,0,1)
  for(let i=lo;i<=hi;i++){
    const v=series[i]
    if(!valid(v)){prev=false;continue}
    const x=((visible[i].ElapsedNS-viewStartNS)/viewDurNS*width).toFixed(2)
    const y=(height-height*v/scale).toFixed(2)
    line+=(prev?'L':'M')+x+' '+y
    if(!prev)fill+='M'+x+' '+height
    fill+='L'+x+' '+y
    if(i===hi||!valid(series[i+1])){
      fill+='L'+x+' '+height+'Z'
      if(!prev)line+='h0.1'
    }
    if(showNodes){
      if(i===activeIdx)activePath=`M${x} ${y}h0.01`
      else nodesPath+=`M${x} ${y}h0.01`
    }
    prev=true
  }
  const nodesMarkup=showNodes
    ?`<g style="opacity:${nodeOpacity.toFixed(2)}">${nodesPath?`<path class="sample-nodes-ring" d="${nodesPath}"/><path class="sample-nodes-core" d="${nodesPath}"/>`:''}${activePath?`<path class="sample-node-active-halo" d="${activePath}"/><path class="sample-node-active" d="${activePath}"/>`:''}</g>`
    :''
  svg.innerHTML=`${gridMarkup?`<g class="timebase-grid">${gridMarkup}</g>`:''}<path d="${fill}" fill="${color}" opacity=".14"/><path d="${line}" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>${nodesMarkup}`

  if(peaksLayer){
    ;[...peaksLayer.children].forEach((btn,i)=>{
      const p=currentPeaks[i]
      if(!p)return
      const pos=(p.frame.ElapsedNS-viewStartNS)/viewDurNS*100
      btn.style.left=pos+'%'
      btn.hidden=pos<0||pos>100
    })
  }
  if(vernierRuler){
    const reveal=clamp((scrub.pull-0.05)/0.22,0,1)
    vernierRuler.style.opacity=reveal.toFixed(3)
    vernierRuler.style.transform=`translateY(${((1-reveal)*6).toFixed(1)}px)`
    if(reveal>0.01){
      vernierRuler.replaceChildren(...vernierItems.map(item=>{
        const tick=element('span','v-tick'+(item.isMajor?' is-major':item.isMid?' is-mid':''))
        tick.style.left=item.pct.toFixed(2)+'%'
        if(item.label)tick.append(element('span','v-label',item.label))
        return tick
      }))
    }else vernierRuler.replaceChildren()
  }
  const tickPrecise=timePrecision==='ms'||scrub.pull>=0.16||viewDurNS<=15e9
  $('.ticks span').textContent=formatClockMS(startUnixMS,tickPrecise)
  $('.ticks span:last-child').textContent=formatClockMS(endUnixMS,tickPrecise)
  const midTicks=document.querySelectorAll('.ticks .tick-mid')
  if(midTicks.length===2){
    midTicks[0].textContent=formatClockMS(startUnixMS+viewDurMS*0.25,tickPrecise)
    midTicks[1].textContent=formatClockMS(startUnixMS+viewDurMS*0.75,tickPrecise)
  }
}
function updateScrubTether(rect,markerXpx){
  if(!scrubTether)return
  const show=scrub.active&&scrub.pullDY>10
  scrubTether.hidden=!show
  if(!show)return
  const tier=scrubTierForPull(scrub.pull)
  const tierNames=['秒级','精调','毫秒精调','极细微调']
  const baseDurNS=Math.max(1e9,scrub.baseEndNS-scrub.baseStartNS)
  const curDurNS=isOpticalLensActive()?scrub.viewDurNS:baseDurNS
  const msPerPx=(curDurNS/1e6)/Math.max(1,rect.width)
  const clampedX=clamp(markerXpx,rect.left,rect.right)
  const beamTop=rect.bottom-2
  const rawDrop=Math.max(0,scrub.lastY-beamTop)
  const maxLinear=170
  const visualDrop=rawDrop<=maxLinear?rawDrop:maxLinear+rubberband(rawDrop-maxLinear,110,0.55)
  const maxAvail=Math.max(24,innerHeight-beamTop-48)
  const beamH=clamp(visualDrop,10,maxAvail)
  if(tetherBeam){
    tetherBeam.style.left=clampedX.toFixed(1)+'px'
    tetherBeam.style.top=beamTop.toFixed(1)+'px'
    tetherBeam.style.height=beamH.toFixed(1)+'px'
  }
  if(tetherPill){
    const pillX=clamp(clampedX,88,innerWidth-88)
    const pillTop=clamp(beamTop+beamH+6,rect.bottom+6,innerHeight-40)
    tetherPill.style.left=pillX.toFixed(1)+'px'
    tetherPill.style.top=pillTop.toFixed(1)+'px'
    tetherPill.dataset.tier=String(tier)
  }
  if(tetherScale){
    tetherScale.style.setProperty('--scale-gap',(2+scrub.pull*4.6).toFixed(2)+'px')
  }
  if(tetherTierSizer)tetherTierSizer.textContent=tr('毫秒精调')
  if(tetherTierText)tetherTierText.textContent=tr(tierNames[tier])
  if(tetherResText)tetherResText.textContent=tier===0?'1×':formatResPerPx(msPerPx)
}
function syncLensWindowFromPull(){
  if(visible.length<2)return
  scrub.baseStartNS=visible[0].ElapsedNS
  scrub.baseEndNS=visible.at(-1).ElapsedNS
  const baseDur=Math.max(1e9,scrub.baseEndNS-scrub.baseStartNS)
  const fineDur=targetFineDurNS(baseDur)
  const nextDur=baseDur*Math.pow(fineDur/baseDur,scrub.pull)
  scrub.scrubNS=clamp(scrub.scrubNS,scrub.baseStartNS,scrub.baseEndNS)
  scrub.viewDurNS=nextDur
  scrub.viewStartNS=clamp(scrub.scrubNS-scrub.screenRatio*nextDur,scrub.baseStartNS,Math.max(scrub.baseStartNS,scrub.baseEndNS-nextDur))
}
function stepScrubSpring(now){
  scrub.raf=0
  if(!scrub.active&&!scrub.releasing)return
  const reduced=matchMedia('(prefers-reduced-motion: reduce)').matches
  if(reduced){
    scrub.pull=scrub.pullTarget
    scrub.pullVel=0
  }else{
    const dt=scrub.lastTick?Math.min(0.032,Math.max(0.001,(now-scrub.lastTick)/1000)):0.016
    scrub.lastTick=now
    const response=scrub.releasing?0.28:0.24
    const omega=2*Math.PI/response
    const accel=omega*omega*(scrub.pullTarget-scrub.pull)-2*omega*scrub.pullVel
    scrub.pullVel+=accel*dt
    scrub.pull=clamp(scrub.pull+scrub.pullVel*dt,0,1)
  }
  const prevTier=scrub.tier
  const nextTier=scrubTierForPull(scrub.pull)
  scrub.tier=nextTier
  if(scrub.active&&((prevTier<1&&nextTier>=1)||(prevTier<2&&nextTier>=2)||(prevTier>=2&&nextTier<2))){
    triggerScrubDetent()
  }
  wave.classList.toggle('is-fine-scrub',scrub.pull>=0.16)
  syncLensWindowFromPull()
  if(isOpticalLensActive()){
    renderOpticalWaveform(lastSeries)
    readout()
  }else if(scrub.releasing){
    scrub.pull=0
    scrub.pullVel=0
    scrub.releasing=false
    scrub.tier=0
    scrub.lastTick=0
    wave.classList.remove('is-fine-scrub')
    if(vernierRuler){
      vernierRuler.style.opacity='0'
      vernierRuler.replaceChildren()
    }
    render(true)
    return
  }else{
    readout()
  }
  const settled=Math.abs(scrub.pullTarget-scrub.pull)<0.001&&Math.abs(scrub.pullVel)<0.002
  if(!settled){
    scrub.raf=requestAnimationFrame(stepScrubSpring)
  }else{
    const neededSnap=Math.abs(scrub.pullTarget-scrub.pull)>1e-6
    scrub.pull=scrub.pullTarget
    scrub.pullVel=0
    scrub.lastTick=0
    if(scrub.releasing&&scrub.pull<=0.002){
      scrub.pull=0
      scrub.releasing=false
      scrub.tier=0
      wave.classList.remove('is-fine-scrub')
      if(vernierRuler){
        vernierRuler.style.opacity='0'
        vernierRuler.replaceChildren()
      }
      render(true)
    }else if(neededSnap&&isOpticalLensActive()){
      syncLensWindowFromPull()
      renderOpticalWaveform(lastSeries)
      readout()
    }
  }
}
function scheduleScrubTick(){
  if(scrub.raf)return
  scrub.lastTick=performance.now()
  scrub.raf=requestAnimationFrame(stepScrubSpring)
}
function cancelScrubLens(){
  clearTimeout(scrub.cueTimer)
  clearTimeout(scrub.detentTimer)
  if(scrub.raf){cancelAnimationFrame(scrub.raf);scrub.raf=0}
  drag=false
  scrub.active=false
  scrub.releasing=false
  scrub.pullDY=0
  scrub.pullTarget=0
  scrub.pull=0
  scrub.pullVel=0
  scrub.tier=0
  scrub.lastTick=0
  wave.classList.remove('is-scrubbing','is-fine-scrub','show-scrub-cue')
  if(scrubTether)scrubTether.hidden=true
  if(vernierRuler){
    vernierRuler.style.opacity='0'
    vernierRuler.replaceChildren()
  }
}
function readout(){
  if(!visible.length)return
  const offRange=hover===null&&paused&&lockedExpired&&!!lockedFrame
  const lensActive=isOpticalLensActive()
  const fineActive=scrub.pull>=0.16
  const sampleInfo=(lensActive||scrub.active)&&!offRange?sampleAtNS(scrub.scrubNS):null
  const at=hover??chosen
  const s=currentFrame()
  if(!s)return
  const r=s.Resources
  const n=getValue(s)
  const [digits,unit]=parts(n)
  const color=colors[index%5]
  const displayCurveVal=sampleInfo&&valid(sampleInfo.curveVal)?sampleInfo.curveVal:n
  const percentOfScale=valid(displayCurveVal)?displayCurveVal*100/scale:0
  const replay=paused||hover!==null
  const displayUnixMS=sampleInfo&&fineActive?sampleInfo.unixMS:s.UnixMS
  document.body.classList.toggle('replay-view',replay)
  if(readoutMain)readoutMain.style.setProperty('--metric',color)
  updateReadoutDigits(n,digits,unit,!replay&&!drag)
  if(readoutNote)readoutNote.textContent=valid(n)?'':tr('不可用')
  if(modeBadge){
    if(!connected&&frames.length){
      modeBadge.dataset.mode='offline'
      modeBadge.textContent=tr('已断开')
    }else if(replay){
      modeBadge.dataset.mode='replay'
      modeBadge.textContent=tr('回看')+' · '+formatClockMS(displayUnixMS,false)
    }else{
      modeBadge.dataset.mode='live'
      modeBadge.textContent=tr('实时')
    }
  }
  const pos=offRange?0:lensActive
    ?clamp((scrub.scrubNS-scrub.viewStartNS)/Math.max(1e6,scrub.viewDurNS)*100,0,100)
    :at*100/Math.max(1,visible.length-1)
  const sparkPos=offRange?0:at*100/Math.max(1,visible.length-1)
  const showAt=!offRange&&replay
  const sparkX=(sparkPos*1.2).toFixed(1)
  resourceButtons.forEach((b,i)=>{
    b.querySelector('b').textContent=format(getValue(s,i),i)
    const line=b.querySelector('.mini-at')
    if(line){
      line.hidden=!showAt
      if(showAt){line.setAttribute('x1',sparkX);line.setAttribute('x2',sparkX)}
    }
  })
  const activeIndex=offRange?-1:at
  if(peaksLayer){
    ;[...peaksLayer.children].forEach((btn,i)=>{
      btn.setAttribute('aria-pressed',String(currentPeaks[i]?.index===activeIndex))
    })
  }
  if(peakChips){
    for(const chip of peakChips.children){
      if(chip.tagName==='BUTTON')chip.setAttribute('aria-pressed',String(Number(chip.dataset.index)===activeIndex))
    }
  }
  if(!s.ProcessesUnavailable)ratchetCounts(s.Processes,s.Threads)
  updateMomentBar(s,n,replay,displayUnixMS,fineActive)
  $('#processes b').textContent=s.ProcessesUnavailable?'—':s.Processes
  $('#threads b').textContent=s.ProcessesUnavailable?'—':s.Threads.toLocaleString('en-US')
  $('#back').disabled=offRange||at===0
  $('#forward').disabled=!offRange&&at===visible.length-1
  wave.style.setProperty('--at',pos+'%')
  wave.style.setProperty('--height',100-percentOfScale+'%')
  wave.querySelector('.marker').hidden=offRange||!valid(displayCurveVal)
  wave.setAttribute('aria-valuenow',offRange?0:at)
  wave.setAttribute('aria-valuetext',formatClockMS(displayUnixMS,timePrecision==='ms'||fineActive)+' '+format(n))
  const bubble=$('#bubble')
  bubble.hidden=hover===null
  const rect=wave.getBoundingClientRect()
  const markerXpx=rect.left+rect.width*pos/100
  bubble.style.left=Math.max(76,Math.min(innerWidth-76,markerXpx))+'px'
  bubble.style.top=(rect.top+8)+'px'
  bubble.classList.toggle('is-fine',fineActive)
  const bn=ensureBubbleNodes(bubble)
  const [bHMS,bMS]=formatClockParts(displayUnixMS)
  const showBubbleMS=timePrecision==='ms'||fineActive
  bn.clockSizer.textContent=showBubbleMS?'88:88:88.888':'88:88:88'
  bn.hms.textContent=bHMS
  bn.ms.textContent=bMS
  bn.ms.classList.toggle('is-collapsed',!showBubbleMS)
  bn.ms.classList.toggle('is-hot',fineActive)
  bn.badge.hidden=!scrub.active
  if(scrub.active){
    bn.badge.textContent=fineActive?'ms':'s'
    bn.badge.classList.toggle('is-ms',fineActive)
  }
  const delta=intervalLabel(s)
  const showDelta=Boolean(delta||s.Gap)
  bn.deltaSlot.hidden=!showDelta
  if(showDelta){
    bn.deltaEl.className='bubble-span'+(s.Gap?' bubble-gap':'')
    bn.deltaEl.textContent=[delta,s.Gap?tr('缺口'):''].filter(Boolean).join(' · ')
  }else bn.deltaEl.textContent=''
  updateScrubTether(rect,markerXpx)
  const gpu=index===1||index===7||index===8
  let context=gpu?r?.GPUName:index===2&&r?.MemoryTotal?formatMemoryBytes(r.MemoryUsed)+' / '+formatMemoryBytes(r.MemoryTotal):''
  if(index===1&&gpuCards.length)context=gpuButton.textContent
  if(index===9) context='CPU Package 0'
  if(index===10) context=tr('ACPI 最高热区')
  if(resources[index][3]==='B/s'||index>=7) context=(context?context+' · ':'')+tr('满刻度 ')+format(scale)
  if(index===1&&gpuCards.length>1){
    if(!gpuButton.isConnected)gpuCaption.replaceChildren(gpuButton)
  }else gpuCaption.textContent=context||''
}
function render(keepHover=false){
  if(!frames.length)return
  const hoverSeq=keepHover&&hover!==null?visible[hover]?.Sequence??null:null
  const last=frames.at(-1)
  const inSpan=frames.filter(f=>last.ElapsedNS-f.ElapsedNS<span*1e9)
  if(zoom){
    const sliced=inSpan.filter(f=>f.ElapsedNS>=zoom.startNS&&f.ElapsedNS<=zoom.endNS)
    if(sliced.length>=2)visible=sliced
    else{zoom=null;visible=inSpan}
  }else visible=inSpan
  if(zoomReset){
    if(zoom&&visible.length>=2){
      const sec=(visible.at(-1).ElapsedNS-visible[0].ElapsedNS)/1e9
      zoomReset.textContent=tr('局部')+' '+(sec<60?sec.toFixed(1)+'s':agoLabel(sec).replace('−',''))+' · '+tr('重置')
      zoomReset.hidden=false
    }else zoomReset.hidden=true
  }
  if(paused&&lockedSeq!==null){
    const found=visible.findIndex(f=>f.Sequence===lockedSeq)
    if(found>=0){
      chosen=found
      lockedFrame=visible[found]
      lockedExpired=false
    }else{
      chosen=0
      lockedExpired=true
    }
  }else{
    chosen=visible.length-1
    lockedExpired=false
  }
  if(hoverSeq!==null){
    const found=visible.findIndex(f=>f.Sequence===hoverSeq)
    hover=found>=0?found:0
  }else{
    hover=null
  }
  syncCards(last.Resources?.GPUs??visible.findLast(f=>f.Resources?.GPUs?.length)?.Resources.GPUs)
  const series=visible.map(f=>getValue(f))
  lastSeries=series
  const data=series.filter(valid)
  const maximum=Math.max(...data)
  peak=series.lastIndexOf(maximum)
  scale=resources[index][4]||Math.max(1,maximum)
  currentPeaks=findPeaks(visible,series,5)
  syncSlotWatermarks(series)
  const color=colors[index%5]
  wave.style.setProperty('--accent',color)
  renderPeakMarkers()
  renderSideSparks()
  if(isOpticalLensActive()){
    syncLensWindowFromPull()
    renderOpticalWaveform(series)
  }else{
    wave.querySelector('svg').innerHTML=plot(series,scale,color,true)
    const tickPrecise=timePrecision==='ms'&&zoom!==null&&(visible.at(-1).ElapsedNS-visible[0].ElapsedNS)<=60e9
    $('.ticks span').textContent=clock(visible[0],tickPrecise)
    $('.ticks span:last-child').textContent=clock(visible.at(-1),tickPrecise)
    const midTicks=document.querySelectorAll('.ticks .tick-mid')
    if(midTicks.length===2&&visible.length>=4){
      midTicks[0].textContent=clock(visible[Math.floor((visible.length-1)*0.25)],tickPrecise)
      midTicks[1].textContent=clock(visible[Math.floor((visible.length-1)*0.75)],tickPrecise)
    }else midTicks.forEach(el=>{el.textContent=''})
  }
  wave.setAttribute('aria-valuemax',visible.length-1)
  wave.setAttribute('aria-label',resources[index][0]+tr(' 时间轴'))
  $('#title').textContent=resources[index][0]
  const pageTitle='Mimo · '+resources[index][0]
  if(document.title!==pageTitle)document.title=pageTitle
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
  if(!keepHover||hover===null){
    clearTimeout(previewTimer)
    previewed=false
  }
  if(!keepHover||hover===null||previewed)showRows(currentFrame())
  updateNotice()
}
function lock(at){
  if(!visible.length)return
  chosen=Math.max(0,Math.min(visible.length-1,at))
  paused=true
  lockedFrame=visible[chosen]
  lockedSeq=lockedFrame.Sequence
  lockedExpired=false
  render()
}
function resume(){
  cancelScrubLens()
  paused=false
  zoom=null
  lockedSeq=null
  lockedFrame=null
  lockedExpired=false
  render()
  poll()
}
function locate(e){
  const rect=wave.getBoundingClientRect()
  return Math.max(0,Math.min(visible.length-1,Math.round((visible.length-1)*(e.clientX-rect.left)/rect.width)))
}
let pendingMove=0,previewTimer=0,previewed=false
function cancelPreview(){
  clearTimeout(previewTimer)
  cancelAnimationFrame(pendingMove)
  pendingMove=0
  hover=null
}
wave.onpointerdown=e=>{
  if(!visible.length||e.button!==0)return
  cancelPreview()
  clearTimeout(scrub.cueTimer)
  wave.setPointerCapture?.(e.pointerId)
  drag=true
  const rect=wave.getBoundingClientRect()
  const ratio=clamp((e.clientX-rect.left)/Math.max(1,rect.width),0,1)
  scrub.baseStartNS=visible[0].ElapsedNS
  scrub.baseEndNS=visible.at(-1).ElapsedNS
  const baseDur=Math.max(1e9,scrub.baseEndNS-scrub.baseStartNS)
  const catchingMidFlight=scrub.releasing&&scrub.pull>0.002
  scrub.active=true
  scrub.releasing=false
  scrub.grabX=e.clientX
  scrub.grabY=e.clientY
  scrub.lastX=e.clientX
  scrub.lastY=e.clientY
  scrub.pullDY=0
  scrub.pullTarget=0
  scrub.screenRatio=ratio
  if(catchingMidFlight){
    scrub.scrubNS=clamp(scrub.viewStartNS+ratio*scrub.viewDurNS,scrub.baseStartNS,scrub.baseEndNS)
  }else{
    scrub.pull=0
    scrub.pullVel=0
    scrub.tier=0
    scrub.viewStartNS=scrub.baseStartNS
    scrub.viewDurNS=baseDur
    scrub.scrubNS=scrub.baseStartNS+ratio*baseDur
  }
  const info=sampleAtNS(scrub.scrubNS)
  hover=info?info.nearestIndex:locate(e)
  wave.classList.add('is-scrubbing')
  scrub.cueTimer=setTimeout(()=>{
    if(scrub.active&&scrub.pullTarget<0.02&&visible.length>=2)wave.classList.add('show-scrub-cue')
  },140)
  readout()
  if(catchingMidFlight)scheduleScrubTick()
}
wave.onpointerup=e=>{
  if(!drag)return
  drag=false
  const wasLens=isOpticalLensActive()
  const finalIdx=wasLens?(sampleAtNS(scrub.scrubNS)?.nearestIndex??chosen):locate(e)
  scrub.active=false
  clearTimeout(scrub.cueTimer)
  wave.classList.remove('is-scrubbing','show-scrub-cue')
  if(scrubTether)scrubTether.hidden=true
  cancelPreview()
  if(wasLens&&!matchMedia('(prefers-reduced-motion: reduce)').matches){
    scrub.releasing=true
    scrub.pullTarget=0
    scrub.scrubNS=visible[clamp(finalIdx,0,visible.length-1)].ElapsedNS
    lock(finalIdx)
    scheduleScrubTick()
  }else{
    cancelScrubLens()
    lock(finalIdx)
  }
}
wave.onlostpointercapture=()=>{
  if(drag){
    drag=false
    cancelScrubLens()
    cancelPreview()
    readout()
    previewed=false
    refreshRows()
  }
}
wave.onpointermove=e=>{
  if(!visible.length)return
  if(drag&&scrub.active){
    const rect=wave.getBoundingClientRect()
    const w=Math.max(1,rect.width)
    const dx=e.clientX-scrub.lastX
    scrub.lastX=e.clientX
    scrub.lastY=e.clientY
    scrub.pullDY=Math.max(0,e.clientY-scrub.grabY)
    const effectiveDY=Math.max(0,scrub.pullDY-PULL_DEADZONE)
    scrub.pullTarget=clamp(effectiveDY/PULL_RANGE,0,1)
    if(scrub.pullTarget>0.02){
      clearTimeout(scrub.cueTimer)
      wave.classList.remove('show-scrub-cue')
    }
    const baseDur=Math.max(1e9,scrub.baseEndNS-scrub.baseStartNS)
    if(scrub.pull<0.002&&scrub.pullTarget===0){
      const ratio=clamp((e.clientX-rect.left)/w,0,1)
      scrub.screenRatio=ratio
      scrub.scrubNS=scrub.baseStartNS+ratio*baseDur
      scrub.viewStartNS=scrub.baseStartNS
      scrub.viewDurNS=baseDur
    }else{
      const activeDur=Math.max(1e6,scrub.viewDurNS||baseDur)
      scrub.scrubNS=clamp(scrub.scrubNS+(dx/w)*activeDur,scrub.baseStartNS,scrub.baseEndNS)
      // Keep the playhead locked 1:1 to horizontal movement inside the stretched lens, softly panning near edges.
      let ratio=(scrub.scrubNS-scrub.viewStartNS)/activeDur
      const maxStart=Math.max(scrub.baseStartNS,scrub.baseEndNS-activeDur)
      if(ratio<0.08&&scrub.viewStartNS>scrub.baseStartNS){
        scrub.viewStartNS=clamp(scrub.scrubNS-0.08*activeDur,scrub.baseStartNS,maxStart)
        ratio=(scrub.scrubNS-scrub.viewStartNS)/activeDur
      }else if(ratio>0.92&&scrub.viewStartNS<maxStart){
        scrub.viewStartNS=clamp(scrub.scrubNS-0.92*activeDur,scrub.baseStartNS,maxStart)
        ratio=(scrub.scrubNS-scrub.viewStartNS)/activeDur
      }
      scrub.screenRatio=clamp(ratio,0,1)
    }
    const info=sampleAtNS(scrub.scrubNS)
    const nextHover=info?info.nearestIndex:locate(e)
    const changedFrame=hover!==nextHover
    hover=nextHover
    if(changedFrame){
      clearTimeout(previewTimer)
      previewTimer=setTimeout(()=>{
        if(hover!==null&&scrub.active){previewed=true;showRows(visible[hover])}
      },140)
    }
    if(scrub.pullTarget>0||scrub.pull>0.002){
      scheduleScrubTick()
    }
    if(!scrub.raf&&!pendingMove)pendingMove=requestAnimationFrame(()=>{
      pendingMove=0
      if(isOpticalLensActive())renderOpticalWaveform(lastSeries)
      readout()
    })
    return
  }
  const at=locate(e)
  if(hover===at)return
  hover=at
  if(!pendingMove)pendingMove=requestAnimationFrame(()=>{
    pendingMove=0
    readout()
    clearTimeout(previewTimer)
    // Do not reorder the table on every pointer event.
    previewTimer=setTimeout(()=>{
      if(hover!==null&&!drag){previewed=true;showRows(visible[hover])}
    },140)
  })
}
wave.onpointerleave=()=>{if(!drag){
  cancelPreview()
  readout()
  if(previewed){previewed=false;refreshRows()}
}}
wave.onwheel=e=>{
  if(frames.length<3)return
  e.preventDefault()
  const rect=wave.getBoundingClientRect()
  const ratio=(e.clientX-rect.left)/Math.max(1,rect.width)
  zoomAround(ratio,e.deltaY<0?0.65:1.5)
}
wave.ondblclick=e=>{
  if(zoom){resetZoom();return}
  const rect=wave.getBoundingClientRect()
  const ratio=(e.clientX-rect.left)/Math.max(1,rect.width)
  const fullDur=Math.max(1e9,(visible.at(-1)?.ElapsedNS??0)-(visible[0]?.ElapsedNS??0))
  zoomAround(ratio,Math.min(0.5,30e9/fullDur))
}
wave.onkeydown=e=>{
  if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){
    e.preventDefault()
    const next=paused&&lockedExpired
      ?({ArrowLeft:0,ArrowRight:0,Home:0,End:visible.length-1})[e.key]
      :({ArrowLeft:chosen-1,ArrowRight:chosen+1,Home:0,End:visible.length-1})[e.key]
    lock(next)
  }else if(e.key==='+'||e.key==='='){
    e.preventDefault()
    zoomAround((hover??chosen)/Math.max(1,visible.length-1),0.65)
  }else if(e.key==='-'||e.key==='_'){
    e.preventDefault()
    zoomAround((hover??chosen)/Math.max(1,visible.length-1),1.5)
  }else if(e.key==='0'&&zoom){
    e.preventDefault()
    resetZoom()
  }
}
$('#play').onclick=()=>paused?resume():lock(chosen)
$('#back').onclick=()=>lock(chosen-1)
$('#forward').onclick=()=>lock(paused&&lockedExpired?0:chosen+1)
if(resumeLive)resumeLive.onclick=()=>resume()
document.querySelectorAll('[data-rank]').forEach(b=>b.onclick=()=>{rank=b.dataset.rank;resetSort();if(rank==='quality')resetFilter();render()})
document.querySelectorAll('[data-range]').forEach(b=>b.onclick=()=>{
  cancelScrubLens()
  span=+b.dataset.range
  zoom=null
  render()
})
$('#export').onclick=async()=>{
  if(!visible.length)return
  const a=document.createElement('a')
  const range=visible
  const payload=JSON.stringify({Version:1,Session:session,Samples:await Promise.all(range.map(fullFrame))})
  a.href=URL.createObjectURL(new Blob([payload],{type:'application/json'}))
  a.download='Mimo-'+range.at(-1).UnixMS+'.json'
  a.click()
  setTimeout(()=>URL.revokeObjectURL(a.href),2000)
}
document.onkeydown=e=>{
  if(e.key!=='Escape'||sortMenu.matches(':popover-open')||peaksMenu?.matches(':popover-open')||document.querySelector('dialog[open]'))return
  if($('#summary .pinned'))unpin()
  else resume()
}
window.addEventListener('resize',readout)
window.addEventListener('scroll',()=>{if(visible.length && !$('#bubble').hidden)$('#bubble').style.top=(wave.getBoundingClientRect().top+8)+'px'})
let busy=false
const bootTime=performance.now()
let finishing=false
function finishBoot(){
  if(finishing)return
  finishing=true
  clearTimeout(bootTimeout)
  const loader=$('#loader')
  loader.classList.add('ready')
  setTimeout(()=>loader.remove(),180)
}
const bootTimeout=setTimeout(finishBoot,4000)
async function poll(){
  if(busy||document.hidden)return
  busy=true
  const after=frames.at(-1)?.Sequence??0
  const selectionVersion=gpuVersion
  const targets=watched
  let payload
  try{
    const params=new URLSearchParams({after})
    const detail=detailMetric()
    if(detail&&detail!=='GPUProcess')params.append('detail',detail)
    const res=await fetch('/api/samples?'+params,{signal:AbortSignal.timeout(4000),
      ...(targets.length?{method:'POST',body:JSON.stringify(targets)}:{})})
    if(!res.ok)throw Error()
    payload=await res.json()
    if(!payload.Status?.Running)throw Error()
  }catch{
    finishBoot()
    connected=false
    document.body.classList.toggle('offline',true)
    updateNotice()
    busy=false
    return
  }
  try{
    const {Started,Status:status,Samples:batch,Watch,GPU,GPUPinned}=payload
    if(session && (session!==Started||status.Sequence<after)){
      frames=[]
      visible=[]
      session=''
      paused=false
      lockedSeq=null
      lockedFrame=null
      lockedExpired=false
      hover=null
      connected=true
      renderError=false
      return
    }
    session=Started
    connected=true
    $('#signal').title=tr('每秒采样')
    if(batch?.length){
      if(GPU&&!gpuPending&&selectionVersion===gpuVersion){
        if(!gpuID&&!GPUPinned){
          let legacy
          try{legacy=localStorage.getItem('mimo.gpu')}catch{}
          if(legacy&&batch.findLast(f=>f.Resources?.GPUs?.length)?.Resources.GPUs.some(a=>a.ID===legacy))chooseGPU(legacy)
        }
        if(!gpuPending)gpuID=GPU
      }
      finishBoot()
      if(Watch)batch.at(-1).Watch=Object.fromEntries(targets.map((t,i)=>[watchKey(t),Watch[i]]))
      frames=frames.concat(batch).slice(-historyLimit)
      archiveRows(frames)
      render(true)
    }
    renderError=false
  }catch(err){
    renderError=true
    console.error('Mimo render error:',err)
  }finally{
    document.body.classList.toggle('offline',!connected)
    updateNotice()
    busy=false
  }
}
document.addEventListener('visibilitychange',poll)
poll()
setInterval(poll,1000)
