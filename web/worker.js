importScripts("wasm_exec.js","av1.js")

const go=new Go()
const ready=WebAssembly.instantiateStreaming(fetch("fries.wasm"),go.importObject).then(({instance})=>{
 go.run(instance)
})
let av1,jxl

function fit(width,height){
 const scale=Math.min(640/width,480/height)
 return [Math.max(1,Math.round(width*scale)),Math.max(1,Math.round(height*scale))]
}

function canvas(width,height){
 const ctx=new OffscreenCanvas(width,height).getContext("2d",{alpha:false,willReadFrequently:true})
 ctx.imageSmoothingQuality="high"
 return ctx
}

async function encode(call,file,codec){
 const image=await createImageBitmap(file)
 const [width,height]=fit(image.width,image.height)
 const src=canvas(width,height)
 try{
  if(image.width*image.height>24000000)throw Error("Choose a photo up to 24 megapixels.")
  src.drawImage(image,0,0,width,height)
 }finally{image.close()}
 let last
 return fries("encode",call,0,{width,height,encode(w,h,crf){
  if(!last||last.width!==w||last.height!==h){
   const ctx=canvas(w,h)
   ctx.drawImage(src.canvas,0,0,w,h)
   last=ctx.getImageData(0,0,w,h)
  }
  codec.HEAPU8.set(last.data,codec._rgba())
  const n=codec._encode(w,h,crf)
  if(!n)return null
  // Oversized attempts only need to tell the size search to keep going.
  if(n>4096)return new Uint8Array(4096)
  const ptr=codec._obu()
  return codec.HEAPU8.subarray(ptr,ptr+n)
 }})
}

async function picture(data){
 let pixels
 if((data[0]===255&&data[1]===10)||(data[0]===0&&data[4]===74&&data[5]===88&&data[6]===76)){
  jxl??=import("./jxl_dec.js").then(m=>m.default())
  pixels=(await jxl).decode(data.buffer)
 }else{
  const codec=await (av1??=AV1())
  codec.HEAPU8.set(data,codec._obu())
  const size=codec._decode(data.length)
  if(!size)throw Error("Invalid AV1 image")
  const w=size>>>16,h=size&65535
  pixels=new ImageData(new Uint8ClampedArray(codec.HEAPU8.buffer,codec._rgba(),w*h*4),w,h)
 }
 if(!pixels||pixels.width>640||pixels.height>480)throw Error("Invalid image dimensions")
 const ctx=canvas(640,480)
 if(pixels.width===640&&pixels.height===480){
  ctx.putImageData(pixels,0,0)
 }else{
  const src=canvas(pixels.width,pixels.height)
  src.putImageData(pixels,0,0)
  const [w,h]=fit(pixels.width,pixels.height)
  ctx.drawImage(src.canvas,Math.floor((640-w)/2),Math.floor((480-h)/2),w,h)
 }
 return ctx.canvas.convertToBlob()
}

self.onmessage=async({data:{id,action,call="",rate=0,body}})=>{
 try{
  await ready
  if(body?.size>20*1024*1024)throw Error("Input too large (20 MiB maximum)")
  let out
  if(action==="encode"){
   out=await encode(call,body,await (av1??=AV1()))
  }else{
   const bytes=body instanceof Blob?await body.arrayBuffer():body?.buffer
   out=fries(action,call,rate,new Uint8Array(bytes))
  }
  if(out.error)throw Error(out.error)
  const blob=action==="decode"?await picture(out.data):new Blob([out.data],{type:out.mime})
  postMessage({id,blob,info:out.info})
 }catch(e){
  postMessage({id,error:e.message})
 }
}
