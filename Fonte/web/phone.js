'use strict';
const $ = id => document.getElementById(id);
const demo = location.protocol === 'file:';
let token = location.hash.slice(1), ws, ready = demo, retry, lastSeen, ended = false;
if (!demo) history.replaceState(null,'','/');
const pad = $('pad'), box = $('typing'), statusButton = $('status');
function state(label, msg='') {
  statusButton.textContent = label;
  statusButton.classList.toggle('ok',ready);
  $('error').hidden = !msg;
  $('error').textContent = msg;
  box.disabled = !ready;
}
function fail(msg) {
  ended = true; ready = false; clearTimeout(retry);
  ws?.close(); clearPad(); resetText(); state('Desconectado',msg);
}
// The non-extractable signing key stays in this browser profile.
function storageRequest(request) {
  return new Promise((resolve,reject)=>{
    request.onsuccess=()=>resolve(request.result);
    request.onerror=()=>reject(request.error);
  });
}
async function identity() {
  if(!window.crypto?.subtle || !window.indexedDB) throw Error('storage');
  const req=indexedDB.open('remote-device',1);
  req.onupgradeneeded=()=>req.result.createObjectStore('keys');
  const db=await storageRequest(req);
  try {
    const read=()=>storageRequest(db.transaction('keys').objectStore('keys').get('device'));
    let keys=await read();
    if(!keys){
      const created=await crypto.subtle.generateKey({name:'ECDSA',namedCurve:'P-256'},false,['sign','verify']);
      const tx=db.transaction('keys','readwrite');
      await new Promise((resolve,reject)=>{
        tx.oncomplete=resolve;
        tx.onabort=()=>tx.error?.name==='ConstraintError'?resolve():reject(tx.error);
        tx.objectStore('keys').add(created,'device');
      });
      keys=await read();
    }
    return keys;
  }finally{db.close()}
}
const base64=buffer=>btoa(String.fromCharCode(...new Uint8Array(buffer)));
let device,delay=500;
async function prove(nonce){
  device ||= identity();
  const keys=await device;
  const publicKey=await crypto.subtle.exportKey('raw',keys.publicKey);
  const data=new TextEncoder().encode('Remote-v2:'+nonce);
  const signature=await crypto.subtle.sign({name:'ECDSA',hash:'SHA-256'},keys.privateKey,data);
  return JSON.stringify({qr:token,public:base64(publicKey),signature:base64(signature)});
}
function connect() {
  if (ended || demo || document.hidden || (ws && ws.readyState<2)) return;
  clearTimeout(retry);
  state('Conectando…');
  const c=ws=new WebSocket('wss://'+location.host+'/socket');
  const timeout=setTimeout(()=>c.close(),8500);
  let busy=false;
  c.onmessage=async({data})=>{
    if(c!==ws || ended)return;
    lastSeen=Date.now();
    if(data.startsWith('challenge:')){
      try{
        const proof=await prove(data.slice(10));
        if(c===ws && c.readyState===1)c.send(proof);
      }catch{fail('Não foi possível salvar a chave. Use uma aba normal do Chrome, com dados de sites permitidos.')}
    }else if(data==='ok'){
      clearTimeout(timeout);token='';ready=true;delay=500;state('Conectado');
    }else if(data==='denied')fail('Este navegador não está pareado. Leia o QR do PC ou use “Esquecer celular” no painel para trocar de navegador.');
    else if(data==='storage')fail('O PC não conseguiu salvar o pareamento. Confira a pasta de dados do usuário.');
    else if(data==='busy'){busy=true;delay=2500}
    else if(data==='blocked')state('Conectado','O Windows recusou a entrada. Confira a janela em foco.');
  };
  c.onclose=event=>{
    clearTimeout(timeout);
    if(c!==ws || ended)return;
    ready=false;clearPad();resetText();clearMods();
    if(event.code===4003)return fail('O PC esqueceu este celular. Para parear novamente, leia o novo QR.');
    state(busy?'Em outra aba':'Reconectando…',busy?'Feche a outra aba do controle para usar esta.':'Aguardando o PC e o Wi-Fi. A conexão volta automaticamente.');
    clearTimeout(retry);retry=setTimeout(connect,delay);
    delay=Math.min(8000,Math.round(delay*1.6));
  };
}
function refresh(){
 if(ended || demo || document.hidden)return;
 if(ready && Date.now()-lastSeen>9000){
  ready=false;clearPad();clearMods();resetText();ws?.close();ws=null;
 }
 if(!ready)connect();
}
window.addEventListener('online',refresh);
window.addEventListener('focus',refresh);
setInterval(()=>{
  if(demo || !ready || ws.readyState!==1) return;
  if(Date.now()-lastSeen>10500) {refresh();return}
  ws.send('ping');
},3000);

function send(e) {
  if(!ready) return false;
  if(demo) {simulate(e); return true}
  if(ws.readyState!==1 || ws.bufferedAmount>8192 || Date.now()-lastSeen>10000) {
    ws.close(); return false;
  }
  ws.send(JSON.stringify(e)); return true;
}
statusButton.onclick = () => {
  $('title').textContent = demo?'Simulação local':'Sessão local';
  $('description').textContent = demo?'O cursor verde e a área de texto simulam o uso. Esta página não controla o PC.':'Salve a página nos favoritos. Para trocar de celular, use “Esquecer celular” no painel do PC.';
  $('stop').hidden = demo || !ready;
  $('info').showModal();
};
$('back').onclick = ()=>$('info').close();
$('stop').onclick = () => {
  if(ws?.readyState===1) ws.send('bye');
  $('info').close(); fail('Controle pausado. Recarregue esta página para reconectar.');
};
function mode(kb) {
  clearPad(); $('padMode').hidden = kb; $('kbMode').hidden = !kb;
  $('kbTab').setAttribute('aria-pressed',kb);
  $('padTab').setAttribute('aria-pressed',!kb);
  clearMods();
  if(kb && !$('nativeMode').hidden) box.focus(); else {box.blur();resetText()}
}
$('kbTab').onclick = ()=>mode(true);
$('padTab').onclick = ()=>mode(false);
$('speed').oninput = ()=> $('factor').textContent = Number($('speed').value).toFixed(1).replace('.',',')+'×';

let tx=0, ty=0, scroll=0, frame=0, holdTimer, drag=false, multi=false, moved=false, started, clickTime;
const fingers = new Map();
function flush() {
  cancelAnimationFrame(frame); frame=0;
  const x=Math.trunc(tx), y=Math.trunc(ty);
  tx-=x; ty-=y;
  const limit = n=>Math.min(600,Math.max(-600,n));
  if(x || y) send({t:'move',x:limit(x),y:limit(y)});
  const steps = Math.trunc(scroll/32);
  if(steps) {scroll-=32*steps;send({t:'wheel',y:Math.max(-6,Math.min(6,steps))})}
}
function show(msg) {
  $('gesture').textContent=msg; clearTimeout(clickTime);
  clickTime=setTimeout(()=>$('gesture').textContent='',900);
}
function click(v) {
  flush();
  if (!drag && send({t:'click',v})) {
    const b=$(v); b.classList.add('pressed');setTimeout(()=>b.classList.remove('pressed'),120);
    show(v==='left'?'Clique esquerdo':'Clique direito');
  }
}
$('left').onclick = ()=>click('left');
$('right').onclick = ()=>click('right');
function beginDrag() {
  if(send({t:'down'})){drag=true;show('Arrastando');$('left').classList.add('pressed')}
}
setInterval(()=>{if(drag)send({t:'hold'})},350);
function clearPad() {
  clearTimeout(holdTimer);cancelAnimationFrame(frame);frame=tx=ty=scroll=0;
  if(drag)send({t:'up'});
  fingers.clear();drag=multi=moved=false;
  $('left').classList.remove('pressed');pad.classList.remove('inUse');$('pointer').hidden=true;
}
function point(e) {
  const r=pad.getBoundingClientRect();
  $('pointer').hidden=false;
  $('pointer').style.left=(e.clientX-r.left)+'px';$('pointer').style.top=(e.clientY-r.top)+'px';
}
pad.oncontextmenu=e=>e.preventDefault();
pad.onpointerdown=e=>{
  if(!ready || e.button!==0) return;
  pad.setPointerCapture(e.pointerId);
  const x=e.clientX,y=e.clientY;
  fingers.set(e.pointerId,{x,y,x0:x,y0:y});
  if(fingers.size===1) {
    started=performance.now(); point(e);pad.classList.add('inUse');
    holdTimer=setTimeout(beginDrag,450);
  } else {
    multi=true;clearTimeout(holdTimer);flush();$('pointer').hidden=true;
    if(drag){send({t:'up'});drag=false;$('left').classList.remove('pressed')}
  }
};
pad.onpointermove=e=>{
  const p=fingers.get(e.pointerId); if(!p)return;
  const dx=e.clientX-p.x,dy=e.clientY-p.y;
  p.x=e.clientX;p.y=e.clientY;
  if(Math.hypot(p.x-p.x0,p.y-p.y0)>5) {moved=true;clearTimeout(holdTimer)}
  if(multi) {
    if(fingers.size===2) scroll+=dy/2;
  } else {
    point(e);
    if(!moved && !drag)return;
    const scale=Number($('speed').value);
    tx+=dx*scale;ty+=dy*scale;
  }
  if(!frame)frame=requestAnimationFrame(flush);
};
pad.onpointerup=e=>{
  if(!fingers.delete(e.pointerId))return;
  flush();
  if(!fingers.size) {
    if(!drag && !moved && performance.now()-started<420)click(multi?'right':'left');
    clearPad();
  }
};
pad.onpointercancel=clearPad;
pad.onlostpointercapture=e=>{if(fingers.has(e.pointerId))clearPad()};

// A zero-width prefix lets virtual keyboards delete even when the field looks empty.
const prefix='\u200b';
let last='', composing=false;
function resetText() {last='';box.value=prefix;composing=false;box.setSelectionRange(1,1)}
resetText();
function text(v) {
  const chars=Array.from(v.replace(/\r\n?/g,'\n').replace(/[\x00-\x08\x0b-\x1f\x7f]/g,''));
  for(let i=0;i<chars.length;i+=200) if(!send({t:'text',v:chars.slice(i,i+200).join('')}))return false;
  return true;
}
function special(v) {send({t:'key',v});resetText()}
function commit() {
  if(composing || !ready)return;
  if(!box.value) {special('Backspace');return}
  const v=box.value.startsWith(prefix)?box.value.slice(1):box.value;
  const a=Array.from(last), b=Array.from(v);
  let i=0;while(i<a.length && i<b.length && a[i]===b[i])i++;
  if(b.length-i>2048) {state('Limite','Cole até 2.048 caracteres por vez.');resetText();return}
  if(!$('error').hidden)state(demo?'Simulação':'Conectado');
  if(a.length-i>32) {resetText();state('Conectado','Para editar trechos longos, use o cursor no PC.');return}
  for(let n=i;n<a.length;n++)send({t:'key',v:'Backspace'});
  if(!text(b.slice(i).join('')))return;
  last=v;
  if(v.endsWith('\n') || b.length>100)resetText();
  else {box.value=prefix+v;box.setSelectionRange(box.value.length,box.value.length)}
}
box.addEventListener('compositionstart',()=>{composing=true});
box.addEventListener('compositionend',()=>{composing=false;queueMicrotask(commit)});
box.oninput=e=>{if(!e.isComposing)commit()};
box.onbeforeinput=e=>{
  if(composing || e.isComposing || !e.cancelable)return;
  if(e.inputType==='insertLineBreak' || e.inputType==='insertParagraph'){e.preventDefault();special('Enter')}
  if(e.inputType==='deleteContentBackward' && !last){e.preventDefault();special('Backspace')}
};
box.onkeydown=e=>{
  if(e.isComposing || composing)return;
  if(['Enter','Tab','Escape','ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Delete'].includes(e.key)) {
    e.preventDefault();special(({Escape:'Esc',Delete:'Del'})[e.key]||e.key.replace('Arrow',''));
  }
};
box.onblur=()=>{if(!composing)resetText()};
for(const s of ['{','}','(',')','[',']','<','>',';','=','/','_']) {
  const b=document.createElement('button'); b.textContent=s; $('kbMode').querySelector('.symbols').append(b);
}
document.querySelectorAll('#nativeMode button').forEach(b=>{
  b.onmousedown=e=>e.preventDefault();
  b.onclick=()=>{
    if(b.parentNode.className==='symbols'){text(b.textContent);resetText()}
    else special(b.dataset.k||b.textContent);
    box.focus({preventScroll:true});
  };
});
document.addEventListener('visibilitychange',()=>{
  if(document.hidden){clearPad();box.blur();resetText()}
  else refresh();
});
window.addEventListener('pagehide',()=>{clearPad();ws?.close()});
window.addEventListener('pageshow',e=>{if(e.persisted)connect()});
let px=0,py=0,sample='';
function simulate(e){
  if(e.t==='move'){
    px=Math.min(pad.clientWidth-26,Math.max(0,px+e.x));py=Math.min(pad.clientHeight-26,Math.max(0,py+e.y));
    $('mock').style.left=px+'px';$('mock').style.top=py+'px';
  }
  if(e.t==='wheel')show(e.y>0?'Rolar para cima':'Rolar para baixo');
  if(e.t==='text')sample+=e.v;
  if(e.t==='key') {
    if(e.v==='Backspace')sample=Array.from(sample).slice(0,-1).join('');
    else if(e.v==='Enter')sample='';
    else sample+=' ['+e.v+'] ';
  }
  $('caption').textContent='Simulação no PC · '+(sample.slice(-26)||'Digite abaixo');
}
if(demo) {
  state('Simulação');$('mock').hidden=false;px=pad.clientWidth*.72;py=pad.clientHeight*.24;
  simulate({t:'move',x:0,y:0});
} else connect();

// PC mode. Modifiers are staged locally and released in the same Windows batch.
const layouts={
 'ABC':[
 ['Esc','Tab','Left','Right','Del'],
 [...'QWERTYUIOP'],[...'ASDFGHJKL'],
 ['ShiftLocal',...'ZXCVBNM','Backspace'],
 ['ToNumbers','Comma','Cedilla','Space','Dot','Enter']],
 '?123':[
 [...'1234567890'],['Quote','Minus','Equal','BracketL','BracketR','Backslash'],
 ['Acute','Tilde','Cedilla','Comma','Dot','Semicolon','Slash'],
 ['ShiftLocal','Tab','Del','Backspace'],
 ['ToLetters','Comma','Space','Dot','Enter']],
 'Fn':[
 ['Esc','PrintScreen','ScrollLock','Pause'],
 ['F1','F2','F3','F4'],['F5','F6','F7','F8'],['F9','F10','F11','F12'],
 ['CapsLock','Tab','Menu','Del']],
 'Editar':[
 ['Insert','Home','PageUp'],['Del','End','PageDown'],
 ['Tab','Up','Backspace'],['Left','Down','Right'],['Esc','Space','Enter']],
 'Num':[
 ['NumLock','NumDivide','NumMultiply','NumMinus'],
 ['Num7','Num8','Num9','NumPlus'],['Num4','Num5','Num6','Backspace'],
 ['Num1','Num2','Num3','NumEnter'],['Num0','NumDecimal','NumComma']],
 'Mídia':[
 ['VolumeDown','Mute','VolumeUp'],['Previous','PlayPause','Next'],['StopMedia']]
};
const labels={ShiftLocal:'⇧',ToNumbers:'?123',ToLetters:'ABC',Mute:'Silenciar',VolumeDown:'Volume −',VolumeUp:'Volume +',Previous:'Anterior',PlayPause:'Tocar / Pausar',Next:'Próxima',StopMedia:'Parar',
 Backspace:'⌫',CapsLock:'Caps',Cedilla:'Ç',Space:'Espaço',Enter:'Enter ↵',
 Left:'←',Up:'↑',Right:'→',Down:'↓',Minus:'-',Equal:'=',Quote:"'",Acute:'´',Tilde:'~',
 BracketL:'[',BracketR:']',Backslash:'\\',Comma:',',Dot:'.',Semicolon:';',Slash:'/',
 PrintScreen:'PrtSc',ScrollLock:'Scroll',Insert:'Ins',PageUp:'PgUp',PageDown:'PgDn',
 NumLock:'Num Lk',NumDivide:'/',NumMultiply:'×',NumMinus:'−',NumPlus:'+',NumEnter:'Enter',NumDecimal:',',NumComma:'.'};
const shifted={Quote:'"',1:'!',2:'@',3:'#',4:'$',5:'%',6:'¨',7:'&',8:'*',9:'(',0:')',Minus:'_',Equal:'+',Acute:'`',BracketL:'{',BracketR:'}',Tilde:'^',Backslash:'|',Comma:'<',Dot:'>',Semicolon:':',Slash:'?'};
let group='ABC', rightSide=false, mods=[];
const display=k=>labels[k]||k.replace(/^Num(\d)$/,'$1');
function button(parent, label, fn){
 const b=document.createElement('button');b.type='button';b.textContent=label;b.onclick=fn;parent.append(b);return b;
}
function updateMods(){
 for(const b of $('mods').children)b.setAttribute('aria-pressed',mods.includes(b.dataset.name));
 $('combo').textContent=mods.length?mods.join(' + ')+' + …':'Escolha uma tecla';
 $('only').disabled=!mods.length;
 $('clearMods').disabled=!mods.length;
 for(const b of $('board').querySelectorAll('button')){
   const name=b.dataset.name;
   const upper=mods.some(x=>x.endsWith('Shift'));
   let label=upper && shifted[name] || display(name);
   if(group==='ABC'){
     if(name==='Space')label='Português';
     if(name==='Enter')label='↵';
     if(!upper && (/^[A-Z]$/.test(name)||name==='Cedilla'))label=label.toLowerCase();
   }
   if(name==='ShiftLocal')b.setAttribute('aria-pressed',upper);
   b.textContent=label;
 }
}
function clearMods(){mods=[];updateMods()}
function renderMods(){
 $('mods').replaceChildren();
 const names=rightSide?['RCtrl','RShift','Alt','AltGr','RWin']:['Ctrl','Shift','Alt','AltGr','Win'];
 for(const name of names){
   const b=button($('mods'),name,()=>{
     if(mods.includes(name))mods=mods.filter(x=>x!==name);else mods.push(name);
     updateMods();
   });
   b.dataset.name=name;
 }
 $('side').textContent=rightSide?'Lado dir.':'Lado esq.';
 updateMods();
}
function playKey(name){
 if(!name && !mods.length)return;
 const combo=[...mods,display(name)].filter(Boolean).join(' + ');
 const sent=send({t:'chord',v:name,mods:[...mods]});
 clearMods();
 if(sent)$('combo').textContent=(demo?'Simulado · ':'Enviado · ')+combo;
}
function choose(label){group=label;renderBoard()}
function bindKey(b,name){
  b.dataset.name=name;b.title=name;
  if(name==='ToNumbers'){b.onclick=()=>choose('?123');return}
  if(name==='ToLetters'){b.onclick=()=>choose('ABC');return}
  if(name==='ShiftLocal'){
    b.setAttribute('aria-label','Shift');
    b.onclick=()=>$('mods').querySelector('[data-name$="Shift"]').click();
    return;
  }
  const idx='QWERTYUIOP'.indexOf(name);
  if(group==='ABC' && idx>=0)b.dataset.hint='1234567890'[idx];
  if(['Backspace','Left','Up','Down','Right','Space','Tab','Del','Enter'].includes(name))b.setAttribute('aria-label',name);
  if(!b.dataset.hint && !(group==='ABC' && name==='C'))return;
  let timer,held=false;
  const cancel=()=>clearTimeout(timer);
  b.onpointerdown=e=>{
    if(!e.isPrimary || e.button!==0)return;
    held=false;cancel();
    timer=setTimeout(()=>{
      if(!b.isConnected || document.hidden)return;
      held=true;
      playKey(b.dataset.hint || 'Cedilla');
    },460);
  };
  b.onpointercancel=b.onpointerleave=b.onpointerup=cancel;
  b.oncontextmenu=e=>e.preventDefault();
  b.onclick=()=>{cancel();if(!held)playKey(name);held=false};
}
function renderBoard(){
 $('board').dataset.group=group;
 for(const b of $('groups').children)b.setAttribute('aria-pressed',b.textContent===group);
 $('board').replaceChildren();
 for(const keys of layouts[group]){
  const row=document.createElement('div');row.className='row';$('board').append(row);
  for(const name of keys){
    const b=button(row,display(name),()=>playKey(name));bindKey(b,name);
  }
 }
 $('help').textContent=({
  'ABC':'Segure as letras de cima para números ou C para ç. Para atalhos, toque nos modificadores antes da letra.',
  '?123':'Toque em Shift para alternar os símbolos do layout ABNT2. A tecla ABC volta às letras.',
  'Fn':'F1 a F12 e funções do PC. A tecla Fn física do notebook depende do fabricante.',
  'Editar':'Use Shift com as setas para selecionar ou Ctrl com as setas para avançar por palavras.',
  'Num':'Num Lk alterna o teclado numérico do Windows.',
  'Mídia':'Controle o volume e a reprodução no computador.'
 })[group];
 updateMods();
}
for(const label of Object.keys(layouts))button($('groups'),label,()=>choose(label));
$('only').onclick=()=>playKey('');
$('side').onclick=()=>{rightSide=!rightSide;mods=[];renderMods()};
$('clearMods').onclick=clearMods;
function pcMode(pc){
 try{localStorage.setItem('keyboard',pc?'pc':'phone')}catch{}
 box.blur();resetText();clearMods();
 $('nativeMode').hidden=pc;$('pcMode').hidden=!pc;
 $('native').setAttribute('aria-pressed',!pc);$('pc').setAttribute('aria-pressed',pc);
 if(!pc)box.focus();
}
$('pc').onclick=()=>pcMode(true);
$('native').onclick=()=>pcMode(false);
document.addEventListener('visibilitychange',()=>{if(document.hidden)clearMods()});
renderMods();renderBoard();
try{if(localStorage.getItem('keyboard')==='phone')pcMode(false)}catch{}
