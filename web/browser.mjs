import {readFile,readdir} from "node:fs/promises"
import assert from "node:assert/strict"
import {chromium} from "playwright-core"

const [url,dir]=process.argv.slice(2)
const browser=await chromium.launch({
 executablePath:"/usr/bin/chromium",
 args:["--no-sandbox","--disable-dev-shm-usage","--use-fake-device-for-media-stream",
       "--use-fake-ui-for-media-stream","--use-file-for-fake-audio-capture="+dir+"/native.wav"]
})
const page=await browser.newPage({locale:"es-AR"})
page.on("pageerror",console.error)
page.setDefaultTimeout(20000)

async function received(call){
 await page.waitForSelector("#run:enabled")
 assert.equal(await page.textContent("#rx"),"Image received from "+call)
}
async function save(id,name){
 const download=page.waitForEvent("download")
 await page.click(id)
 await (await download).saveAs(dir+"/"+name)
}

// Check the actual Go messages, including those with a duration or byte count.
async function goErrors(){
 const messages=[]
 for(const dir of ["../burst","../picture","."]){
  for(const file of await readdir(dir)){
   if(!file.endsWith(".go")||file.endsWith("_test.go"))continue
   const src=await readFile(dir+"/"+file,"utf8")
   if(src.startsWith("//go:build !js"))continue
   for(const [,prefix,suffix] of src.matchAll(/errors\.New\("([^"]*)"(?: \+ .*? \+ "([^"]*)")?\)/g)){
    messages.push(suffix===undefined?prefix:prefix+"30"+suffix)
   }
  }
 }
 return messages
}

try{
 await page.goto(url)
 assert.equal(await page.getAttribute("html","lang"),"es")
 assert.equal(await page.textContent("#upload"),"Abrir foto")
 assert.equal(await page.textContent("#mode option:checked"),"Equilibrado · 16-QAM")
 await page.getByRole("button",{name:"Ayuda"}).click()
 const guide=page.getByRole("dialog",{name:"Ayuda"})
 assert.deepEqual(await guide.locator("h2").allTextContents(),["Transmitir","Recibir"])
 const help=await guide.innerText()
 assert.match(help,/cable de audio/)
 assert.match(help,/Robusto.*Equilibrado.*Detallado/)
 assert.match(help,/detecta el modo automáticamente/)
 assert.match(help,/Modo continuo/)
 await guide.getByRole("button",{name:"Cerrar"}).click()
 assert.ok(await guide.isHidden())
 const untranslated=await page.evaluate(messages=>messages.filter(message=>{
  const key=message[0].toUpperCase()+message.slice(1)
  return translate(key)===key
 }),await goErrors())
 assert.deepEqual(untranslated,[])
 await page.click("#language button[lang=en]")
 await page.waitForFunction(()=>!!navigator.serviceWorker.controller)
 await page.context().setOffline(true)
 await page.reload()
 assert.equal(await page.getAttribute("html","lang"),"en")
 await page.waitForFunction(()=>document.getElementById("original").naturalWidth===640)
 assert.equal(await page.inputValue("#mode"),"balanced")
 assert.equal(await page.textContent("#mode option:checked"),"Balanced · 16-QAM")
 await page.getByRole("button",{name:"Help"}).click()
 const instructions=await page.getByRole("dialog",{name:"Help"}).innerText()
 assert.match(instructions,/audio cable/)
 assert.match(instructions,/Robust.*Balanced.*Detailed/)
 assert.match(instructions,/detects the mode automatically/)
 assert.match(instructions,/Encode and test WAV/)
 await page.keyboard.press("Escape")
 assert.ok(await page.isHidden("#guide"))
 await page.setInputFiles("#wav",dir+"/native.wav")
 await received("N0CALL")
 const matchesSource=()=>page.evaluate(async()=>{
  const img=document.getElementById("received")
  await img.decode()
  const pixels=node=>{
   const ctx=new OffscreenCanvas(640,480).getContext("2d")
   ctx.drawImage(node,0,0)
   return ctx.getImageData(0,0,640,480).data
  }
  const source=pixels(document.getElementById("original"))
  return pixels(img).every((v,i)=>v===source[i])
 })
 assert.ok(await matchesSource(),"native color bars")
 assert.equal(await page.evaluate(async()=>(await radio("bars",{call:"TEST"})).blob.type),"image/png")

 // Check microphone timing and export directly against the offline worker.
 const native=await readFile(dir+"/native.wav")
 const samples=Array.from(new Int16Array(native.buffer,native.byteOffset+44,6000))
 const offsets=await page.evaluate(async samples=>{
  const offsets=[]
  for(const pad of [0,600]){
   // The extra audio around the view must not reach the scanner.
   const body=new Float32Array(samples.length+pad+200).subarray(100,-100)
   body.set(samples.map(v=>v/32768),pad)
   offsets.push((await radio("scan",{body,rate:12000})).offset)
  }
  return offsets
 },samples)
 assert.deepEqual(offsets,[0,600])
 await assert.rejects(page.evaluate(()=>radio("capture",{body:new Uint8Array(20*1024*1024+1),rate:48000})),/Input too large/)
 for(const rate of [44100,48000]){
  const result=await page.evaluate(async({samples,rate})=>{
   const body=new Float32Array(rate*2/5)
   const scan=async()=>(await radio("scan",{body,rate})).offset
   const idle=await scan()
   for(let i=0;i<body.length;i++)body[i]=samples[1200+Math.floor(i*12000/rate)]/32768
   const start=await scan()
   const wav=await radio("capture",{body,rate})
   const pcm=new Int16Array(await wav.blob.arrayBuffer(),44)
   const rejected=await Promise.allSettled([
    radio("decode",{body,rate}),
    radio("capture",{body,rate:0}),
    radio("scan",{body:new Uint8Array(7),rate}),
    radio("scan",{body:new Float32Array(rate+1),rate})
   ])
   return {idle,start,length:pcm.length,first:pcm[0],rejected:rejected.every(r=>r.status==="rejected")}
  },{samples,rate})
  assert.equal(result.idle,null)
  assert.equal(typeof result.start,"number")
  assert.ok(Math.abs(result.start+rate/10)<=8)
  assert.equal(result.length,4800)
  assert.equal(result.first,Math.trunc(samples[1200]*32767/32768))
  assert.ok(result.rejected)
 }

 await page.selectOption("#mode","robust")
 await page.click("#run")
 await received("N0CALL")
 await save("#save","bars.wav")
 assert.ok(await page.evaluate(()=>{
  const img=document.getElementById("received")
  return img.clientWidth===img.parentElement.clientWidth
 }),"full-size color bars")

 // Mute 1.125 s of the picture in the generated 12 kHz WAV.
 const damaged=await readFile(dir+"/bars.wav")
 const start=44+2*(5400+13500)
 damaged.fill(0,start,start+2*13500)
 await page.setInputFiles("#wav",{name:"fade.wav",mimeType:"audio/wav",buffer:damaged})
 await received("N0CALL")
 assert.ok(await matchesSource(),"color bars after a fade")
 await save("#saveImage","faded.png")
 const png=await readFile(dir+"/faded.png")
 assert.equal(png.subarray(0,8).toString("hex"),"89504e470d0a1a0a")

 // A moved caption should survive the WAV and disappear when removed.
 await page.selectOption("#mode","detailed")
 await page.click("#addText")
 await page.fill("#text","CQ CQ TEST")
 const box=await page.locator("#caption").boundingBox()
 const handle=await page.locator("#resize").boundingBox()
 await page.mouse.move(handle.x+handle.width/2,handle.y+handle.height/2)
 await page.mouse.down()
 await page.mouse.move(handle.x+45,handle.y+20)
 await page.mouse.up()
 assert.ok((await page.locator("#caption").boundingBox()).width>box.width)
 await page.mouse.move(box.x+box.width/2,box.y+box.height/2)
 await page.mouse.down()
 await page.mouse.move(box.x+box.width/2,box.y+box.height/2+80)
 await page.mouse.up()
 await page.click("#done")
 await page.click("#run")
 await received("N0CALL")
 const captionPixels=()=>page.evaluate(async()=>{
  const img=document.getElementById("received")
  await img.decode()
  const ctx=new OffscreenCanvas(640,480).getContext("2d")
  ctx.drawImage(img,0,0)
  // The upper color bars have no white pixels of their own.
  const data=ctx.getImageData(0,150,640,80).data
  let n=0
  for(let i=0;i<data.length;i+=4)if(Math.min(data[i],data[i+1],data[i+2])>220)n++
  return n
 })
 const white=await captionPixels()
 assert.ok(white>500)
 const wav=await page.getAttribute("#save","href")
 await page.click("#language button[lang=es]")
 assert.equal(await page.textContent("#rx"),"Imagen recibida de N0CALL")
 assert.equal(await page.inputValue("#text"),"CQ CQ TEST")
 assert.equal(await page.getAttribute("#save","href"),wav)
 await page.click("#language button[lang=en]")
 await page.selectOption("#mode","robust")
 await page.click("#run")
 await received("N0CALL")
 assert.ok(await captionPixels()>500)
 await page.click("#caption")
 await page.keyboard.press("Backspace")
 assert.ok(await page.isHidden("#caption"))
 assert.ok(await page.isHidden("#save"))

 // Check the browser AV1 encoder against the same quality floors as TestCoffee.
 await page.setInputFiles("#photo","../picture/testdata/coffee.png")
 await page.waitForSelector("#bars")
 for(const [mode,floor] of [["robust",22],["balanced",23],["detailed",25]]){
  await page.selectOption("#mode",mode)
  await page.click("#run")
  await received("N0CALL")
  const widths=await page.evaluate(async()=>{
   const img=document.getElementById("received")
   await img.decode()
   return [img.clientWidth,img.parentElement.clientWidth,img.naturalWidth,img.naturalHeight]
  })
  assert.deepEqual(widths.slice(2),[640,480])
  if(mode==="robust")assert.ok(widths[0]<=320*1.5 && widths[0]<widths[1])
  if(mode==="detailed")assert.equal(widths[0],widths[1])
  const db=await page.evaluate(async()=>{
   const img=document.getElementById("received")
   await img.decode()
   const src=document.getElementById("original")
   const w=640,h=Math.round(w*src.naturalHeight/src.naturalWidth)
   const ctx=new OffscreenCanvas(w,h).getContext("2d")
   ctx.imageSmoothingQuality="high"
   ctx.drawImage(src,0,0,w,h)
   const want=ctx.getImageData(0,0,w,h).data
   ctx.drawImage(img,-Math.floor((640-w)/2),-Math.floor((480-h)/2))
   const got=ctx.getImageData(0,0,w,h).data
   let sum=0
   for(let i=0;i<got.length;i++)sum+=(got[i]-want[i])**2
   return 10*Math.log10(255**2*3*w*h/sum)
  })
  assert.ok(db>=floor,mode+" coffee PSNR "+db.toFixed(1)+" dB")
 }

 // Crop a vertical phone photo, then check the framing after a WAV round trip.
 const portrait=await page.evaluate(async()=>{
  const canvas=new OffscreenCanvas(360,640),ctx=canvas.getContext("2d")
  for(const [i,color] of ["red","lime","blue","yellow"].entries()){
   ctx.fillStyle=color
   ctx.fillRect(0,i*160,360,160)
  }
  return Array.from(new Uint8Array(await (await canvas.convertToBlob()).arrayBuffer()))
 })
 await page.setInputFiles("#photo",{name:"bands.png",mimeType:"image/png",buffer:Buffer.from(portrait)})
 await page.waitForSelector("#original[alt='bands.png']")
 const colors=async points=>{
  await page.click("#run")
  await received("N0CALL")
  return page.evaluate(async points=>{
   const img=document.getElementById("received")
   await img.decode()
   const ctx=new OffscreenCanvas(640,480).getContext("2d")
   ctx.drawImage(img,0,0)
   return points.map(([x,y])=>{
    const [r,g,b]=ctx.getImageData(x,y,1,1).data
    return [r,g,b].map(v=>v>128?"f":"0").join("")
   })
  },points)
 }
 await page.click("#fill")
 assert.equal(await page.textContent("#fill"),"Fit photo")
 const frame=await page.locator("#drop").boundingBox()
 await page.mouse.move(frame.x+frame.width/2,frame.y+10)
 await page.mouse.down()
 await page.mouse.move(frame.x+frame.width/2,frame.y+frame.height-10)
 await page.mouse.up()
 assert.deepEqual(await colors([[8,40],[632,440]]),["f00","0f0"])
 await page.click("#fill")
 assert.ok(await page.isHidden("#save"))
 assert.equal(await page.inputValue("#zoom"),"1")
 await page.click("#rotate")
 assert.deepEqual(await colors([[80,240],[560,240],[320,20]]),["ff0","f00","000"])
 await page.press("#zoom","End")
 assert.ok(await page.isHidden("#save"))
 assert.deepEqual(await colors([[8,20],[632,460]]),["00f","0f0"])

 // A noisy portrait forces the encoder to trade resolution for file size.
 await page.evaluate(async()=>{
  const canvas=new OffscreenCanvas(500,800),ctx=canvas.getContext("2d")
  const img=ctx.createImageData(500,800)
  let seed=22
  for(let i=0;i<img.data.length;i+=4){
   seed=(Math.imul(seed,1664525)+1013904223)>>>0
   img.data[i]=img.data[i+1]=img.data[i+2]=seed>>>24
   img.data[i+3]=255
  }
  ctx.putImageData(img,0,0)
  const jpeg=await canvas.convertToBlob({type:"image/jpeg"})
  const dataTransfer=new DataTransfer()
  dataTransfer.items.add(new File([jpeg],"portrait.jpg",{type:"image/jpeg"}))
  document.getElementById("drop").dispatchEvent(new DragEvent("drop",{dataTransfer}))
 })
 await page.waitForFunction(()=>document.getElementById("original").naturalWidth===500)
 await page.fill("#call","test/p")
 for(const mode of ["detailed","balanced","robust"]){
  await page.selectOption("#mode",mode)
  assert.ok(await page.isHidden("#player"))
  assert.ok(await page.isHidden("#save"))
  await page.click("#run")
  await received("TEST/P")
  await save("#save",mode+".wav")
 }
 await page.click("#bars")
 assert.ok(await page.isHidden("#adjust"))
 // Hold the first decode while the looping microphone delivers another frame.
 await page.evaluate(()=>{
  const post=Worker.prototype.postMessage
  let held
  Worker.prototype.postMessage=function(job,...args){
   if(this===held)throw Error("Decoder is busy")
   if(job.action!=="decode")return post.call(this,job,...args)
   held=this
   window.resumeDecode=()=>{
    Worker.prototype.postMessage=post
    post.call(held,job,...args)
   }
  }
 })
 await page.click("#scan")
 await page.waitForFunction(()=>window.resumeDecode&&!document.getElementById("progress").hidden)
 await page.waitForSelector("#progress",{state:"hidden"})
 await page.evaluate(()=>window.resumeDecode())
 await page.waitForSelector("#gallery button:nth-child(2)")
 assert.equal(await page.textContent("#counts"),"2 received · 0 missed")
 const stamps=await page.locator("#gallery time").evaluateAll(items=>items.map(t=>Date.parse(t.dateTime)))
 assert.ok(stamps[0]-stamps[1]>3000,"timestamp each frame when captured")
 await page.click("#scan")
 assert.match(await page.textContent("#rx"),/received from N0CALL/)
 await save("#export","capture.wav")
 await page.reload()
 assert.equal(await page.getAttribute("html","lang"),"en")
 await page.waitForSelector("#gallery button")
 await page.locator("#gallery button").first().click()
 assert.ok(await page.evaluate(()=>document.getElementById("viewed").style.maxWidth!==""))
}finally{
 await browser.close()
}
