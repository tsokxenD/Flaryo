'use strict';
// The desktop process owns the allowlisted release feed and opens the official page.
// Nothing from the network is inserted as markup or treated as a navigation URL.
(()=>{
 const get=id=>document.getElementById(id),notice=get('update-notice'),check=get('update-check'),open=get('update-open');
 let pending=false;
 function ver(v){const m=typeof v==='string'&&v.match(/^v?(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})$/);return m?m.slice(1).join('.'):''}
 function checkedStamp(t){const n=Number(t)*1000;if(!Number.isFinite(n)||n<1||n>Date.now()+60000)return '';return new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}).format(new Date(n))}
 function draw(status){
  const u=status?.update,state=u?.state,latest=ver(u?.latest),current=ver(status?.version),available=state==='available'&&!!latest;
  const supported=['idle','checking','current','available','error'].includes(state),stamp=checkedStamp(u?.checkedAt);
  let msg='Проверка ещё не запускалась.';
  if(!supported)msg='Проверка обновлений недоступна.';
  else if(state==='checking')msg='Проверяем стабильные выпуски на GitHub…';
  else if(state==='current')msg='У тебя последняя версия.'+(stamp?' Проверено: '+stamp+'.':'');
  else if(available)msg='Доступна версия '+latest+'. Установщик можно скачать со страницы релиза.';
  else if(state==='error'||state==='available')msg='Не удалось проверить обновления. Можно попробовать ещё раз.';
  text('update-heading',current?'Установлена версия '+current:'Версия приложения');
  text('update-status',msg);text('update-check',state==='checking'?'Проверяем…':'Проверить');
  check.disabled=pending||!supported||state==='checking';
  open.hidden=!available;open.disabled=pending||!available;notice.hidden=!available;
  if(available){text('update-notice-label','Новая версия '+latest);notice.setAttribute('aria-label','Посмотреть обновление до версии '+latest)}
 }
 window.emberlaneSyncUpdates=draw;
 notice.onclick=()=>{if(notice.hidden)return;navigate('prefs',false);requestAnimationFrame(()=>{get('update-card').scrollIntoView({block:'center',behavior:'instant'});open.focus({preventScroll:true})})};
 async function action(op){
  if(pending||(op==='updateCheck'?check.disabled:open.hidden||open.disabled))return;
  pending=true;draw(data);
  try{await act(op);await refresh()}
  catch(e){toast(safeError(e,op==='openUpdate'?'Не удалось открыть страницу релиза.':'Не удалось запустить проверку обновлений.'))}
  finally{pending=false;draw(data)}
 }
 check.onclick=()=>void action('updateCheck');open.onclick=()=>void action('openUpdate');draw(data);
})();
