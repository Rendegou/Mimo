const threadDialog=$('#thread-list')
const query=threadDialog.querySelector('input')
const tree=$('.thread-scroll')
const watchTab=$('[data-rank=watch]')
const watchKey=t=>JSON.stringify([t.Name,t.PID,t.TID,t.Created])
const watchLabel=t=>t.TID?'TID '+t.TID:t.PID?'PID '+t.PID:t.Name
const storageKey='mimo.watch.v1'
let watched=[]
try{
  const current=localStorage.getItem(storageKey)
  const saved=JSON.parse(current??localStorage.getItem('threadsmonitor.watch.v1'))
  if(Array.isArray(saved))watched=saved.filter(t=>typeof t?.Name==='string' && /^\d+$/.test(t.Created)).slice(0,128)
  if(current===null&&Array.isArray(saved))localStorage.setItem(storageKey,JSON.stringify(watched))
}catch{}
// Only app-level subscriptions follow the executable rename. Never retarget an instance.
if(window.hostOS==='windows' && watched.some(t=>!t.PID && /^threadsmonitor\.exe$/i.test(t.Name))){
  const migrated=watched.map(t=>!t.PID && /^threadsmonitor\.exe$/i.test(t.Name)?{...t,Name:'Mimo.exe'}:t)
  watched=[...new Map(migrated.map(t=>[watchKey(t),t])).values()]
  try{localStorage.setItem(storageKey,JSON.stringify(watched))}catch{}
}
watchTab.hidden=!watched.length
let draft,request,groups=[],snapshot
function element(tag,cls,text){
  const node=document.createElement(tag)
  node.className=cls
  if(text!=null)node.textContent=text
  return node
}
function updatePicks(){
  const picks=$('#picks')
  picks.replaceChildren()
  for(const [key,target] of draft){
    const chip=element('button','chip',watchLabel(target)+'  ×')
    chip.title=target.Name+' · '+tr('移除')
    chip.onclick=()=>{draft.delete(key);updatePicks()}
    picks.append(chip)
  }
  $('#selection-count').textContent=draft.size?tr('已选择')+' · '+draft.size+' / 128':tr('选择监控对象')
  $('#clear-picks').hidden=!draft.size
  $('#apply-picks').disabled=!draft.size&&!watched.length
  for(const button of tree.querySelectorAll('.pick')){
    const on=draft.has(button.dataset.id)
    button.setAttribute('aria-pressed',on)
    button.classList.toggle('checked',on)
    button.disabled=!on && draft.size>=128
  }
}
function toggleTarget(target){
  const key=watchKey(target)
  if(draft.has(key))draft.delete(key)
  else if(draft.size<128)draft.set(key,target)
  updatePicks()
}
function groupSnapshot(data){
  const byName=new Map(),byPID=new Map()
  for(const id of Object.keys(data.Names)){
      const pid=Number(id)
      const name=data.Names[pid]||'PID '+pid
      const key=name.toLowerCase()
      let group=byName.get(key)
      if(!group){
        group={target:{Name:name,PID:0,TID:0,Created:'0'},children:[],delta:-1}
        byName.set(key,group)
      }
      const process={target:{Name:name,PID:pid,TID:0,Created:data.ProcessIDs[pid]},children:[],delta:data.ProcessDelta[pid]}
      if(process.delta>=0)group.delta=Math.max(0,group.delta)+process.delta
      group.children.push(process)
      byPID.set(pid,process)
  }
  for(const thread of data.Rows){
    const pid=thread.PID,process=byPID.get(pid)
    if(!process)continue
    process.children.push({target:{Name:process.target.Name,PID:pid,TID:thread.TID,Created:thread.Created},delta:thread.Delta})
  }
  const sort=(a,b)=>b.delta-a.delta||a.target.PID-b.target.PID||a.target.TID-b.target.TID||a.target.Name.localeCompare(b.target.Name)
  for(const p of byPID.values())p.children.sort(sort)
  for(const g of byName.values())g.children.sort(sort)
  return [...byName.values()].sort(sort)
}
function branch(parent,items,depth,expand=false){
  let offset=0
  function more(){
    const batch=items.slice(offset,offset+40)
    offset+=batch.length
    for(const item of batch){
      const t=item.target
      const block=element('div','branch')
      const row=element('div','choice')
      const label=element('button','node')
      const twist=element('span','twist')
      if(item.children?.length)twist.innerHTML='<svg viewBox="0 0 16 16"><path d="m6 4 4 4-4 4"/></svg>'
      label.append(twist)
      const glyph=element('span','app-glyph')
      const fallback=depth===0&&/^(system|dwm|svchost|memory compression|msmpeng|registry)\b/i.test(t.Name)?'cpu':['app-window','layers','audio-lines'][depth]
      glyph.append(makeIcon(fallback))
      if(!depth && window.hostOS==='windows'){
        const img=new Image()
        img.alt=''
        img.loading='lazy'
        img.onload=()=>glyph.replaceChildren(img)
        img.onerror=()=>img.remove()
        img.src='/api/icon/'+item.children[0].target.PID
        glyph.append(img)
      }
      const name=element('span','node-name',depth?watchLabel(t):t.Name.replace(/\.exe$/i,''))
      name.title=t.Name
      label.append(glyph,name)
      if(item.children&&item.children.length>1){
        const count=element('small','',item.children.length)
        count.title=count.textContent+' '+tr(depth?'个线程':'个进程')
        label.append(count)
      }
      const cpu=element('span','share',item.delta<0?'—':(100*item.delta/snapshot.Total).toFixed(depth===2?3:2)+'%')
      if(item.delta>=0)cpu.title=(item.delta/10000).toFixed(3)+' ms'
      const pick=element('button','pick')
      pick.innerHTML='<svg viewBox="0 0 20 20"><path d="M4 10h12M10 4v12"/><path d="m4 10 4 4 8-8"/></svg>'
      pick.dataset.id=watchKey(t)
      pick.setAttribute('aria-label',tr('关注')+' '+watchLabel(t))
      pick.onclick=()=>toggleTarget(t)
      const level=element('span','usage')
      level.style.setProperty('--amount',Math.min(100,Math.max(0,item.delta)/Math.max(1,groups[0]?.delta||1)*100)+'%')
      row.append(label,level,cpu,pick)
      block.append(row)
      parent.append(block)
      if(item.children?.length){
        label.setAttribute('aria-expanded','false')
        label.onclick=()=>{
          const old=block.querySelector(':scope > .children')
          if(old){old.remove();label.setAttribute('aria-expanded','false');return}
          const sub=element('div','children')
          block.append(sub)
          label.setAttribute('aria-expanded','true')
          branch(sub,item.children,depth+1,expand)
          updatePicks()
        }
        if(expand)label.click()
      }else label.onclick=pick.onclick
      const guide=()=>parent.style.setProperty('--end',(block.offsetTop+row.offsetHeight/2)+'px')
      row.onpointerenter=guide
      row.onfocusin=guide
    }
    if(offset<items.length){
      const button=element('button','more',tr('加载更多')+'  ·  '+(items.length-offset))
      button.onclick=()=>{button.remove();more();updatePicks()}
      parent.append(button)
    }
  }
  more()
}
function emptyList(root,title,detail,action,reset){
  const panel=element('div','list-empty')
  panel.setAttribute('role','status')
  const mark=element('div','empty-mark')
  mark.innerHTML='<svg viewBox="0 0 56 48" aria-hidden="true"><path d="M8 33a15 15 0 0 1 30 0" fill="currentColor"/><circle cx="20" cy="26" r="3.2"/><circle cx="28" cy="26" r="3.2"/><path d="M5 33h35M38 18l5-5m-10 2 1-6m6 14 7-1" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>'
  panel.append(mark,element('strong','',title))
  if(detail)panel.append(element('span','',detail))
  if(reset){
    const button=element('button','',action)
    button.onclick=reset
    panel.append(button)
  }
  root.replaceChildren(panel)
}
function filterThreads(){
  if(!snapshot)return
  const q=query.value.trim().toLowerCase()
  const numeric=/^\d+$/.test(q)
  let items=groups
  if(numeric){
    items=groups.map(g=>({...g,children:g.children.map(p=>p.target.PID===+q?p:
      {...p,children:p.children.filter(t=>t.target.TID===+q)}).filter(p=>p.target.PID===+q||p.children.length)})).filter(g=>g.children.length)
  }else if(q)items=groups.filter(g=>g.target.Name.toLowerCase().includes(q))
  tree.replaceChildren()
  tree.scrollTop=0
  $('#thread-info').textContent=q?items.length+' / '+groups.length:groups.length.toLocaleString()
  $('.tree-head>span:last-child').hidden=!items.length
  if(!items.length){
    if(q)emptyList(tree,tr('没有匹配项'),tr('试试应用名称、PID 或 TID'),tr('清除搜索'),()=>{
      query.value='';filterThreads();query.focus()
    })
    else emptyList(tree,tr('暂无可用进程'),'',tr('刷新快照'),loadThreads)
  }
  branch(tree,items,0,numeric)
  updatePicks()
}
async function loadThreads(){
  request?.abort()
  const controller=request=new AbortController()
  $('#refresh-list').disabled=true
  $('#thread-info').textContent=tr('读取当前快照…')
  try{
    const response=await fetch('/api/threads',{signal:controller.signal})
    if(!response.ok)throw Error()
    const data=await response.json()
    if(request!==controller)return
    snapshot=data
    groups=groupSnapshot(data)
    $('#thread-info').textContent=groups.length.toLocaleString()
    $('#thread-info').title=time(data.CapturedMS/1000)+' · '+Object.keys(data.Names).length+' '+tr('个进程')+' · '+data.Rows.length.toLocaleString()+' '+tr('个线程')
    filterThreads()
  }catch{
    if(request===controller)$('#thread-info').textContent=snapshot?tr('刷新失败，显示上次快照'):tr('暂无有效采样，请稍后刷新')
  }finally{if(request===controller)$('#refresh-list').disabled=false}
}
$('#all-threads').onclick=()=>{
  draft=new Map(watched.map(t=>[watchKey(t),t]))
  query.value=''
  $('.tree-head>span:last-child').hidden=false
  updatePicks()
  $('#thread-title').textContent=tr('应用与线程')
  threadDialog.showModal()
  loadThreads()
}
$('#clear-picks').onclick=()=>{draft.clear();updatePicks()}
$('#apply-picks').onclick=()=>{
  const next=[...draft.values()]
  try{localStorage.setItem(storageKey,JSON.stringify(next))}
  catch{$('#thread-info').textContent=tr('保存失败');return}
  watched=next
  watchTab.hidden=!watched.length
  resetFilter()
  rank=watched.length?'watch':index===2?'memory':'cpu'
  resetSort()
  threadDialog.close()
  resume()
}
$('#refresh-list').onclick=loadThreads
$('#dismiss').onclick=()=>threadDialog.close()
query.oninput=filterThreads
threadDialog.onclose=()=>{
  request?.abort()
  request=snapshot=draft=null
  groups=[]
  tree.replaceChildren()
  $('#picks').replaceChildren()
  poll()
}
