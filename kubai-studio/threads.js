const threadDialog=$('#thread-list')
const query=threadDialog.querySelector('input[type=search]')
const pageInput=$('#page-number')
const pageSize=25
let snapshot=null
let matches=[]
let page=1
let request=null

function renderPage(next){
  const count=matches.length
  const pages=Math.max(1,Math.ceil(count/pageSize))
  page=Math.min(pages,Math.max(1,Math.floor(next)||1))
  const start=(page-1)*pageSize
  const body=threadDialog.querySelector('tbody')
  const fragment=document.createDocumentFragment()
  for(const row of matches.slice(start,start+pageSize)){
    const tr=document.createElement('tr')
    const timeLabel=row.Delta<0?'—':(row.Delta/10000).toFixed(3)+' ms'
    const cpu=row.Delta<0?'—':(100*row.Delta/snapshot.Total).toFixed(3)+'%'
    for(const value of [snapshot.Names[row.PID]||tr('系统进程'),row.PID,row.TID,timeLabel,cpu]){
      const cell=tr.insertCell()
      cell.textContent=value
      cell.title=String(value)
    }
    fragment.append(tr)
  }
  body.replaceChildren(fragment)
  $('.thread-scroll').scrollTop=0
  $('#thread-count').textContent=count?(start+1)+'–'+Math.min(start+pageSize,count)+' / '+count.toLocaleString('en-US'):snapshot?tr('没有匹配的线程'):''
  pageInput.value=page
  pageInput.max=pages
  pageInput.disabled=pages===1
  $('#page-total').textContent='/ '+pages
  $('#previous-page').disabled=page<=1
  $('#next-page').disabled=page>=pages
}

function filterThreads(){
  if(!snapshot)return
  const text=query.value.trim().toLowerCase()
  const names=snapshot.Names
  const numeric=/^\d+$/.test(text)
  matches=!text?snapshot.Rows:snapshot.Rows.filter(row=>numeric
    ?row.PID===Number(text)||row.TID===Number(text)
    :names[row.PID]?.toLowerCase().includes(text))
  renderPage(1)
}

async function loadThreads(){
  const controller=new AbortController()
  request?.abort()
  request=controller
  $('#refresh-list').disabled=true
  $('#thread-info').textContent=tr('读取当前快照…')
  try{
    const response=await fetch('/api/threads',{signal:controller.signal})
    if(!response.ok)throw Error()
    const result=await response.json()
    if(request!==controller)return
    snapshot=result
    snapshot.Rows.sort((a,b)=>b.Delta-a.Delta||a.PID-b.PID||a.TID-b.TID)
    $('#thread-info').textContent=tr('本机快照 · ')+time(snapshot.CapturedMS/1000)+' · '+snapshot.Rows.length.toLocaleString('en-US')+tr(' 个线程')
    filterThreads()
  }catch{
    if(request===controller)$('#thread-info').textContent=snapshot?tr('刷新失败，显示上次快照'):tr('暂无有效采样，请稍后刷新')
  }finally{
    if(request===controller)$('#refresh-list').disabled=false
  }
}

$('#all-threads').onclick=()=>{
  query.value=''
  renderPage(1)
  threadDialog.showModal()
  loadThreads()
}
$('#refresh-list').onclick=loadThreads
$('#dismiss').onclick=()=>threadDialog.close()
query.oninput=filterThreads
$('#previous-page').onclick=()=>renderPage(page-1)
$('#next-page').onclick=()=>renderPage(page+1)
pageInput.onchange=()=>renderPage(pageInput.valueAsNumber)
pageInput.onkeydown=e=>{if(e.key==='Enter')pageInput.blur()}
threadDialog.onclose=()=>{
  request?.abort()
  request=null
  snapshot=null
  matches=[]
  threadDialog.querySelector('tbody').replaceChildren()
  poll()
}
