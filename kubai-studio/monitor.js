const apps = [
  ['chrome.exe', 12864, 'Chrome', '#51b6a1'],
  ['Code.exe', 9732, 'VS Code', '#8e9ef5'],
  ['node.exe', 21560, 'Node.js', '#e0b36c'],
  ['System', 4, 'Windows', '#ce8ead'],
  ['explorer.exe', 4320, '文件资源管理器', '#8abae2']
]
const appName = i => `<span class="process"><b class="app-icon app${i}"></b>${apps[i][0]}</span>`
let end = Math.floor(Date.now()/1000)
const origin = end - 299
let span = 300
let selected = null
let focus = null
let samples, peaks
const noise = n => Math.abs(Math.sin(n*81.32+0.73)*43919.4)%1
// Periodic synthetic workloads keep all three standalone demos comparable.
function sample(t) {
  const n = t-origin
  const phase = ((n%300)+300)%300
  const loads = [0,0,0,0,0]
  for(const [center,width,amplitude,owner] of [[20,6,18,1],[54,11,34,0],[89,7,20,3],[116,5,47,2],[146,14,16,0],[181,8,62,1],[202,5,21,1],[235,12,39,0],[265,5,16,2],[292,9,15,0]]) {
    loads[owner] += amplitude*Math.exp(-(((phase-center)/width)**2))
  }
  const values = [7,5,3,2,1].map((v,i)=>v*(0.91+0.37*Math.sin(n/(4+i)+i)+noise(n*5+i)*0.65)+loads[i])
  const cpu = values.reduce((a,b)=>a+b)+3+noise(n+68)*4
  return {t,values,cpu,processes:228+Math.round(4*Math.sin(n/27)),threads:3872+Math.round(cpu*3+30*noise(n))}
}
function collect() {
  samples = Array.from({length:span},(_,i)=>sample(end-span+1+i))
  peaks = []
  for(const s of [...samples].sort((a,b)=>b.cpu-a.cpu)) {
    if(peaks.every(p=>Math.abs(p.t-s.t)>15)) peaks.push(s)
    if(peaks.length===5) break
  }
}
collect()
const current = () => selected===null?samples.at(-1):samples[selected-samples[0].t]
const order = s => apps.map((_,i)=>i).sort((a,b)=>s.values[b]-s.values[a])
function spark(values,color='currentColor') {
  const max = Math.max(...values,1)
  const points = values.map((v,i)=>[i*120/(values.length-1),27-24*v/max].join(',')).join(' ')
  return `<svg class="spark" viewBox="0 0 120 30" preserveAspectRatio="none" style="color:${color}"><polygon points="0,30 ${points} 120,30" fill="currentColor" opacity=".09"/><polyline points="${points}" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"/></svg>`
}
function download() {
  const rows=[['时间','CPU %','进程数','线程数',...apps.map(a=>a[0]+' %')],...samples.map(s=>[time(s.t),s.cpu.toFixed(2),s.processes,s.threads,...s.values.map(v=>v.toFixed(2))])]
  const a=document.createElement('a')
  a.href=URL.createObjectURL(new Blob(['\ufeff'+rows.map(row=>row.join(',')).join('\r\n')],{type:'text/csv;charset=utf-8'}))
  a.download='ThreadsMonitor-demo-'+end+'.csv'
  a.click()
  setTimeout(()=>URL.revokeObjectURL(a.href),1000)
}
