importScripts("wasm_exec.js","av1.js")

const go=new Go()
const ready=WebAssembly.instantiateStreaming(fetch("fries.wasm"),go.importObject).then(({instance})=>{
 go.run(instance)
})
let av1

function fit(width,height){
 const scale=Math.min(640/width,480/height)
 return [Math.max(1,Math.round(width*scale)),Math.max(1,Math.round(height*scale))]
}

function canvas(width,height){
 const ctx=new OffscreenCanvas(width,height).getContext("2d",{alpha:false,willReadFrequently:true})
 ctx.imageSmoothingQuality="high"
 return ctx
}

async function encode(call,mode,file,codec){
 const image=await createImageBitmap(file)
 const [width,height]=fit(image.width,image.height)
 const src=canvas(width,height)
 try{
  if(image.width*image.height>24000000)throw Error("Choose a photo up to 24 megapixels.")
  src.drawImage(image,0,0,width,height)
 }finally{image.close()}
 let last,crop
 return fries("encode",call,0,{width,height,mode,encode(w,h,crf,x,y,cw,ch){
  if(!last||last.canvas.width!==w||last.canvas.height!==h){
   const ctx=canvas(w,h)
   ctx.drawImage(src.canvas,0,0,w,h)
   last=ctx
   crop=null
  }
  if(!crop||crop.x!==x||crop.y!==y)crop={x,y,data:last.getImageData(x,y,cw,ch).data}
  codec.HEAPU8.set(crop.data,codec._rgba())
  // The extra lossless search keeps sharp edges within a tile's budget.
  const speed=cw!==w&&crf===0?1:6
  const n=codec._encode(cw,ch,crf,speed)
  if(!n)return null
  // Oversized attempts only need to tell the size search to keep going.
  if(n>4096)return new Uint8Array(4096)
  const ptr=codec._obu()
  return codec.HEAPU8.subarray(ptr,ptr+n)
 }})
}

function decode(codec,data){
 codec.HEAPU8.set(data,codec._obu())
 const size=codec._decode(data.length)
 if(!size)return null
 const width=size>>>16,height=size&65535
 return new ImageData(new Uint8ClampedArray(codec.HEAPU8.buffer,codec._rgba(),width*height*4),width,height)
}

async function picture(out){
 const pixels=out.pixels
  ? new ImageData(new Uint8ClampedArray(out.pixels.buffer),640,480)
  : decode(await av1,out.data)
 if(!pixels)throw Error("Invalid AV1 image")
 const {width,height}=pixels
 const ctx=canvas(640,480)
 if(width===640&&height===480){
  ctx.putImageData(pixels,0,0)
 }else{
  const src=canvas(width,height)
  src.putImageData(pixels,0,0)
  const [w,h]=fit(width,height)
  ctx.drawImage(src.canvas,Math.floor((640-w)/2),Math.floor((480-h)/2),w,h)
 }
 return ctx.canvas.convertToBlob()
}

self.onmessage=async({data:{id,action,call="",mode="",rate=0,body}})=>{
 try{
  await ready
  if(body?.size>20*1024*1024)throw Error("Input too large (20 MiB maximum)")
  let out
  if(action==="encode"){
   out=await encode(call,mode,body,await (av1??=AV1()))
  }else{
   const bytes=body instanceof Blob?await body.arrayBuffer():body?.buffer
   const input=new Uint8Array(bytes)
   if(action==="scan")return postMessage({id,...fries(action,call,rate,input)})
   if(action==="decode"){
    const codec=await (av1??=AV1())
    out=fries(action,call,rate,{bytes:input,decode:b=>decode(codec,b)})
   }else out=fries(action,call,rate,input)
  }
  if(out.error)throw Error(out.error)
  const blob=out.mime?new Blob([out.data],{type:out.mime}):await picture(out)
  postMessage({id,blob,info:out.info})
 }catch(e){
  postMessage({id,error:e.message})
 }
}
