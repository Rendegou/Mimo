// Keep the chart hot. Archive only rankings, in small blocks, so seeking and
// export work even after the corresponding samples leave the server ring.
const archives=new WeakMap()
let archiving=false,expandedBlock
const canPack=typeof CompressionStream==='function'&&typeof DecompressionStream==='function'
const rankKeys=['ProcessTop','ThreadTop','MemoryTop','ThreadCountTop','IOReadTop','IOWriteTop','GPUProcessTop','DownloadTop','UploadTop']
async function archiveRows(history){
  if(!canPack||archiving||history.length<24)return
  archiving=true
  try{
    const cold=history.slice(0,-8).filter(f=>f.Resources&&!archives.has(f))
    while(cold.length>=16){
      const group=cold.splice(0,16)
      const rows=group.map(({Resources:r})=>({
        ranks:Object.fromEntries(rankKeys.map(k=>[k,r[k]])),
        cards:r.GPUs?.map(a=>a.Top)
      }))
      const stream=new Blob([JSON.stringify(rows)]).stream().pipeThrough(new CompressionStream('gzip'))
      const block=await new Response(stream).blob()
      group.forEach((f,i)=>{
        archives.set(f,{block,i})
        for(const key of rankKeys)f.Resources[key]=undefined
        f.Resources.GPUs?.forEach(a=>{a.Top=undefined})
      })
    }
  }catch{ /* Keep the original records if compression is unavailable. */ }
  finally{archiving=false}
}
async function fullFrame(f){
  const ref=archives.get(f)
  if(!ref){
    if(!f.Resources)return f
    const r={...f.Resources}
    if(r.GPUs)r.GPUs=r.GPUs.map(a=>({...a}))
    return {...f,Resources:r}
  }
  if(expandedBlock?.block!==ref.block){
    const stream=ref.block.stream().pipeThrough(new DecompressionStream('gzip'))
    expandedBlock={block:ref.block,rows:new Response(stream).json()}
  }
  const {ranks,cards}=(await expandedBlock.rows)[ref.i]
  const r={...f.Resources,...ranks}
  if(cards)r.GPUs=r.GPUs.map((a,i)=>({...a,Top:cards[i]}))
  return {...f,Resources:r}
}
