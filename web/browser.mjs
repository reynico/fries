import assert from "node:assert/strict"
import {chromium} from "playwright-core"

const [url,dir]=process.argv.slice(2)
const browser=await chromium.launch({
 executablePath:"/usr/bin/chromium",
 args:["--no-sandbox","--disable-dev-shm-usage","--use-fake-device-for-media-stream",
       "--use-fake-ui-for-media-stream","--use-file-for-fake-audio-capture="+dir+"/native.wav"]
})
const page=await browser.newPage()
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

try{
 await page.goto(url)
 await page.waitForFunction(()=>!!navigator.serviceWorker.controller)
 await page.context().setOffline(true)
 await page.reload()
 await page.waitForFunction(()=>document.getElementById("original").naturalWidth===640)
 assert.equal(await page.inputValue("#mode"),"fast")
 await page.setInputFiles("#wav",dir+"/native.wav")
 await received("N0CALL")
 const match=await page.evaluate(async()=>{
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
 assert.ok(match,"native color bars")
 await page.selectOption("#mode","robust")
 await page.click("#run")
 await received("N0CALL")
 await save("#save","bars.wav")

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
  await openPhoto(await canvas.convertToBlob({type:"image/jpeg"}))
 })
 await page.fill("#call","test/p")
 for(const mode of ["fast","balanced","robust"]){
  await page.selectOption("#mode",mode)
  assert.ok(await page.isHidden("#player"))
  assert.ok(await page.isHidden("#save"))
  await page.click("#run")
  await received("TEST/P")
  await save("#save",mode+".wav")
 }
 await page.click("#bars")
 await page.click("#scan")
 await page.waitForSelector("#gallery button")
 await page.click("#scan")
 assert.match(await page.textContent("#rx"),/received from N0CALL/)
 await save("#export","capture.wav")
 await page.reload()
 await page.waitForSelector("#gallery button")
}finally{
 await browser.close()
}
