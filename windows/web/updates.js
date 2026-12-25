'use strict';
// The desktop process owns the allowlisted release feed and opens the official page.
// Nothing from the network is inserted as markup or treated as a navigation URL.
(()=>{
 const get=id=>document.getElementById(id),notice=get('update-notice'),check=get('update-check'),open=get('update-open');
 let pending=false,confirmedVersion='';const release=get('update-release'),cancel=get('update-cancel'),progress=get('update-progress'),confirmation=get('update-confirm');
 function ver(v){const m=typeof v==='string'&&v.match(/^v?(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})\.(0|[1-9]\d{0,7})([a-z]?)$/);return m?m.slice(1,4).join('.')+m[4]:''}
 function checkedStamp(t){const n=Number(t)*1000;if(!Number.isFinite(n)||n<1||n>Date.now()+60000)return '';return new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}).format(new Date(n))}
 function draw(status){
  const u=status?.update,state=u?.state,latest=ver(u?.latest),current=ver(status?.version),available=state==='available'&&!!latest;
  const install=status?.binaryUpdate||{},installBusy=['checking','downloading','verifying','restarting'].includes(install.state),canInstall=available&&u?.installable===true;
  const supported=['idle','checking','current','available','error'].includes(state),stamp=checkedStamp(u?.checkedAt);
  let msg='Проверка ещё не запускалась.';
  if(!supported)msg='Проверка обновлений недоступна.';
  else if(state==='checking')msg='Проверяем стабильные выпуски на GitHub…';
  else if(state==='current')msg='У тебя последняя версия.'+(stamp?' Проверено: '+stamp+'.':'');
  else if(available)msg='Доступна версия '+latest+(canInstall?'. Можно обновить прямо здесь.':'. Выпуск можно открыть на GitHub.');
  else if(state==='error'||state==='available'){
    const messages={timeout:'За отведённое время GitHub не ответил.',rate_limit:'GitHub временно ограничил число запросов с этого адреса.',denied:'GitHub отклонил запрос с текущего адреса.',tls:'Не удалось проверить защищённое соединение с GitHub.',relay:'Прокси не смог открыть соединение с GitHub.',route_changed:'Маршрут изменился или ещё не готов. Повтори проверку после подключения.',interrupted:'Проверка прервана.',server:'На стороне GitHub временная ошибка.',missing:'GitHub не нашёл опубликованный выпуск.',metadata:'В ответе GitHub нет подходящего установщика Windows.',http:'GitHub вернул неожиданный ответ.',network:'Не удалось связаться с GitHub.'};
    msg=Object.hasOwn(messages,u?.reason)?messages[u.reason]:'Не удалось проверить обновления.';
    if(u?.reason==='rate_limit'&&Number(u.retryAt)*1000>Date.now())msg+=' Следующая проверка после '+new Intl.DateTimeFormat('ru-RU',{hour:'2-digit',minute:'2-digit'}).format(new Date(u.retryAt*1000))+'.';
  }
  if(install.state==='checking')msg='Подтверждаем выпуск и контрольную сумму…';
  else if(install.state==='downloading')msg='Скачиваем обновление… '+(Number(install.bytes||0)/1048576).toFixed(1)+' / '+(Number(install.total||0)/1048576).toFixed(1)+' МБ';
  else if(install.state==='verifying')msg='Проверяем SHA-256 и содержимое архива…';
  else if(install.state==='restarting')msg='Сохраняем настройки, перезапускаем Flaryo…';
  else if(install.state==='error'||install.state==='cancelled')msg=install.message||'Не удалось применить обновление.';
  progress.hidden=install.state!=='downloading';progress.value=install.total>0?100*install.bytes/install.total:0;
  cancel.hidden=!installBusy||install.state==='restarting';cancel.disabled=pending;release.hidden=!available;release.disabled=pending||installBusy;
  text('update-heading',current?'Установлена версия '+current:'Версия приложения');
  text('update-status',msg);text('update-check',state==='checking'?'Проверяем…':'Проверить');
  check.disabled=pending||installBusy||!supported||state==='checking'||(u?.reason==='rate_limit'&&Number(u.retryAt)*1000>Date.now());
  open.hidden=!canInstall;open.disabled=pending||!canInstall||installBusy;notice.hidden=!available;
  if(available){text('update-notice-label','Новая версия '+latest);notice.setAttribute('aria-label','Посмотреть обновление до версии '+latest)}
 }
 window.emberlaneSyncUpdates=draw;
 notice.onclick=()=>{if(notice.hidden)return;navigate('prefs',false);requestAnimationFrame(()=>{get('update-card').scrollIntoView({block:'center',behavior:'instant'});(open.hidden?release:open).focus({preventScroll:true})})};
 async function action(op){
  if(pending)return;
  pending=true;draw(data);
  try{await act(op,op==='updateInstall'?{host:confirmedVersion}:{});await refresh()}
  catch(e){toast(safeError(e,op==='openUpdate'?'Не удалось открыть страницу релиза.':'Не удалось запустить проверку обновлений.'))}
  finally{pending=false;draw(data)}
 }
 check.onclick=()=>void action('updateCheck');release.onclick=()=>void action('openUpdate');cancel.onclick=()=>void action('updateCancel');
 open.onclick=()=>{if(open.hidden||open.disabled)return;confirmedVersion=ver(data?.update?.latest);if(confirmedVersion){text('update-confirm-title','Обновить до '+confirmedVersion+'?');dialogOpen('update-confirm',get('update-accept'))}};
 get('update-not-now').onclick=()=>confirmation.close();
 get('update-accept').onclick=()=>{if(!confirmedVersion||confirmedVersion!==ver(data?.update?.latest)){confirmation.close();return}confirmation.close();void action('updateInstall')};
 draw(data);
})();
