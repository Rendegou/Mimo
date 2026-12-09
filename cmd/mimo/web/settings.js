// The first colour is the primary chart colour. Companion colours distinguish resources.
const palettes={
  sky:['晴空',['#74b5ff','#a5a2ff','#f4b575','#e299bd','#67cbb6'],['#246ac4','#6657c5','#ad6419','#b04074','#087e71']],
  mint:['薄荷',['#64d6b3','#7abce8','#d8c67e','#b6a6fa','#ec9e97'],['#078367','#2574af','#92721d','#7250c2','#b34d45']],
  iris:['鸢尾',['#b3a2ff','#f09cc3','#7bbdf2','#eeb97d','#77cdb3'],['#7755c8','#ba4782','#286eb3','#a45e0b','#127859']],
  peach:['蜜桃',['#ff9f8e','#edc375','#e896ba','#b4a7ff','#80d0d4'],['#c3513d','#9b680e','#af477e','#7452b7','#15767e']],
  amber:['琥珀',['#f8bd64','#ec8f79','#97c49c','#93b6fc','#dca9ea'],['#a86408','#b64936','#387944','#3267b4','#8a449b']]
}
const settings=$('#settings'),systemLight=matchMedia('(prefers-color-scheme: light)')
const startupButton=$('#startup'),settingsError=$('#settings-error')
let mode='dark',palette='sky'
try{
  const saved=JSON.parse(localStorage.getItem('mimo.appearance'))
  if(['dark','light','system'].includes(saved?.mode))mode=saved.mode
  if(Object.hasOwn(palettes,saved?.palette))palette=saved.palette
}catch{}
function settingsMessage(key){
  settingsError.hidden=!key
  settingsError.textContent=key?tr(key):''
}
function applyAppearance(save=false){
  const light=mode==='light'||(mode==='system'&&systemLight.matches)
  document.documentElement.dataset.theme=light?'light':'dark'
  const [name,darkSet,lightSet]=palettes[palette]
  colors.splice(0,colors.length,...(light?lightSet:darkSet))
  document.body.style.setProperty('--accent',colors[0])
  document.body.style.setProperty('--companion',colors[1])
  resourceButtons.forEach((button,i)=>button.style.setProperty('--key',colors[i%colors.length]))
  $('#palette-name').textContent=tr(name)
  settings.querySelectorAll('[data-mode]').forEach(b=>b.setAttribute('aria-pressed',b.dataset.mode===mode))
  settings.querySelectorAll('[data-palette]').forEach(b=>{
    b.setAttribute('aria-pressed',b.dataset.palette===palette)
    b.style.setProperty('--swatch',palettes[b.dataset.palette][light?2:1][0])
  })
  if(frames.length){
    $('#rows').replaceChildren()
    render()
  }
  if(save){
    try{localStorage.setItem('mimo.appearance',JSON.stringify({mode,palette}))}
    catch{settingsMessage('外观偏好保存失败')}
  }
}
for(const b of settings.querySelectorAll('[data-mode]')){
  b.querySelector('span').innerHTML='<svg viewBox="0 0 108 60" aria-hidden="true"><rect width="108" height="60" fill="var(--preview)"/><path d="M0 0h28v60H0z" fill="var(--preview-side)"/><path d="M7 11h14M7 28h14M7 36h10M37 11h19" stroke="var(--preview-text)" stroke-width="3" stroke-linecap="round"/><path d="M7 20h14" stroke="var(--accent)" stroke-width="3" stroke-linecap="round"/><path d="M37 44l9-9 8 4 13-18 12 14 8-6 11 10v10H37Z" fill="var(--accent)" opacity=".16"/><path d="M37 44l9-9 8 4 13-18 12 14 8-6 11 10" stroke="var(--accent)" stroke-width="2.2" stroke-linejoin="round" fill="none"/></svg>'
  if(b.dataset.mode==='system')b.firstElementChild.append(b.querySelector('svg').cloneNode(true))
  b.onclick=()=>{mode=b.dataset.mode;applyAppearance(true)}
}
for(const [key,[name]] of Object.entries(palettes)){
  const b=document.createElement('button')
  b.dataset.palette=key
  b.title=tr(name)
  b.setAttribute('aria-label',b.title)
  b.innerHTML='<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3 3 7-7"/></svg>'
  b.onclick=()=>{palette=key;applyAppearance(true)}
  $('#palettes').append(b)
}
systemLight.addEventListener('change',()=>{if(mode==='system')applyAppearance()})
applyAppearance()
let pendingStartup=false
async function syncStartup(value){
  if(pendingStartup)return
  pendingStartup=true
  startupButton.disabled=true
  settingsMessage('')
  try{
    const response=await fetch('/api/startup',value===undefined?{cache:'no-store'}:{method:'POST',headers:{'X-Mimo-Startup':String(value)}})
    if(!response.ok)throw Error()
    const enabled=await response.json()
    if(typeof enabled!=='boolean'||(value!==undefined&&enabled!==value))throw Error()
    startupButton.setAttribute('aria-checked',enabled)
    startupButton.disabled=false
  }catch{
    settingsMessage(value===undefined?'无法读取登录项，请重新打开设置':'无法更新登录项，请检查系统权限')
    startupButton.disabled=value===undefined
  }finally{pendingStartup=false}
}
startupButton.onclick=()=>syncStartup(startupButton.getAttribute('aria-checked')!=='true')
$('#open-settings').onclick=()=>{
  settings.showModal()
  syncStartup()
  syncMCP()
  if(document.body.classList.contains('desktop'))runUpdate('status')
}
$('#settings-close').onclick=()=>settings.close()
settings.onclick=e=>{
  if(e.target!==settings)return
  const r=settings.getBoundingClientRect()
  if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)settings.close()
}
const mcpSwitch=$('#mcp'),mcpInfo=$('#mcp-info'),copyMCP=$('#mcp-copy')
async function syncMCP(action){
  mcpSwitch.disabled=true
  settingsMessage('')
  try{
    const res=await fetch('/api/mcp',action===undefined?{cache:'no-store'}:{method:'POST',headers:{'X-Mimo-MCP':action}})
    if(!res.ok)throw Error()
    const {enabled,failed}=await res.json()
    mcpSwitch.setAttribute('aria-checked',enabled)
    mcpInfo.hidden=!enabled
    mcpInfo.querySelector('small').textContent='127.0.0.1:18762/mcp'
    copyMCP.textContent=tr('复制配置')
    if(failed)throw Error()
  }catch{settingsMessage('MCP 不可用，请检查端口 18762 和配置目录')}
  finally{mcpSwitch.disabled=false}
}
mcpSwitch.onclick=()=>syncMCP(String(mcpSwitch.getAttribute('aria-checked')!=='true'))
copyMCP.onclick=async()=>{
  try{
    const res=await fetch('/api/mcp',{method:'POST',headers:{'X-Mimo-MCP':'copy'}})
    if(!res.ok)throw Error()
    const config=JSON.stringify(await res.json(),null,2)
    try{await navigator.clipboard.writeText(config)}
    catch{
      const tmp=document.createElement('textarea')
      tmp.value=config
      settings.append(tmp)
      tmp.select()
      const ok=document.execCommand('copy')
      tmp.remove()
      if(!ok)throw Error()
    }
    copyMCP.textContent=tr('已复制')
    setTimeout(()=>copyMCP.textContent=tr('复制配置'),1800)
  }catch{settingsMessage('复制失败，请重试')}
}

const settingsTabs=[...settings.querySelectorAll('.settings-nav [role=tab]')]
const settingsPanes=[...settings.querySelectorAll('.settings-pane')]
const rateButtons=settings.querySelectorAll('[data-rate]')
const rateTriggers=settings.querySelectorAll('[data-rate-select]')
const unitMenu=$('#unit-menu')
let activeUnitTrigger=null
function switchSettingsTab(name){
  if(unitMenu?.matches(':popover-open'))unitMenu.hidePopover()
  for(const tab of settingsTabs){
    const active=tab.dataset.tab===name
    tab.setAttribute('aria-selected',active)
    if(active)$('#settings-section-title').textContent=tab.querySelector('span').textContent
  }
  for(const pane of settingsPanes){
    pane.hidden=pane.dataset.pane!==name
  }
}
settingsTabs.forEach(tab=>{tab.onclick=()=>switchSettingsTab(tab.dataset.tab)})
switchSettingsTab('appearance')
if(window.hostOS!=='windows'){
  settings.querySelectorAll('[data-windows-only]').forEach(el=>{el.hidden=true})
}
const unitLabelText=v=>v==='auto'?tr('自动'):v
function refreshUnits(busy=false){
  for(const group of rateButtons){
    for(const b of group.children){
      b.disabled=busy
      b.setAttribute('aria-pressed',b.value===rateSettings.current[group.dataset.rate])
    }
  }
  for(const trigger of rateTriggers){
    trigger.disabled=busy
    const cur=rateSettings.current[trigger.dataset.rateSelect]??''
    trigger.querySelector('span').textContent=unitLabelText(cur)
  }
}
async function setUnit(key,label){
  if(rateSettings.current[key]===label)return
  const next={...rateSettings.current,[key]:label}
  refreshUnits(true)
  settingsMessage('')
  try{
    const headers={'X-Mimo-Disk':next.Disk,'X-Mimo-Network':next.Network}
    if(next.Memory)headers['X-Mimo-Memory']=next.Memory
    // Keep the wire value ASCII; header encoding can corrupt the degree symbol.
    if(next.Temp)headers['X-Mimo-Temp']=next.Temp.replace(/^°/,'')
    if(next.Power)headers['X-Mimo-Power']=next.Power
    const response=await fetch('/api/units',{method:'POST',headers})
    if(!response.ok)throw Error()
    rateSettings.current=next
  }catch{
    settingsMessage('单位设置保存失败，请重试')
    return
  }finally{refreshUnits()}
  render(true)
}
function openUnitMenu(trigger){
  if(!window.rateSettings||!unitMenu)return
  if(activeUnitTrigger===trigger&&unitMenu.matches(':popover-open')){
    unitMenu.hidePopover()
    return
  }
  const key=trigger.dataset.rateSelect
  const options=rateSettings[key]
  if(!options)return
  activeUnitTrigger=trigger
  const current=rateSettings.current[key]
  unitMenu.replaceChildren(...options.map(unit=>{
    const b=document.createElement('button')
    b.type='button'
    b.setAttribute('role','option')
    b.textContent=unitLabelText(unit.Label)
    b.setAttribute('aria-selected',unit.Label===current)
    b.onclick=()=>{
      unitMenu.hidePopover()
      setUnit(key,unit.Label)
      trigger.focus()
    }
    return b
  }))
  const r=trigger.getBoundingClientRect()
  const menuHeight=Math.min(240,options.length*34+12)
  const up=innerHeight-r.bottom<menuHeight+12&&r.top>menuHeight+12
  unitMenu.style.minWidth=Math.max(136,Math.round(r.width))+'px'
  unitMenu.style.left=Math.max(8,Math.min(innerWidth-Math.max(144,r.width+8),r.left))+'px'
  unitMenu.style.top=up?'auto':r.bottom+6+'px'
  unitMenu.style.bottom=up?innerHeight-r.top+6+'px':'auto'
  unitMenu.style.transformOrigin=up?'bottom right':'top right'
  unitMenu.showPopover()
}
if(unitMenu){
  unitMenu.ontoggle=e=>{
    const open=e.newState==='open'
    rateTriggers.forEach(t=>t.setAttribute('aria-expanded',open&&t===activeUnitTrigger))
    if(!open)activeUnitTrigger=null
  }
  window.addEventListener('resize',()=>{if(unitMenu.matches(':popover-open'))unitMenu.hidePopover()})
  settings.addEventListener('close',()=>{if(unitMenu.matches(':popover-open'))unitMenu.hidePopover()})
}
if(window.rateSettings){
  for(const group of rateButtons){
    const key=group.dataset.rate
    const options=rateSettings[key]
    if(!options){group.closest('.setting-row').hidden=true;continue}
    for(const unit of options){
      const b=document.createElement('button')
      b.type='button'
      b.value=unit.Label
      b.textContent=unitLabelText(b.value)
      b.onclick=()=>setUnit(key,b.value)
      group.append(b)
    }
  }
  for(const trigger of rateTriggers){
    const key=trigger.dataset.rateSelect
    if(!rateSettings[key]){trigger.closest('.setting-row').hidden=true;continue}
    trigger.onclick=()=>openUnitMenu(trigger)
  }
  refreshUnits()
}
const precisionButtons=[...settings.querySelectorAll('#time-precision [data-precision]')]
function refreshPrecision(){
  const cur=typeof getTimePrecision==='function'?getTimePrecision():'ms'
  precisionButtons.forEach(b=>b.setAttribute('aria-pressed',b.dataset.precision===cur))
}
precisionButtons.forEach(b=>{
  b.onclick=()=>{
    if(typeof setTimePrecision==='function')setTimePrecision(b.dataset.precision)
    refreshPrecision()
  }
})
refreshPrecision()

const updates=$('#updates'),updateAction=$('#update-action'),updateConfirm=$('#update-confirm')
const updateStatus=$('#update-status')
let updateBusy=false,updateTag=''
async function runUpdate(action){
  if(updateBusy)return
  updateBusy=true
  updates.querySelectorAll('button').forEach(b=>b.disabled=true)
  const pending={check:'正在检查更新…',download:'正在下载并校验…',restart:'正在重启…'}
  if(pending[action])updateStatus.textContent=tr(pending[action])
  try{
    const headers={'X-Mimo-Update':action}
    if(action==='restart')headers['X-Mimo-Confirm']=updateTag
    const res=await fetch('/api/update',{method:'POST',headers})
    if(!res.ok)throw Error()
    const {state,version,tag,size,ready}=await res.json()
    updates.hidden=false
    updateTag=tag
    $('#build-version').textContent=version==='dev'?tr('开发版'):version
    const messages={idle:'仅手动检查',empty:'暂无正式版本',latest:'已是最新版本',ready:'校验通过',invalid:'更新包校验失败，已停止更新',restarting:'正在重启…'}
    const errors={check:'检查失败，请稍后重试',download:'下载失败，请检查网络和目录权限',restart:'替换失败，请检查目录权限'}
    updateStatus.textContent=state==='available'?tag+' · '+(size/1048576).toFixed(1)+' MiB':
      state==='ready'?tag+' · '+tr(messages.ready):tr(messages[state]||errors[action]||'更新失败，请重试')
    updateConfirm.hidden=!ready
    updateAction.hidden=ready||state==='restarting'
    updateAction.textContent=tr(tag?'下载更新':'检查更新')
    if(ready)updateConfirm.scrollIntoView({block:'nearest'})
  }catch{
    updates.hidden=false
    updateStatus.textContent=tr('更新失败，请重试')
  }finally{
    updateBusy=false
    updates.querySelectorAll('button').forEach(b=>b.disabled=false)
  }
}
updateAction.onclick=()=>runUpdate(updateTag?'download':'check')
$('#update-restart').onclick=()=>runUpdate('restart')
$('#update-cancel').onclick=()=>runUpdate('cancel')
