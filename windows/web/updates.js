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
  else if(state==='error'||state==='available'){
    const messages={timeout:'За отведённое время GitHub не ответил.',rate_limit:'GitHub временно ограничил число запросов с этого адреса.',denied:'GitHub отклонил запрос с текущего адреса.',tls:'Не удалось проверить защищённое соединение с GitHub.',relay:'Прокси не смог открыть соединение с GitHub.',route_changed:'Маршрут изменился или ещё не готов. Повтори проверку после подключения.',interrupted:'Проверка прервана.',server:'На стороне GitHub временная ошибка.',missing:'GitHub не нашёл опубликованный выпуск.',metadata:'В ответе GitHub нет подходящего установщика Windows.',http:'GitHub вернул неожиданный ответ.',network:'Не удалось связаться с GitHub.'};
    msg=Object.hasOwn(messages,u?.reason)?messages[u.reason]:'Не удалось проверить обновления.';
    if(u?.reason==='rate_limit'&&Number(u.retryAt)*1000>Date.now())msg+=' Следующая проверка после '+new Intl.DateTimeFormat('ru-RU',{hour:'2-digit',minute:'2-digit'}).format(new Date(u.retryAt*1000))+'.';
  }
  text('update-heading',current?'Установлена версия '+current:'Версия приложения');
  text('update-status',msg);text('update-check',state==='checking'?'Проверяем…':'Проверить');
  check.disabled=pending||!supported||state==='checking'||(u?.reason==='rate_limit'&&Number(u.retryAt)*1000>Date.now());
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
