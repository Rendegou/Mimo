const {test}=require('node:test')
const assert=require('node:assert/strict')
const fs=require('node:fs')
const vm=require('node:vm')
const src=fs.readFileSync(require.resolve('../cmd/mimo/web/history.js'),'utf8')
test('five minutes of rankings survive compression, random seeks and export',async()=>{
 const {archiveRows,fullFrame,archives}=vm.runInNewContext(src+';({archiveRows,fullFrame,archives})',{CompressionStream,DecompressionStream,Blob,Response})
 const history=Array.from({length:300},(_,i)=>({
    Sequence:i,Resources:i===55?null:{
      GPUs:[{ID:'gpu',Percent:i%100,Top:i%2?[{PID:i}]:null}],
      ProcessTop:[{Name:'进程',Created:'134567891234567899',PID:i}],IOReadTop:[],MemoryTop:null
    },Watch:{app:{CPU:i%100}}
 }))
 const before=JSON.stringify(history)
 await archiveRows(history)
 assert.ok(archives.has(history[0]))
 assert.equal(archives.has(history[299]),false)
 assert.equal(history[1].Resources.GPUs[0].Percent,1)
 assert.equal(history[1].Resources.GPUs[0].Top,undefined)
 for(const i of [52,3,275,55,299,1])assert.equal(JSON.stringify(await fullFrame(history[i])),JSON.stringify(JSON.parse(before)[i]))
 assert.equal(JSON.stringify(await Promise.all(history.map(fullFrame))),before)
})
test('thirty minutes (1800 frames) survive batch compression and random seeks',async()=>{
 const {archiveRows,fullFrame,archives}=vm.runInNewContext(src+';({archiveRows,fullFrame,archives})',{CompressionStream,DecompressionStream,Blob,Response})
 const history=Array.from({length:1800},(_,i)=>({
    Sequence:i+1,Resources:{
      ProcessTop:[{Name:'worker.exe',Created:'134567891234567899',PID:100+(i%50),CPU:i%100}],
      IOReadTop:[],MemoryTop:null
    }
 }))
 const sampleBefore=JSON.stringify(history[123])
 await archiveRows(history)
 assert.ok(archives.has(history[0]))
 assert.ok(archives.has(history[123]))
 assert.equal(archives.has(history[1799]),false)
 assert.equal(JSON.stringify(await fullFrame(history[123])),sampleBefore)
})
