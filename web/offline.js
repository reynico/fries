const cacheName="fries-BUILD_HASH"
const assets=["/","/language.js","/radio.js","/worker.js","/capture.js","/caption.js","/photo.js","/receiver.js",
              "/wasm_exec.js","/fries.wasm","/av1.js","/av1.wasm"]

self.oninstall=event=>event.waitUntil((async()=>{
 const cache=await caches.open(cacheName)
 await cache.addAll(assets.map(path=>new Request(path,{cache:"reload"})))
})())

// Wait until all tabs using the previous build have closed before replacing it.
self.onactivate=event=>event.waitUntil((async()=>{
 for(const name of await caches.keys()){
  if(name.startsWith("fries-")&&name!==cacheName)await caches.delete(name)
 }
 await self.clients.claim()
})())

self.onfetch=event=>{
 const url=new URL(event.request.url)
 if(event.request.method!=="GET"||url.origin!==location.origin)return
 const path=url.pathname==="/index.html"?"/":url.pathname
 if(!assets.includes(path))return
 event.respondWith(caches.open(cacheName).then(async cache=>
  await cache.match(path)||fetch(event.request)))
}
