'use strict';
const $=id=>document.getElementById(id);
let secret=location.hash.slice(1);
try{
 if(secret)sessionStorage.setItem('panel',secret);
 else secret=sessionStorage.getItem('panel');
}catch{}
history.replaceState(null,'','/');
let stopped=false;
const call=path=>fetch(path,{method:'POST',headers:{'X-Panel':secret},signal:AbortSignal.timeout(3500)});
function finish(manual){
  stopped=true;$('qr').hidden=true;$('qr').removeAttribute('src');$('peer').textContent='';
  $('headline').textContent=manual?'Receptor encerrado':'Painel desconectado';
  $('instructions').textContent=manual?'Seu pareamento foi mantido. Para voltar, abra o atalho do PC.':'Se a janela preta do Remote Teclado e Mouse estiver aberta, feche-a para parar o receptor.';
  $('forget').hidden=$('stop').hidden=$('warning').hidden=true;
  document.querySelector('.pairActions').hidden=true;
  $('timer').textContent='Sem conexão';$('phase').textContent='OFFLINE';
}
$('stop').onclick=async()=>{
  stopped=true;
  try{const res=await call('/stop');finish(res.ok)}catch{finish(false)}
};
$('forget').onclick=async()=>{
 if(!confirm('Revogar o acesso do navegador salvo?'))return;
 try{if(!(await call('/forget')).ok)throw Error()}catch{alert('Não foi possível revogar. Encerre o receptor e tente novamente.')}
};
for(const [id,path] of [['app','/android'],['browser','/web'],['revoke','/revoke-app']]){
 $(id).onclick=async()=>{
  if(id==='revoke' && !confirm('Revogar o acesso do APK Android?'))return;
  try{if(!(await call(path)).ok)throw Error()}catch{alert('Confira se o receptor está aberto.')}
 };
}
async function poll(){
  try{
    const res=await call('/state');
    if(!res.ok)throw Error();
    const data=await res.json();
    if(stopped)return;
    $('address').textContent='https://'+data.addr;
    $('hash').textContent=data.hash.match(/.{1,4}/g).join(' ');
    $('qr').hidden=!data.qr;$('forget').hidden=!data.web||!!data.appQR;
    $('app').hidden=data.app||!!data.appQR;$('revoke').hidden=!data.app;
    $('browser').hidden=data.web||!!data.qr&&!data.appQR;
    $('warning').hidden=!data.qr||!!data.appQR;
    if(data.qr){
      $('qr').style.width='auto';
      $('qr').style.maxWidth='100%';
      $('qr').parentElement.style.padding='6px';
      if($('qr').src!==data.qr)$('qr').src=data.qr;
      $('headline').textContent=data.appQR?'Conecte o aplicativo':'Conecte seu celular';
      $('phase').textContent=data.appQR?'APK ANDROID':'NAVEGADOR';
      $('instructions').textContent=data.appQR?'No aplicativo Remote, toque em Ler QR do PC e aponte para este código. Se o navegador estiver controlando o PC, feche a aba do celular.':'Para usar o aplicativo instalado, clique em Parear APK. Para usar o navegador, leia o QR ao lado com a câmera do celular.';
      $('peer').textContent='';
      const s=data.seconds;
      $('timer').textContent='QR válido por '+Math.floor(s/60)+':'+String(s%60).padStart(2,'0');
    }else{
      $('qr').removeAttribute('src');
      $('headline').textContent=data.active?'Controle conectado':'Celular salvo';
      $('instructions').textContent=data.active?'O celular controla a janela em foco. Para trocar de modo, feche o controle atual e abra o outro.':data.app?'Abra o aplicativo no mesmo Wi-Fi. Ele procura este PC automaticamente.':'Abra o endereço abaixo no mesmo navegador ou clique em Parear APK para usar o aplicativo.';
      $('phase').textContent=data.active?'EM USO':'AGUARDANDO CONEXÃO';
      $('peer').textContent=data.active?(data.usingApp?'Android':'Navegador')+' · '+data.peer:(data.app?'APK salvo':'Navegador salvo');
      $('timer').textContent='Sem limite de inatividade';
    }
    setTimeout(poll,1200);
  }catch{if(!stopped)finish(false)}
}
poll();
