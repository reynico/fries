// Recording, continual reception and the local image history share one receiver.
export function receiver({el,busy,showStatus,release}){
 let audio, rate, stopRecording, loopback=false
 function clearInput(){
  audio=null
  el("export").hidden=true
  el("levels").hidden=true
  release(el("received"))
  el("saveImage").hidden=true
  loopback=false
  setLabel(el("origin"),"")
  showStatus("rx","")
 }

 function displayImage(out){
  release(el("received"))
  el("received").style.maxWidth=out.previewWidth+"px"
  el("received").src=URL.createObjectURL(out.blob)
  el("saveImage").href=el("received").src
  el("saveImage").hidden=false
  showStatus("rx","Image received from %s",false,out.info)
 }
 const gallery=el("gallery"), viewer=el("viewer")
 el("closeViewer").onclick=()=>viewer.close()
 viewer.onclose=()=>el("viewed").removeAttribute("src")

 function addImage({call,stamp,blob,previewWidth=640}){
  const item=document.createElement("button")
  const img=new Image()
  img.alt=""
  img.loading="lazy"
  img.src=URL.createObjectURL(blob)
  const time=document.createElement("time")
  time.dateTime=stamp
  time.textContent=stamp.slice(0,19).replace("T","\n")+" UTC"
  item.append(img,call,time)
  item.onclick=()=>{
   setLabel(el("viewerTitle"),"Image received from %s",call)
   el("viewerTime").textContent=time.textContent
   el("viewed").style.maxWidth=previewWidth+"px"
   el("viewed").src=el("downloadImage").href=img.src
   el("downloadImage").download=call.replaceAll("/","-")+"-"+stamp.slice(0,19).replaceAll(":","-")+".png"
   viewer.showModal()
  }
  gallery.prepend(item)
  el("history").hidden=false
 }

 function storageWarning(message){
  setLabel(el("storageWarning"),message)
  el("storageWarning").hidden=false
 }

 // One record per reception, even when a station sends the same picture twice.
 const library=new Promise((resolve,reject)=>{
  const open=indexedDB.open("fries",1)
  open.onupgradeneeded=()=>open.result.createObjectStore("images",{autoIncrement:true})
  open.onerror=reject
  open.onsuccess=()=>{
   const db=open.result
   const load=db.transaction("images").objectStore("images").getAll()
   load.onerror=reject
   load.onsuccess=()=>{
    for(const image of load.result)addImage(image)
    resolve(db)
   }
  }
 }).catch(()=>null)

 async function remember(out,stamp){
  const image={call:out.info,stamp,blob:out.blob,previewWidth:out.previewWidth}
  const db=await library
  addImage(image)
  const failed=()=>storageWarning("Some images are only available in this tab. Save them before closing it.")
  if(!db)return failed()
  try{
   const tx=db.transaction("images","readwrite")
   tx.onabort=failed
   tx.objectStore("images").add(image)
  }catch{failed()}
 }

 el("clearHistory").onclick=async()=>{
  if(!confirm(translate("Remove all received images from this browser?")))return
  const db=await library
  const items=Array.from(gallery.children)
  function clear(){
   for(const item of items){
    release(item.firstElementChild)
    item.remove()
   }
   el("history").hidden=!gallery.childElementCount
   el("storageWarning").hidden=true
  }
  if(!db)return clear()
  const failed=()=>storageWarning("Could not clear the image history.")
  try{
   const tx=db.transaction("images","readwrite")
   tx.onabort=failed
   tx.oncomplete=clear
   tx.objectStore("images").clear()
  }catch{failed()}
 }

 async function receive(input,hz=0,generated=false){
  busy(true)
  loopback=generated
  setLabel(el("origin"),"%s",input.name||"")
  showStatus("rx","Decoding…")
  try{
   const out=await radio("decode",{body:input,rate:hz})
   displayImage(out)
  }catch(e){
   showStatus("rx",e.message,true)
  }finally{busy(false)}
 }

 el("open").onclick=()=>el("wav").click()
 el("wav").onchange=()=>{
  if(!el("wav").files.length)return
  clearInput()
  const file=el("wav").files[0]
  el("wav").value=""
  receive(file)
 }
 // Meter the exact mono samples saved for decoding. A short window catches
 // brief peaks even if the browser renders fewer frames than the audio input.
 function inputMeter(){
  const bar=el("meter")
  let recent=0,peak=0
  function draw(done=false){
   const db=v=>20*Math.log10(Math.min(1,v))
   const label=v=>v?db(v).toFixed(1)+" dBFS":"−∞ dBFS"
   const position=v=>(100*(1+Math.max(-60,db(v))/60))+"%"
   const value=done?peak:recent
   recent=0
   bar.style.setProperty("--level",position(value))
   bar.style.setProperty("--peak",position(peak))
   bar.setAttribute("aria-valuenow",Math.max(-60,db(value)).toFixed(1))
   setLabel(el("current"),done?"Recording complete":"Input %s",label(value))
   setLabel(el("peak"),"Peak %s",label(peak))
   el("peak").classList.toggle("error",peak>=0.99)
  }
  el("levels").hidden=false
  draw()
  const timer=setInterval(draw,100)
  return {
   feed(samples){
    for(const sample of samples)recent=Math.max(recent,Math.abs(sample))
    peak=Math.max(peak,recent)
   },
   finish(){clearInterval(timer);draw(true)}
  }
 }
 el("export").onclick=async()=>{
  busy(true)
  try{
   const out=await radio("capture",{body:audio,rate})
   const link=document.createElement("a")
   link.href=URL.createObjectURL(out.blob)
   link.download="receiver-input.wav"
   link.click()
   setTimeout(()=>URL.revokeObjectURL(link.href),30000)
  }catch(e){showStatus("rx",e.message,true)}
  finally{busy(false)}
 }
 // The scanner holds eight seconds at the input rate. Each probe overlaps
 // the previous one by 200 ms so it can always contain the 160 ms marker.
 function scanner(hz,signal,onError){
  const ring=new Float32Array(8*hz)
  const hop=Math.round(hz/5), duration=5*hz
  const progress=el("progress")
  // Keep probing on the main radio worker while a separate worker decodes.
  const decoder=createRadio(signal)
  const frames=[]
  let total=0,cursor=0,start=null,probing=false,received=0,missed=0
  function status(){
   progress.hidden=start===null
   setLabel(el("scanState"),start!==null?"Receiving…":frames.length?"Checking frame…":"Listening…")
   setLabel(el("counts"),"%s received · %s missed",received,missed)
  }
  function windowAt(from,to){
   const chunk=new Float32Array(to-from)
   const index=from%ring.length
   const first=Math.min(chunk.length,ring.length-index)
   chunk.set(ring.subarray(index,index+first))
   chunk.set(ring.subarray(0,chunk.length-first),first)
   return chunk
  }
  function fail(e){
   if(!signal.aborted)onError(e.message)
  }
  async function probe(){
   probing=true
   const from=cursor
   const {offset}=await radio("scan",{body:windowAt(from,from+2*hop),rate:hz})
   probing=false
   if(signal.aborted)return
   cursor+=hop
   if(offset===null)return
   // Skip this marker in the overlap, but look for a new one even if
   // the previous transmission was cut short.
   cursor+=hop
   if(start!==null)missed++
   start=from+offset
   progress.value=0
   status()
  }
  async function decodeFrames(){
   while(frames.length){
    const {frame,stamp}=frames[0]
    let out
    try{
     out=await decoder("decode",{body:frame,rate:hz})
    }catch(e){
     if(signal.aborted||!e.frameError)throw e
     missed++
     if(!received)showStatus("rx",e.message,true)
    }
    if(signal.aborted)return
    if(out){
     displayImage(out)
     remember(out,stamp)
     received++
    }
    if(out||!received){
     audio=frame
     rate=hz
    }
    frames.shift()
    status()
   }
  }
  status()
  return samples=>{
   const index=total%ring.length
   const first=Math.min(samples.length,ring.length-index)
   ring.set(samples.subarray(0,first),index)
   ring.set(samples.subarray(first),0)
   total+=samples.length
   if(probing)return
   const oldest=Math.max(0,total-ring.length)
   cursor=Math.max(cursor,oldest)
   if(start!==null && total>=start+duration){
    // Keep one complete frame waiting while the decoder works on the previous one.
    const from=Math.max(0,start)
    if(from<oldest||frames.length>=2)missed++
    else{
     const frame=new Blob([windowAt(from,start+duration)])
     frames.push({frame,stamp:new Date().toISOString()})
     if(frames.length===1)decodeFrames().catch(fail)
    }
    start=null
    status()
   }else if(start!==null){
    const percent=Math.floor(100*(total-start)/duration)
    if(progress.value!==percent)progress.value=percent
   }
   if(total>=cursor+2*hop)probe().catch(fail)
  }
 }
 el("record").onclick=()=>openInput(false)
 el("scan").onclick=()=>openInput(true)
 async function openInput(scanning){
  if(stopRecording){stopRecording();return}
  busy(true);el("player").pause()
  el("levels").hidden=true
  const button=el(scanning?"scan":"record")
  const label=scanning?"Continual mode":"Record input"
  const controller=new AbortController()
  let ctx,stream,timer,node,loading,meter,feed
  const cleanup=()=>{
   controller.abort()
   clearTimeout(timer)
   meter?.finish()
   if(node){
    if(node.port)node.port.onmessage=null
    else node.onaudioprocess=null
    node.disconnect()
   }
   stream?.getTracks().forEach(t=>{t.onended=null;t.stop()})
   ctx?.close()
   clearTimeout(loading)
   setLabel(button,label)
   button.classList.remove("active")
   el("scanInfo").hidden=true
  }
  try{
   ctx=new AudioContext()
   await ctx.resume()
   showStatus("rx","Opening microphone…")
   const parts=[]
   function capture(samples){
    meter?.feed(samples)
    if(scanning)feed?.(samples)
    else parts.push(samples)
   }
   try{
    await Promise.race([
     ctx.audioWorklet.addModule("/capture.js"),
     new Promise((_,fail)=>{loading=setTimeout(()=>fail(Error("Audio capture unavailable")),1500)})
    ])
    node=new AudioWorkletNode(ctx,"capture")
    node.port.onmessage=e=>capture(e.data)
   }catch{
    // Older browsers and systems without a working audio worklet.
    node=ctx.createScriptProcessor(2048,1,1)
    node.onaudioprocess=e=>capture(e.inputBuffer.getChannelData(0).slice())
   }
   clearTimeout(loading)
   stream=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:false,noiseSuppression:false,autoGainControl:false}})
   ctx.createMediaStreamSource(stream).connect(node).connect(ctx.destination)
   clearInput()
   meter=inputMeter()
   button.disabled=false
   setLabel(button,scanning?"Stop listening":"Stop and decode")
   button.classList.add("active")
   stopRecording=()=>{
    stopRecording=null
    cleanup()
    if(scanning){
     el("export").hidden=!audio
     if(!audio)showStatus("rx","Listening stopped")
     setLabel(el("origin"),...labels.get(el("counts")))
     busy(false)
     return
    }
    rate=ctx.sampleRate
    audio=new Blob(parts)
    el("export").hidden=false
    receive(audio,rate)
   }
   function fail(message){
    stopRecording?.()
    showStatus("rx",message,true)
   }
   stream.getAudioTracks()[0].onended=()=>fail("Microphone disconnected.")
   window.addEventListener("pagehide",stopRecording,{signal:controller.signal})
   if(scanning){
    el("scanInfo").hidden=false
    feed=scanner(ctx.sampleRate,controller.signal,fail)
   }else{
    showStatus("rx","Recording…")
    timer=setTimeout(stopRecording,29000)
   }
  }catch(e){cleanup();stopRecording=null;busy(false);showStatus("rx","Microphone unavailable",true)}
 }

 return {
  clearInput,
  clearLoopback(){if(loopback)clearInput()},
  test(wav){return receive(wav,0,true)}
 }
}
