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
const peaksToggle=$('#peaks-toggle'),peaksMenu=$('#peaks-menu'),zoomReset=$('#zoom-reset')
const processDialog=$('#process-detail')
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
  if(!peaksLayer)return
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
    b.setAttribute('aria-pressed',String((hover??chosen)===p.index&&!(hover===null&&paused&&lockedExpired)))
    b.onpointerdown=e=>e.stopPropagation()
    b.onclick=()=>lock(p.index)
    return b
  }))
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
}

let pageMotion
function switchResource(next){
  if(index===next)return
  const direction=next>index?1:-1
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
setFace(face)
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
const dialStrong=$('#dial strong')
const dialTween={raf:0,value:null,metric:-1,unit:''}
function paintDialDigits(digits,unit){
  let suffix=dialStrong.querySelector('sub')
  if(!suffix)suffix=document.createElement('sub')
  suffix.textContent=unit
  dialStrong.replaceChildren(digits,suffix)
  dialStrong.style.fontSize=digits.length>6?'12cqw':''
}
function updateDialDigits(n,digits,unit,animate){
  if(dialTween.raf){cancelAnimationFrame(dialTween.raf);dialTween.raf=0}
  const canTween=animate&&valid(n)&&valid(dialTween.value)
    &&dialTween.metric===index&&dialTween.unit===unit
    &&digits!=='<0.01'&&Math.abs(n-dialTween.value)>1e-4
    &&!matchMedia('(prefers-reduced-motion: reduce)').matches
  dialTween.metric=index
  dialTween.unit=unit
  if(!canTween){
    dialTween.value=valid(n)?n:null
    paintDialDigits(digits,unit)
    return
  }
  const from=dialTween.value,to=n,metricIndex=index,start=performance.now(),duration=300
  const step=now=>{
    const t=Math.min(1,Math.max(0,(now-start)/duration))
    const eased=1-(1-t)**3
    const current=t>=1?to:from+(to-from)*eased
    dialTween.value=current
    const [text,curUnit]=t>=1?[digits,unit]:parts(current,metricIndex)
    paintDialDigits(curUnit===unit?text:digits,unit)
    if(t<1)dialTween.raf=requestAnimationFrame(step)
    else dialTween.raf=0
  }
  dialTween.raf=requestAnimationFrame(step)
}
function readout(){
  if(!visible.length)return
  const offRange=hover===null&&paused&&lockedExpired&&!!lockedFrame
  const at=hover??chosen
  const s=currentFrame()
  if(!s)return
  const r=s.Resources
  const n=getValue(s)
  const [digits,unit]=parts(n)
  const color=colors[index%5]
  const percentOfScale=valid(n)?n*100/scale:0
  dial.style.setProperty('--dial',color)
  dial.dataset.wide=unit!=='%'
  const top=s.Top||[]
  const values=top.map(p=>percent(p.CPU)??0)
  const segmentColors=top.map((_,i)=>colors[i]??otherColor)
  paintFace({values,cpu:n??0,colors:segmentColors},percentOfScale,index===0?null:index%5,false,colors)
  updateDialDigits(n,digits,unit,!paused&&hover===null&&!drag)
  $('#dial span').textContent=valid(n)?'':tr('不可用')
  const pos=offRange?0:at*100/Math.max(1,visible.length-1)
  const showAt=!offRange&&(paused||hover!==null)
  const sparkX=(pos*1.2).toFixed(1)
  resourceButtons.forEach((b,i)=>{
    b.querySelector('b').textContent=format(getValue(s,i),i)
    const line=b.querySelector('.mini-at')
    if(line){
      line.hidden=!showAt
      if(showAt){line.setAttribute('x1',sparkX);line.setAttribute('x2',sparkX)}
    }
  })
  if(peaksLayer){
    const activeIndex=offRange?-1:at
    ;[...peaksLayer.children].forEach((btn,i)=>{
      btn.setAttribute('aria-pressed',String(currentPeaks[i]?.index===activeIndex))
    })
  }
  $('#processes b').textContent=s.ProcessesUnavailable?'—':s.Processes
  $('#threads b').textContent=s.ProcessesUnavailable?'—':s.Threads.toLocaleString('en-US')
  $('#back').disabled=offRange||at===0
  $('#forward').disabled=!offRange&&at===visible.length-1
  wave.style.setProperty('--at',pos+'%')
  wave.style.setProperty('--height',100-percentOfScale+'%')
  wave.querySelector('.marker').hidden=offRange||!valid(n)
  wave.setAttribute('aria-valuenow',offRange?0:at)
  wave.setAttribute('aria-valuetext',clock(s)+' '+format(n))
  const bubble=$('#bubble')
  bubble.hidden=!paused && hover===null
  const rect=wave.getBoundingClientRect()
  bubble.style.left=Math.max(76,Math.min(innerWidth-76,rect.left+rect.width*pos/100))+'px'
  bubble.style.top=Math.max(6,rect.top-32)+'px'
  const delta=intervalLabel(s)
  if(delta||s.Gap){
    const main=document.createElement('span')
    main.textContent=clock(s)
    const meta=document.createElement('span')
    meta.className='bubble-span'+(s.Gap?' bubble-gap':'')
    meta.textContent=[delta,s.Gap?tr('缺口'):''].filter(Boolean).join(' · ')
    bubble.replaceChildren(main,meta)
  }else bubble.textContent=clock(s)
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
  const data=series.filter(valid)
  const maximum=Math.max(...data)
  peak=series.lastIndexOf(maximum)
  scale=resources[index][4]||Math.max(1,maximum)
  currentPeaks=findPeaks(visible,series,5)
  const color=colors[index%5]
  wave.style.setProperty('--accent',color)
  wave.querySelector('svg').innerHTML=plot(series,scale,color,true)
  renderPeakMarkers()
  renderSideSparks()
  wave.setAttribute('aria-valuemax',visible.length-1)
  wave.setAttribute('aria-label',resources[index][0]+tr(' 时间轴'))
  $('#title').textContent=resources[index][0]
  const pageTitle='Mimo · '+resources[index][0]
  if(document.title!==pageTitle)document.title=pageTitle
  const tickPrecise=timePrecision==='ms'&&zoom!==null&&(visible.at(-1).ElapsedNS-visible[0].ElapsedNS)<=60e9
  $('.ticks span').textContent=clock(visible[0],tickPrecise)
  $('.ticks span:last-child').textContent=clock(visible.at(-1),tickPrecise)
  const midTicks=document.querySelectorAll('.ticks .tick-mid')
  if(midTicks.length===2&&visible.length>=4){
    midTicks[0].textContent=clock(visible[Math.floor((visible.length-1)*0.25)],tickPrecise)
    midTicks[1].textContent=clock(visible[Math.floor((visible.length-1)*0.75)],tickPrecise)
  }else midTicks.forEach(el=>{el.textContent=''})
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
  if(drag){drag=false;cancelPreview();readout();previewed=false;refreshRows()}
}
wave.onpointermove=e=>{
  if(!visible.length)return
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
faceButtons.forEach(b=>b.onclick=()=>{setFace(b.dataset.face);readout()})
document.querySelectorAll('[data-rank]').forEach(b=>b.onclick=()=>{rank=b.dataset.rank;resetSort();if(rank==='quality')resetFilter();render()})
document.querySelectorAll('[data-range]').forEach(b=>b.onclick=()=>{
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
window.addEventListener('scroll',()=>{if(visible.length && !$('#bubble').hidden)$('#bubble').style.top=Math.max(6,wave.getBoundingClientRect().top-32)+'px'})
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
