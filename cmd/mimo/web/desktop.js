const tr=key=>window.messages?.[key]??key
const language=$('#language')
document.documentElement.lang=Object.keys(window.messages??{}).length>0?'en':'zh-CN'
const nodes=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT)
while(nodes.nextNode()){
  const text=nodes.currentNode
  if(text.parentElement.tagName!=='OPTION')text.data=tr(text.data)
}
for(const attr of ['aria-label','title','placeholder','data-tip']){
  document.querySelectorAll('['+attr+']').forEach(el=>el.setAttribute(attr,tr(el.getAttribute(attr))))
}
const languages=$('#languages')
for(const button of languages.children){
  const selected=button.lang===document.documentElement.lang
  button.setAttribute('aria-pressed',selected)
  if(selected)language.querySelector('span').textContent=button.textContent
  button.onclick=async()=>{
    languages.hidePopover()
    if(selected)return
    try{
      const response=await fetch('/api/language',{method:'POST',headers:{'X-Language':button.lang}})
      if(!response.ok)throw Error()
      location.reload()
    }catch{alert(tr('无法保存语言设置'))}
  }
}
languages.onbeforetoggle=e=>{
  if(e.newState!=='open')return
  const box=language.getBoundingClientRect()
  languages.style.left=Math.max(8,Math.min(innerWidth-164,box.left-8))+'px'
  languages.style.top=(box.top>115?box.top-99:box.bottom+6)+'px'
}
window.addEventListener('resize',()=>languages.hidePopover())
if(window.chrome?.webview && new URLSearchParams(location.search).has('desktop')){
  document.body.classList.add('desktop')
  import('/wails/runtime.js').then(()=>{
    const win=window.wails.Window
    const [min,max,close]=$('#caption').children
    $('#caption').hidden=false
    min.onclick=()=>win.Minimise()
    max.onclick=()=>win.ToggleMaximise()
    close.onclick=()=>win.Close()
    const normal=max.innerHTML
    async function sync(){
      const zoom=await win.IsMaximised()
      max.setAttribute('aria-label',max.title=zoom?tr('还原'):tr('最大化'))
      max.innerHTML=zoom?'<svg viewBox="0 0 16 16"><path d="M5 5V2h9v9h-3"/><rect x="2" y="5" width="9" height="9" rx="1"/></svg>':normal
    }
    let timer
    window.addEventListener('resize',()=>{clearTimeout(timer);timer=setTimeout(sync,120)})
    document.addEventListener('dblclick',e=>{
      if(e.button!==0)return
      const target=e.target instanceof Element?e.target:e.target?.parentElement
      if(!target||target.closest('button,a,input,select,textarea,label,[role=button],dialog'))return
      if(getComputedStyle(target).getPropertyValue('--wails-draggable').trim()!=='drag')return
      win.ToggleMaximise().then(sync)
    })
    sync()
  })
}
