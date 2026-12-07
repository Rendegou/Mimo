const dial = document.querySelector('#dial')
const faceButtons = [...document.querySelectorAll('[data-face]')]
const requestedFace = new URLSearchParams(location.search).get('face')
let face = faceButtons.some(b=>b.dataset.face===requestedFace)?requestedFace:'arc'
const art = dial.querySelector('svg')

function polar(angle,radius,cy=111){
  const a=angle*Math.PI/180
  return [120+radius*Math.sin(a),cy-radius*Math.cos(a)]
}
function arcPath(start,end,r,cy){
  return `M${polar(start,r,cy)} A${r} ${r} 0 ${end-start>180?1:0} 1 ${polar(end,r,cy)}`
}
function scaleMarks(count,start,end,r,cy){
  return Array.from({length:count+1},(_,i)=>{
    const angle=start+(end-start)*i/count
    const major=i%5===0
    return `<path d="M${polar(angle,r,cy)} L${polar(angle,r-(major?10:5),cy)}" stroke="${major?'#827f76':'var(--rail-color)'}" stroke-width="${major?2:1.3}"/>`
  }).join('')
}
function animateGauge(node){
  if(matchMedia('(prefers-reduced-motion: reduce)').matches)return
  node.getAnimations().filter(a=>a.id==='switch').forEach(a=>a.cancel())
  node.animate([{opacity:.25,scale:node===art?'.88':'.98',translate:'0 5px'},
    {opacity:1,scale:'1',translate:'0 0'}],
    {id:'switch',duration:280,easing:'cubic-bezier(.2,.75,.25,1)'})
}
function setFace(next){
  if(face!==next){
    animateGauge(art)
    animateGauge(dial.querySelector('strong'))
  }
  face=next
  dial.dataset.face=face
  faceButtons.forEach(b=>b.setAttribute('aria-pressed',b.dataset.face===face))
  if(face==='arc'){
    const path=arcPath(-132,132,91)
    art.innerHTML=`<defs><linearGradient id="jade" x1="0" y1="1" x2="1" y2=".5">
      <stop stop-color="var(--dial)" stop-opacity=".55"/><stop offset=".76" stop-color="var(--dial)"/>
      </linearGradient></defs>
      <path d="${path}" stroke="var(--rail-color)" stroke-width="13"/>
      <path class="progress" d="${path}" pathLength="100" stroke="url(#jade)" stroke-width="13" stroke-dasharray="100"/>
      <circle class="bead" cx="120" cy="20" r="8" fill="var(--dial)" stroke="var(--paper)" stroke-width="3.5"/>`
  }else if(face==='ring'){
    art.innerHTML=`<circle cx="120" cy="105" r="88" stroke="var(--rail-color)" stroke-width="17"/>
      <g transform="rotate(-90 120 105)">${Array.from({length:6},()=>'<circle cx="120" cy="105" r="88" pathLength="100" stroke-width="17" stroke-linecap="butt"/>').join('')}</g>`
  }else if(face==='needle'){
    art.innerHTML=`<path d="${arcPath(-92,92,103,126)}" stroke="var(--rail-color)" stroke-width="6"/>
      <path class="progress" d="${arcPath(-92,92,103,126)}" pathLength="100" stroke="var(--dial)" stroke-width="6" stroke-dasharray="100"/>
      ${scaleMarks(40,-92,92,91,126)}
      <path class="hand" d="M117 126L119 54Q120 49 121 54L123 126Z" fill="var(--ink)"/>
      <circle cx="120" cy="126" r="8" fill="var(--paper)" stroke="var(--ink)" stroke-width="3"/>
      <circle cx="120" cy="126" r="3" fill="var(--dial)"/>`
  }else{
    art.innerHTML=`<path d="M12 133H228" stroke="var(--rail-color)" stroke-width="10"/>
      <path class="progress" d="M12 133H228" pathLength="100" stroke="var(--dial)" stroke-width="10" stroke-dasharray="100"/>
      ${Array.from({length:41},(_,i)=>`<path d="M${12+i*5.4} 149v${i%10?5:11}" stroke="${i%10?'var(--rail-color)':'#868880'}" stroke-width="1.5"/>`).join('')}`
  }
}
function paintFace(s,v,focus,stacked,colors){
  const fraction=Math.min(100,Math.max(0,v))
  if(face==='ring'){
    const parts=focus===null?[...s.values,stacked?0:Math.max(0,s.cpu-s.values.reduce((a,b)=>a+b,0))]:[v]
    const palette=focus===null?(s.colors||colors):null
    let start=0
    art.querySelectorAll('g circle').forEach((c,i)=>{
      const size=parts[i]??0
      const gap=Math.min(.48,size*.25)
      c.setAttribute('stroke',focus===null?(palette[i]??'var(--muted)'):(colors[focus]??'var(--muted)'))
      c.setAttribute('stroke-dasharray',Math.max(0,size-gap)+' 100')
      c.setAttribute('stroke-dashoffset',-start)
      start+=size
    })
    return
  }
  art.querySelector('.progress').setAttribute('stroke-dashoffset',100-fraction)
  if(face==='arc') art.querySelector('.bead').setAttribute('transform',`rotate(${-132+fraction*2.64} 120 111)`)
  if(face==='needle') art.querySelector('.hand').setAttribute('transform',`rotate(${-92+fraction*1.84} 120 126)`)
}
