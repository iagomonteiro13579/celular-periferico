'use strict';
const $=id=>document.getElementById(id);
const secret=location.hash.slice(1);
history.replaceState(null,'','/');
let stopped=false;
const call=path=>fetch(path,{method:'POST',headers:{'X-Panel':secret},signal:AbortSignal.timeout(3500)});
function finish(manual){
  stopped=true;$('qr').hidden=true;$('qr').removeAttribute('src');$('peer').textContent='';
  $('headline').textContent=manual?'Sessão encerrada':'Painel desconectado';
  $('instructions').textContent=manual?'Você já pode fechar esta aba.':'Se a janela preta do Remote Teclado e Mouse estiver aberta, feche-a para parar o receptor.';
  $('stop').hidden=$('warning').hidden=true;
  $('timer').textContent='Sem conexão';$('phase').textContent='OFFLINE';
}
$('stop').onclick=async()=>{
  try{const res=await call('/stop');finish(res.ok)}catch{finish(false)}
};
async function poll(){
  try{
    const res=await call('/state');
    if(!res.ok)throw Error();
    const data=await res.json();
    if(stopped)return;
    $('address').textContent='https://'+data.addr;
    $('hash').textContent=data.hash.match(/.{1,4}/g).join(' ');
    $('qr').hidden=!data.qr;
    if(data.qr){
      if(!$('qr').hasAttribute('src'))$('qr').src=data.qr;
    }else{
      $('qr').removeAttribute('src');
      $('headline').textContent=data.active?'Controle conectado':'Reconectando…';
      $('instructions').textContent=data.active?'Use o touchpad do celular para escolher uma janela. Abra a aba Teclado e digite.':'Volte à mesma aba do celular. O código inicial já foi usado.';
      $('phase').textContent=data.active?'EM USO':'PAUSA';
      $('warning').hidden=true;
      $('peer').textContent='Celular · '+data.peer;
    }
    const s=data.seconds;
    $('timer').textContent=(data.qr?'QR válido por ':data.active?'Expira por inatividade em ':'Reconexão por ')+Math.floor(s/60)+':'+String(s%60).padStart(2,'0');
    setTimeout(poll,1100);
  }catch{if(!stopped)finish(false)}
}
poll();
