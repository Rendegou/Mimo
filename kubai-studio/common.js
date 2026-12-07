const $ = selector => document.querySelector(selector)
const icon = name => `<i data-icon="${name}" aria-hidden="true"></i>`
function mountIcons(root = document) {
  root.querySelectorAll('i[data-icon]:empty').forEach(el => el.append(makeIcon(el.dataset.icon)))
}
const logo = `<div class="brand"><b class="mark"><u></u><u></u><u></u><u></u></b>ThreadsMonitor</div>`
const pct = v => v.toFixed(1)+'%'
const time = t => new Date(t*1000).toLocaleTimeString('en-GB',{hour12:false})
const maxBy = (arr, fn) => arr.reduce((a,b)=>fn(a)>=fn(b)?a:b)
const avg = arr => arr.reduce((a,b)=>a+b,0)/arr.length
for(const event of ['pointerover','pointerout']) document.addEventListener(event,e=>{
  const el=e.target.closest('a,button')
  if(!el||el.contains(e.relatedTarget)||matchMedia('(prefers-reduced-motion: reduce)').matches) return
  el.querySelector('i svg')?.kubai?.hover(event==='pointerover')
})
