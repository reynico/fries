async function radio(action,{call,body,rate,mode}={},signal){
 const params=new URLSearchParams()
 if(call)params.set("call",call)
 if(mode)params.set("mode",mode)
 if(rate)params.set("rate",rate)
 const path=action==="bars"?"bars.png":action
 const res=await fetch("/"+path+"?"+params,body?{method:"POST",body,signal}:{})
 if(!res.ok)throw Object.assign(Error((await res.text()).trim()),{status:res.status})
 return {blob:await res.blob(),info:res.headers.get("X-Result")}
}
