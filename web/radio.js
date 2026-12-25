function createRadio(signal){
 const worker=new Worker("worker.js")
 const pending=new Map()
 let requestID=0,failed=false
 worker.onmessage=({data})=>{
  const job=pending.get(data.id)
  if(!job)return
  pending.delete(data.id)
  if(data.error)job.reject(Object.assign(Error(data.error),{frameError:true}))
  else job.resolve(data)
 }
 function close(){
  failed=true
  worker.terminate()
  for(const job of pending.values())job.reject(Error("Radio unavailable. Reload the page."))
  pending.clear()
 }
 worker.onerror=close
 signal?.addEventListener("abort",close,{once:true})

 return (action,options={})=>new Promise((resolve,reject)=>{
  if(failed)throw Error("Radio unavailable. Reload the page.")
  const id=++requestID
  worker.postMessage({id,action,...options},action==="encode"?[options.body]:[])
  pending.set(id,{resolve,reject})
 })
}

const radio=createRadio()

if("serviceWorker" in navigator){
 navigator.serviceWorker.register("offline.js").catch(e=>console.warn("Offline cache unavailable",e))
}
