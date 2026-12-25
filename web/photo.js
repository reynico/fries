export function photoEditor(el,reset,caption){
 const img=el("original"),zoom=el("zoom"),fill=el("fill")
 // Work in the receiver's 640 × 480 coordinates. Only encode the visible photo.
 let sourceW,sourceH,turns=0,fit,cover
 let drawW=640,drawH=480,x=0,y=0
 let width=640,height=480,limitX=0,limitY=0

 function pan(dx,dy){
  x=Math.max(-limitX,Math.min(limitX,dx))
  y=Math.max(-limitY,Math.min(limitY,dy))
  img.style.left=(320+x)/640*100+"%"
  img.style.top=(240+y)/480*100+"%"
  reset()
 }
 function layout(){
  const scale=fit*zoom.valueAsNumber
  const previous=drawW
  drawW=Math.max(1,Math.round(sourceW*scale))
  drawH=Math.max(1,Math.round(sourceH*scale))
  const [w,h]=turns%2?[drawH,drawW]:[drawW,drawH]
  width=Math.min(w,640)
  height=Math.min(h,480)
  limitX=(w-width)/2
  limitY=(h-height)/2
  img.style.width=drawW/640*100+"%"
  img.style.height=drawH/480*100+"%"
  img.style.setProperty("--angle",turns*90+"deg")
  const movable=limitX>0||limitY>0
  img.classList.toggle("pan",movable)
  img.tabIndex=movable?0:-1
  setLabel(fill,width===640&&height===480?"Fit photo":"Fill frame")
  caption.setBounds(width,height)
  const ratio=drawW/previous
  pan(x*ratio,y*ratio)
 }
 function orient(){
  const [w,h]=turns%2?[sourceH,sourceW]:[sourceW,sourceH]
  fit=Math.min(640/w,480/h)
  cover=Math.max(640/w,480/h)/fit
  zoom.max=Math.max(3,cover)
  zoom.value=1
  fill.hidden=cover===1
  x=y=0
  layout()
 }
 function setImage(image){
  caption.clearText()
  el("adjust").hidden=el("bars").hidden=!image
  sourceW=image?.naturalWidth??640
  sourceH=image?.naturalHeight??480
  turns=0
  orient()
 }
 el("rotate").onclick=()=>{
  turns=(turns+1)%4
  orient()
 }
 fill.onclick=()=>{
  zoom.value=width===640&&height===480?1:cover
  layout()
 }
 zoom.oninput=layout
 img.onpointerdown=e=>{
  if(e.button!==0||!e.isPrimary||zoom.disabled||!el("editor").hidden||img.tabIndex<0)return
  const startX=x,startY=y,scale=640/el("drop").getBoundingClientRect().width
  img.setPointerCapture(e.pointerId)
  img.onpointermove=move=>{
   if(move.pointerId!==e.pointerId||zoom.disabled)return
   pan(startX+(move.clientX-e.clientX)*scale,startY+(move.clientY-e.clientY)*scale)
  }
 }
 img.onlostpointercapture=()=>{img.onpointermove=null}
 img.onkeydown=e=>{
  if(zoom.disabled||img.tabIndex<0||!e.key.startsWith("Arrow"))return
  e.preventDefault()
  const [dx,dy]={ArrowLeft:[-8,0],ArrowRight:[8,0],ArrowUp:[0,-8],ArrowDown:[0,8]}[e.key]
  pan(x+dx,y+dy)
 }
 async function sourceImage(){
  await img.decode()
  const canvas=new OffscreenCanvas(width,height)
  const ctx=canvas.getContext("2d",{alpha:false})
  ctx.imageSmoothingQuality="high"
  ctx.translate(width/2+x,height/2+y)
  ctx.rotate(turns*Math.PI/2)
  ctx.drawImage(img,-drawW/2,-drawH/2,drawW,drawH)
  return canvas.transferToImageBitmap()
 }
 return {setImage,sourceImage}
}
