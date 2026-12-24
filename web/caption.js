// Use the same outlined lettering in the editor and on the received PNG.
function drawCaption(ink,value){
 const ctx=ink.getContext("2d")
 const font="bold 80px sans-serif"
 ctx.font=font
 const m=ctx.measureText(value)
 ink.width=Math.ceil(m.actualBoundingBoxLeft+m.actualBoundingBoxRight)+24
 ink.height=Math.ceil(m.actualBoundingBoxAscent+m.actualBoundingBoxDescent)+24
 ctx.font=font
 ctx.lineWidth=11
 ctx.lineJoin="round"
 ctx.fillStyle="white"
 const left=12+m.actualBoundingBoxLeft,base=12+m.actualBoundingBoxAscent
 ctx.strokeText(value,left,base)
 ctx.fillText(value,left,base)
}

function captionEditor(el,reset,callsign){
 const preview=el("original"),drop=el("drop")
 // Keep the caption in the same pixel coordinates as the fitted photo.
 const caption=el("caption"), text=el("text"), editor=el("editor")
 const ink=caption.querySelector("canvas")
 let width=640,height=480,x,y,size,autoCall
 function place(cx,cy,fontSize){
  const scale=Math.min(fontSize/80,width/ink.width,height/ink.height)
  const w=ink.width*scale,h=ink.height*scale
  x=Math.max(w/2,Math.min(cx,width-w/2))
  y=Math.max(h/2,Math.min(cy,height-h/2))
  size=scale*80
  caption.style.left=(320-width/2+x-w/2)/640*100+"%"
  caption.style.top=(240-height/2+y-h/2)/480*100+"%"
  caption.style.width=w/640*100+"%"
 }
 function drawText(){
  reset()
  const value=text.value.trim()
  caption.hidden=!value
  if(!value)return
  drawCaption(ink,value)
  place(x,y,size)
 }
 function editing(on){
  editor.hidden=!on
  el("tools").hidden=on
  caption.classList.toggle("selected",on)
  setLabel(el("addText"),caption.hidden?"Add text":"Edit text")
 }
 el("addText").onclick=()=>{
  if(caption.hidden){
   x=width/2
   y=height*.18
   size=48
   autoCall=true
   text.value="CQ CQ "+callsign()
   drawText()
  }
  editing(true)
  text.focus()
  text.select()
 }
 text.oninput=()=>{autoCall=false;drawText()}
 text.onkeydown=e=>{
  if(!e.isComposing&&(e.key==="Enter"||e.key==="Escape"))editing(false)
 }
 function clearText(){
  text.value=""
  caption.hidden=true
  editing(false)
 }
 el("removeText").onclick=()=>{clearText();reset()}
 el("done").onclick=()=>editing(false)
 caption.onkeydown=e=>{
  if(e.key==="Delete"||e.key==="Backspace")el("removeText").click()
  else if(e.key==="Enter"||e.key===" ")el("addText").click()
  else if(e.key==="Escape")editing(false)
  else if(e.key.startsWith("Arrow")){
   const [dx,dy]={ArrowLeft:[-4,0],ArrowRight:[4,0],ArrowUp:[0,-4],ArrowDown:[0,4]}[e.key]
   place(x+dx,y+dy,size)
   reset()
  }else return
  e.preventDefault()
 }
 drop.onclick=e=>{
  if(editor.hidden||e.target!==preview||caption.hidden)return
  const r=drop.getBoundingClientRect()
  place((e.clientX-r.left)*640/r.width-320+width/2,(e.clientY-r.top)*480/r.height-240+height/2,size)
  reset()
 }
 caption.onpointerdown=e=>{
  if(e.button!==0||!e.isPrimary)return
  editing(true)
  caption.focus({preventScroll:true})
  caption.setPointerCapture(e.pointerId)
  const startX=x,startY=y,startSize=size
  const scale=640/drop.getBoundingClientRect().width
  caption.onpointermove=move=>{
   if(move.pointerId!==e.pointerId||caption.inert)return
   const dx=(move.clientX-e.clientX)*scale,dy=(move.clientY-e.clientY)*scale
   if(e.target===el("resize")){
    const delta=(dx*ink.width+dy*ink.height)/(ink.width**2+ink.height**2)
    place(startX,startY,Math.max(20,startSize+160*delta))
   }else place(startX+dx,startY+dy,startSize)
   reset()
  }
 }
 caption.onlostpointercapture=()=>{caption.onpointermove=null}
 async function sourceImage(){
  await preview.decode()
  const canvas=new OffscreenCanvas(width,height)
  const ctx=canvas.getContext("2d",{alpha:false})
  ctx.imageSmoothingQuality="high"
  ctx.drawImage(preview,0,0,width,height)
  return canvas.transferToImageBitmap()
 }
 function annotation(){
  if(caption.hidden)return
  const cx=320-width/2+x,cy=240-height/2+y
  const dx=ink.width*size/160,dy=ink.height*size/160
  return {text:text.value.trim(),left:Math.max(0,Math.floor(cx-dx)),top:Math.max(0,Math.floor(cy-dy)),
          right:Math.min(640,Math.ceil(cx+dx)),bottom:Math.min(480,Math.ceil(cy+dy))}
 }
 function setImage(w=640,h=480){
  const scale=Math.min(640/w,480/h)
  width=Math.max(1,Math.round(w*scale))
  height=Math.max(1,Math.round(h*scale))
  clearText()
 }
 function updateCall(){
  if(autoCall&&!caption.hidden){
   text.value="CQ CQ "+callsign()
   drawText()
  }
 }
 function setBusy(on){
  caption.inert=on
  if(on)editing(false)
 }
 return {setImage,updateCall,setBusy,sourceImage,annotation}
}
