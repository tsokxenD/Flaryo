// All requests, package inspection and system installation are native; this view contains no client-controlled download URLs.
'use strict';
(() => {
 const $=s=>document.getElementById(s), api=window.Ember, key='emberlane.public.release.dismissed.v1';
 const allowed=new Set(['idle','checking','current','available','offline','unconfigured','notPublished','deferred']);
 const updateStates=new Set(['idle','downloading','verifying','ready','installer','permission','error','cancelled']);
 const version=x=>typeof x==='string'&&/^(?:0|[1-9][0-9]{0,8})\.(?:0|[1-9][0-9]{0,8})\.(?:0|[1-9][0-9]{0,8})[a-z]?$/.test(x)?x:'';
 let dismissed='',until=0,wake=0;const day=86400000;
 try {const d=JSON.parse(localStorage.getItem(key)||'null');if(d&&version(d.version)&&Number.isFinite(d.until)){dismissed=d.version;until=d.until}}catch(e){}
 const fallback={state:'unconfigured',version:'',latest:'',auto:false,checkedAt:0,update:'idle',n:0,total:0,hint:''};
 function read(){try {
  let raw=api.releaseStatus(),v=typeof raw==='string'?JSON.parse(raw):raw;if(!v||!allowed.has(v.state))return fallback;
  const total=Number.isFinite(v.updateTotal)&&v.updateTotal>0?Math.min(v.updateTotal,524288000):0;
  const n=Number.isFinite(v.updateBytes)&&v.updateBytes>=0?Math.min(v.updateBytes,total):0;
  return {state:v.state,version:version(v.version),latest:version(v.latest),auto:v.auto===true&&v.state!=='unconfigured',checkedAt:typeof v.checkedAt==='number'&&v.checkedAt>0&&v.checkedAt<=Date.now()+60000?v.checkedAt:0,
   update:updateStates.has(v.updateState)?v.updateState:'idle',n,total,hint:typeof v.updateHint==='string'?v.updateHint.slice(0,200):''}
 }catch(e){return fallback}}
 const busy=s=>['downloading','verifying','installer','permission'].includes(s.update);
 const work=s=>s.update==='downloading'||s.update==='verifying';
 const size=n=>(n/1048576).toFixed(1).replace('.',',')+' МБ';
 const amount=s=>s.total?Math.min(100,Math.floor(s.n*100/s.total)):0;
 function progressLabel(s){
  if(s.update==='downloading')return 'Загрузка · '+amount(s)+'%'+(s.total?' · '+size(s.n)+' из '+size(s.total):'');
  if(s.update==='verifying')return 'Проверяем APK, SHA-256 и подпись…';
  return s.hint||({ready:'APK проверен. Можно установить.',installer:'Подтвердите обновление в Android.',permission:'Разрешите установку этого APK в Android.',error:'Обновление не удалось. Попробуйте снова.',cancelled:'Загрузка отменена.'}[s.update]||'');
 }
 function action(a,text,cls=''){return '<button type="button" class="'+cls+'" data-release="'+a+'">'+text+'</button>'}
 const controls=()=>'<div class="release-progress" hidden><progress max="100" value="0" aria-label="Загрузка обновления"></progress><p class="release-detail" role="status" aria-live="polite"></p></div><div class="release-actions">'+action('open','Скачать и установить','release-main')+action('cancel','Отмена','release-later')+action('dismiss','Позже','release-later')+'</div>';
 function mount(node,html){if(!node.firstElementChild)node.innerHTML=html}
 function updateControls(root,s){
  const progress=root.querySelector('.release-progress'),p=progress.querySelector('progress'),desc=progress.querySelector('.release-detail');
  progress.hidden=s.update==='idle';p.hidden=s.update!=='downloading'&&s.update!=='verifying';if(s.update==='verifying')p.removeAttribute('value');else p.value=amount(s);
  const msg=progressLabel(s);if(desc.textContent!==msg)desc.textContent=msg;
  const main=root.querySelector('[data-release=open]'),cancel=root.querySelector('[data-release=cancel]'),later=root.querySelector('[data-release=dismiss]');
  main.disabled=busy(s);main.textContent=s.update==='ready'?'Установить':s.update==='error'?'Повторить':s.update==='downloading'?'Скачиваем…':s.update==='verifying'?'Проверяем…':s.update==='installer'?'Открыт установщик':s.update==='permission'?'Разрешение Android':'Скачать и установить';
  cancel.hidden=!work(s);later.hidden=busy(s);
 }
 function draw(){
  if(wake){clearTimeout(wake);wake=0}const banner=$('release-banner'),cfg=$('release-settings');if(!banner&&!cfg)return;const s=read(),has=s.state==='available'&&!!s.latest;
  if(banner){
   const left=until-Date.now(),snoozed=s.latest===dismissed&&left>0&&left<=day+60000,show=has&&(!snoozed||busy(s));if(has&&snoozed&&!busy(s)&&!document.hidden)wake=setTimeout(draw,Math.min(day,left)+50);
   banner.hidden=!show;
   if(show){mount(banner,'<div class="release-lead"><span class="release-mark">'+ic('release',19)+'</span><div><b class="release-head"></b><small>Новая версия приложения</small></div></div>'+controls());
    banner.querySelector('.release-head').textContent='Flaryo '+s.latest;updateControls(banner,s)}
  }
  if(!cfg)return;
  mount(cfg,'<h3>Обновления</h3><div class="release-sheet"><div class="release-meta"><b class="release-version"></b><p class="release-info" role="status" aria-live="polite"></p></div><button type="button" class="s-row" data-release="check">'+ic('retry',21)+'<span class="stack"><b>Проверить обновления</b><small class="release-date"></small></span>'+ic('chev',18)+'</button><button type="button" class="s-row" data-release="auto" role="switch">'+ic('clock',21)+'<span class="stack"><b>Проверять при открытии</b><small>Не чаще раза в сутки</small></span><span aria-hidden="true" class="switch"></span></button><div class="release-open" hidden>'+controls()+'</div><p class="release-privacy">APK скачивается только после нажатия кнопки. Приложение проверяет SHA-256, подпись, пакет и версию перед открытием установщика Android. Подтверждение установки остаётся за вами. При работающем прокси загрузка идёт через него; при отключённом GitHub видит ваш обычный IP.</p></div>');
  const text={idle:'Можно проверить новую версию.',checking:'Проверяем релиз на GitHub…',available:has?'Доступна версия '+s.latest+'.':'Не удалось прочитать версию релиза.',current:'Установлена актуальная версия.',offline:'Не удалось связаться с GitHub. Попробуйте позже.',unconfigured:'Источник обновлений не настроен.',notPublished:'Android-сборка не найдена.',deferred:'Проверка отложена: дождитесь прокси или отключите его.'};
  const write=(selector,v)=>{const n=cfg.querySelector(selector);if(n.textContent!==v)n.textContent=v};
  write('.release-version',s.version?'Flaryo '+s.version:'Версия приложения');write('.release-info',text[s.state]);
  const d=s.checkedAt?new Date(s.checkedAt).toLocaleString('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}):'';write('.release-date',d?'Последняя проверка: '+d:'Проверить вручную');
  const toggle=cfg.querySelector('[data-release=auto]');toggle.setAttribute('aria-checked',String(s.auto));toggle.querySelector('.switch').classList.toggle('on',s.auto);toggle.disabled=s.state==='unconfigured';cfg.querySelector('[data-release=check]').disabled=s.state==='unconfigured'||s.state==='checking'||busy(s);
  const block=cfg.querySelector('.release-open');block.hidden=!has;if(has)updateControls(block,s);
 }
 document.addEventListener('click',e=>{const t=e.target.closest('button[data-release]');if(!t||t.disabled||!api)return;const s=read();try{switch(t.dataset.release){
  case 'open':if(s.state==='available'&&s.latest&&!busy(s))api.openRelease();break;
  case 'cancel':if(work(s)&&typeof api.cancelReleaseDownload==='function')api.cancelReleaseDownload();break;
  case 'dismiss':if(s.state==='available'&&s.latest&&!busy(s)){dismissed=s.latest;until=Date.now()+day;try{localStorage.setItem(key,JSON.stringify({version:dismissed,until}))}catch(e){}draw();const back=document.querySelector('#content .hero');if(back&&!back.disabled)try{back.focus({preventScroll:true})}catch(e){}}break;
  case 'auto':if(s.state!=='unconfigured')api.autoRelease(!s.auto);break;
  case 'check':if(s.state!=='unconfigured'&&s.state!=='checking'&&!busy(s))api.checkRelease();break;
 }}catch(e){}draw();
 });
 window.emberReleaseChanged=draw;document.addEventListener('visibilitychange',()=>{if(!document.hidden)draw()});
})();
