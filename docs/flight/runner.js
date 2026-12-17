importScripts('wasm_exec.js');
let initialized=null;
self.prompt=()=>null;
async function init(){
  const go=new Go();
  const res=await fetch('https://raw.githubusercontent.com/cron613/agor/3c33f74095db991e5d8842386229ddfa7f030888/web/agor.wasm');
  if(!res.ok)throw Error('WASM download failed: '+res.status);
  const {instance}=await WebAssembly.instantiate(await res.arrayBuffer(),go.importObject);
  go.run(instance).catch(err=>postMessage({type:'error',message:String(err)}));
  if(typeof self.__agor_run!=='function')throw Error('Agor bridge unavailable');
}
self.onmessage=async e=>{
  try{
    if(!initialized)initialized=init();
    await initialized;
    const t=performance.now();
    const output=self.__agor_run(String(e.data.source));
    postMessage({type:'result',output,ms:performance.now()-t});
  }catch(err){postMessage({type:'error',message:String(err)})}
};