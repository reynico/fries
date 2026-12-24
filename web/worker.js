importScripts("wasm_exec.js","av1.js","caption.js")

const go=new Go()
const ready=WebAssembly.instantiateStreaming(fetch("fries.wasm"),go.importObject).then(({instance})=>{
 go.run(instance)
})
let av1

function canvas(width,height){
 const ctx=new OffscreenCanvas(width,height).getContext("2d",{alpha:false,willReadFrequently:true})
 ctx.imageSmoothingQuality="high"
 return ctx
}

function encode(call,mode,image,codec,caption){
 const {width,height}=image
 let last,crop
 return fries("encode",call,0,{width,height,mode,caption,encode(w,h,crf,x,y,cw,ch){
  if(!last||last.canvas.width!==w||last.canvas.height!==h){
   const ctx=canvas(w,h)
   ctx.drawImage(image,0,0,w,h)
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

function picture(pixels,caption){
 const ctx=canvas(640,480)
 ctx.putImageData(new ImageData(new Uint8ClampedArray(pixels.buffer),640,480),0,0)
 if(caption){
  const ink=new OffscreenCanvas(1,1)
  drawCaption(ink,caption.text)
  ctx.drawImage(ink,caption.x,caption.y,caption.w,caption.h)
 }
 return ctx.canvas.convertToBlob()
}

self.onmessage=async({data:{id,action,call="",mode="",rate=0,body,caption}})=>{
 try{
  await ready
  if((body?.size??body?.byteLength)>20*1024*1024)throw Error("Input too large (20 MiB maximum)")
  let out
  if(action==="encode"){
   try{out=encode(call,mode,body,await (av1??=AV1()),caption)}
   finally{body.close()}
  }else{
   let input=body
   if(body instanceof Blob)input=new Uint8Array(await body.arrayBuffer())
   else if(ArrayBuffer.isView(body))input=new Uint8Array(body.buffer,body.byteOffset,body.byteLength)
   if(action==="decode"){
    const codec=await (av1??=AV1())
    out=fries(action,call,rate,{bytes:input,decode:b=>decode(codec,b)})
   }else out=fries(action,call,rate,input)
  }
  if(out.error)throw Error(out.error)
  if(action==="scan")return postMessage({id,offset:out.offset})
  const blob=out.wav?new Blob([out.wav],{type:"audio/wav"}):await picture(out.pixels,out.caption)
  // The PNG includes black margins. Limit enlargement of the photo itself to 1.5×.
  const previewWidth=out.width?Math.max(1.5*out.width,2*out.height):undefined
  postMessage({id,blob,info:out.info,previewWidth})
 }catch(e){
  postMessage({id,error:e.message})
 }
}
