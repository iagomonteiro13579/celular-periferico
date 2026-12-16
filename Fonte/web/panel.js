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
  $('timer').textContent='Sem conexão';$('phase').textContent='OFFLINE';
}
$('stop').onclick=async()=>{
  stopped=true;
  try{const res=await call('/stop');finish(res.ok)}catch{finish(false)}
};
$('forget').onclick=async()=>{
 if(!confirm('Revogar o acesso do celular salvo e gerar um novo QR?'))return;
 try{if(!(await call('/forget')).ok)throw Error()}catch{alert('Não foi possível revogar. Encerre o receptor e tente novamente.')}
};
async function poll(){
  try{
    const res=await call('/state');
    if(!res.ok)throw Error();
    const data=await res.json();
    if(stopped)return;
    $('address').textContent='https://'+data.addr;
    $('hash').textContent=data.hash.match(/.{1,4}/g).join(' ');
    $('qr').hidden=!data.qr;$('forget').hidden=!!data.qr;
    $('warning').hidden=!data.qr;
    if(data.qr){
      if($('qr').src!==data.qr)$('qr').src=data.qr;
      $('headline').textContent='Conecte seu celular';
      $('phase').textContent='PRIMEIRO ACESSO';
      $('instructions').textContent='Leia o QR e abra em uma aba normal do Chrome no celular, no mesmo Wi-Fi. Só esse navegador será lembrado. Guarde a página nos favoritos.';
      $('peer').textContent='';
      const s=data.seconds;
      $('timer').textContent='O QR muda em '+Math.floor(s/60)+':'+String(s%60).padStart(2,'0');
    }else{
      $('qr').removeAttribute('src');
      $('headline').textContent=data.active?'Controle conectado':'Celular salvo';
      $('instructions').textContent=data.active?'O celular está controlando a janela em foco. Salve a página nos favoritos do celular para voltar depois.':'Abra o endereço abaixo no mesmo navegador do celular. Se a página já estiver aberta, ela tentará se reconectar.';
      $('phase').textContent=data.active?'EM USO':'AGUARDANDO CONEXÃO';
      $('peer').textContent=data.active?'Celular · '+data.peer:'Pareamento ativo';
      $('timer').textContent='Sem limite de inatividade';
    }
    setTimeout(poll,1200);
  }catch{if(!stopped)finish(false)}
}
poll();
