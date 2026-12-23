// Public builds only. No network API, user-controlled URL or package-install path in this view.
'use strict';
(() => {
 const $=s=>document.getElementById(s), api=window.Ember, key='emberlane.public.release.dismissed.v1';
 const allowed=new Set(['idle','checking','current','available','offline','unconfigured','notPublished','deferred']);
 const version=x=>typeof x==='string'&&/^v?[0-9]+(?:\.[0-9]+){1,3}(?:[-+][A-Za-z0-9.-]{1,32})?$/.test(x)?x:'';
 const snoozeMs=86400000;let dismissed='',until=0,wake=0;try{const rec=JSON.parse(localStorage.getItem(key)||'null');if(rec&&typeof rec.version==='string'&&Number.isFinite(rec.until)){dismissed=rec.version;until=rec.until}}catch(e){}
 const fallback={state:'unconfigured',version:'',latest:'',auto:false,checkedAt:0};
 function read(){try{let raw=api.releaseStatus(),v=typeof raw==='string'?JSON.parse(raw):raw;if(!v||!allowed.has(v.state))return fallback;return {state:v.state,version:version(v.version),latest:version(v.latest),auto:v.auto===true&&v.state!=='unconfigured',checkedAt:typeof v.checkedAt==='number'&&Number.isFinite(v.checkedAt)&&v.checkedAt>0&&v.checkedAt<=Date.now()+60000?v.checkedAt:0}}catch(e){return fallback}}
 function action(a,text,cls=''){return '<button type="button" class="'+cls+'" data-release="'+a+'">'+text+'</button>'}
 function mount(node,html){if(!node.firstElementChild)node.innerHTML=html}
 function draw(){
  if(wake){clearTimeout(wake);wake=0}const banner=$('release-banner'),cfg=$('release-settings');if(!banner&&!cfg)return;const s=read(),has=s.state==='available'&&!!s.latest;
  if(banner){
   const left=until-Date.now(),snoozed=s.latest===dismissed&&left>0&&left<=snoozeMs+60000;const show=has&&!snoozed;if(has&&snoozed&&!document.hidden)wake=setTimeout(draw,Math.min(snoozeMs,left)+50);
   banner.hidden=!show;
   if(show){mount(banner,'<div class="release-lead"><span class="release-mark">'+ic('release',19)+'</span><div><b class="release-head"></b><small>Новая версия приложения</small></div></div><div class="release-actions">'+action('open','Открыть релиз','release-main')+'<button type="button" data-release="dismiss" class="release-later" aria-label="Напомнить через сутки">Позже</button>'+'</div>');
    banner.querySelector('.release-head').textContent='Emberlane '+s.latest}
  }
  if(!cfg)return;
  mount(cfg,'<h3>Обновления</h3><div class="release-sheet"><div class="release-meta"><b class="release-version"></b><p class="release-info" role="status" aria-live="polite"></p></div><button type="button" class="s-row" data-release="check">'+ic('retry',21)+'<span class="stack"><b>Проверить обновления</b><small class="release-date"></small></span>'+ic('chev',18)+'</button><button type="button" class="s-row" data-release="auto" role="switch">'+ic('clock',21)+'<span class="stack"><b>Проверять при открытии</b><small>Не чаще раза в сутки</small></span><span aria-hidden="true" class="switch"></span></button><div class="release-open" hidden>'+action('open','Открыть релиз','release-main')+'</div><p class="release-privacy">Версию проверяем на GitHub. При работающем прокси запрос идёт через него. Без подключения GitHub видит ваш обычный IP. Пока прокси подключается или трафик заблокирован, проверку откладываем. APK не скачивается автоматически.</p></div>');
  const text={idle:'Можно проверить новую версию.',checking:'Проверяем релиз на GitHub…',available:has?'Доступна версия '+s.latest+'.':'Не удалось прочитать версию релиза.',current:'Установлена актуальная версия.',offline:'Не удалось связаться с GitHub. Попробуйте позже.',unconfigured:'В этой сборке источник обновлений не настроен.',notPublished:'В последних релизах Android-сборка не найдена.',deferred:'Проверка отложена: дождитесь готовности прокси или отключите его.'};
  const write=(selector,v)=>{const n=cfg.querySelector(selector);if(n.textContent!==v)n.textContent=v};
  write('.release-version',s.version?'Emberlane '+s.version:'Версия приложения');write('.release-info',text[s.state]);
  const d=s.checkedAt?new Date(s.checkedAt).toLocaleString('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}):'';write('.release-date',d?'Последняя проверка: '+d:'Проверить вручную');
  const toggle=cfg.querySelector('[data-release="auto"]');toggle.setAttribute('aria-checked',String(s.auto));toggle.querySelector('.switch').classList.toggle('on',s.auto);toggle.disabled=s.state==='unconfigured';cfg.querySelector('[data-release="check"]').disabled=s.state==='unconfigured'||s.state==='checking';cfg.querySelector('.release-open').hidden=!has;
 }
 document.addEventListener('click',e=>{const t=e.target.closest('button[data-release]');if(!t||t.disabled||!api)return;const s=read();try{switch(t.dataset.release){
  case 'open':if(s.state==='available'&&s.latest)api.openRelease();break;
  case 'dismiss':if(s.state==='available'&&s.latest){dismissed=s.latest;until=Date.now()+snoozeMs;try{localStorage.setItem(key,JSON.stringify({version:dismissed,until}))}catch(e){}draw();const back=document.querySelector('#content .hero');if(back&&!back.disabled)try{back.focus({preventScroll:true})}catch(e){}}break;
  case 'auto':if(s.state!=='unconfigured')api.autoRelease(!s.auto);break;
  case 'check':if(s.state!=='unconfigured'&&s.state!=='checking')api.checkRelease();break;
 }}catch(e){}draw();
 });
 window.emberReleaseChanged=draw;
 document.addEventListener('visibilitychange',()=>{if(!document.hidden)draw()});
})();
