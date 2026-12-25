'use strict';
(() => {
const $=id=>document.getElementById(id), main=$('content'), header=$('chrome');
const esc=v=>String(v==null?'':v).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const api=window.Ember;
const json=(v,f)=>{try{return typeof v==='string'?JSON.parse(v):v==null?f:v}catch(e){return f}};
function get(method,f){try{return json(api[method](),f)}catch(e){return f}}
const defs={mode:'black',apps:[],region:'auto',theme:'system',reduced:false,retry:true,intro:false};
let raw=get('config',{});
const countries={auto:'Автоматически',de:'Германия',nl:'Нидерланды',fi:'Финляндия',ca:'Канада'};
const exitNames=Object.assign({fr:'Франция',us:'США',gb:'Великобритания',ch:'Швейцария',se:'Швеция',pl:'Польша',jp:'Япония'},countries);
function normalizeRegion(c){if(!Object.prototype.hasOwnProperty.call(countries,c.region))c.region='auto';return c}
// One-time, local-only upgrade from RC10. Never pass profile, URL or transport data to Android.
if(api&&raw&&Object.keys(raw).length===0)try{
 const legacy=json(localStorage.getItem('emberlane.settings.v1'),null);
 if(legacy&&legacy.version===1){const oldRegion=json(localStorage.getItem('emberlane.release.v1'),{})||{},key=String(oldRegion.region||'auto').toLowerCase();
 const migrated=Object.assign({},defs,{apps:[...new Set((Array.isArray(legacy.directApps)?legacy.directApps:[]).filter(id=>typeof id==='string'&&id.length<200&&/^[A-Z_a-z][A-Za-z0-9_]*(?:\.[A-Z_a-z][A-Za-z0-9_]*)+$/.test(id)))].slice(0,1024),theme:['light','dark'].includes(legacy.theme)?legacy.theme:'system',reduced:legacy.reduced===true,region:Object.prototype.hasOwnProperty.call(countries,key)?key:'auto'});
 if(json(api.saveConfig(JSON.stringify(migrated)),{}).ok===true)raw=get('config',migrated);
 }
}catch(e){}
let cfg=Object.assign({},defs,raw||{});
if(!Object.prototype.hasOwnProperty.call(countries,cfg.region))cfg.region='auto';if(!Array.isArray(cfg.apps))cfg.apps=[];
const cat=[
 {id:'local',name:'Российские сервисы',icon:'map',ids:['ru.oneme.app','com.vkontakte.android','ru.ok.android','ru.yandex.searchplugin','ru.yandex.mail','ru.yandex.metro','ru.yandex.yandexmaps','ru.yandex.taxi','ru.yandex.music','ru.yandex.disk','ru.dublgis.dgismobile','ru.ozon.app.android','com.wildberries.ru','ru.mail.mailapp','ru.rutube.app']},
 {id:'social',name:'Соцсети и мессенджеры',icon:'chat',ids:['org.telegram.messenger','org.telegram.messenger.web','org.telegram.messenger.beta','org.thunderdog.challegram','org.thoughtcrime.securesms','com.whatsapp','com.whatsapp.w4b','com.discord','com.instagram.android','com.twitter.android','com.viber.voip']},
 {id:'ai',name:'ИИ-сервисы',icon:'ai',ids:['com.openai.chatgpt','com.anthropic.claude','ai.perplexity.app.android','com.google.android.apps.bard','com.deepseek.chat','com.microsoft.copilot','com.alibaba.qwen']},
];
const stDefault={state:'unknown',message:'',progress:null,latencyMs:null,actualRegion:'',measuredAt:null,regionState:'idle'};
let st=Object.assign({},stDefault,get('status',{})),view=cfg.intro?'home':'wizard',wizard=0,from='home',fromApps='routes',draft=null,catalog=null,loading=false,badApps=false,expanded=new Set(),query='',only=false,limit=45,saveErr='',hold=0,timer,toastTimer,icons=new Map(),iconEpoch=0,regionOrigin='home',shownMeasure=0;
const media=window.matchMedia('(prefers-color-scheme:dark)');
const shell=$('shell'),viewport=$('viewport'),dock=$('dock'),reducedQuery=window.matchMedia('(prefers-reduced-motion:reduce)');
let osReduced=false;
function readSystemMotion(){try{osReduced=!!api&&typeof api.systemReduced==='function'&&api.systemReduced()===true}catch(e){osReduced=false}}
const reduced=()=>cfg.reduced===true||osReduced||reducedQuery.matches;
const navMoves=new Set(),transients=new Set();let ghost=null,ghostStyle='',priorStep=wizard,routeDest=null;
function endMotion(){for(const a of navMoves)try{a.cancel()}catch(e){}navMoves.clear();if(ghost){ghost.remove();ghost=null}}
function clearMotion(){endMotion();for(const el of transients)el.remove();transients.clear()}
const stopIfReduced=()=>{document.documentElement.dataset.reduced=String(reduced());if(reduced())clearMotion()};if(reducedQuery.addEventListener)reducedQuery.addEventListener('change',stopIfReduced);else reducedQuery.addListener(stopIfReduced);
const easing='cubic-bezier(.22,.72,.18,1)';
function animate(el,frames,ms=265,track=false,done=null){if(!el||reduced()||typeof el.animate!=='function'){if(done)done();return null}
 let anim;try{anim=el.animate(frames,{duration:ms,easing,fill:'none'});}catch(err){if(done)done();return null}if(track)navMoves.add(anim);anim.onfinish=()=>{navMoves.delete(anim);if(done)done()};anim.oncancel=()=>navMoves.delete(anim);return anim}
function snapshot(){endMotion();if(reduced()||typeof viewport.animate!=='function'||!viewport.attachShadow||!viewport.firstChild)return null;
 const box=viewport.getBoundingClientRect(),host=document.createElement('div');host.className='page-ghost';host.setAttribute('aria-hidden','true');host.inert=true;host.style.cssText='position:fixed;pointer-events:none;overflow:hidden;z-index:2;left:'+box.left+'px;top:'+box.top+'px;width:'+box.width+'px;height:'+box.height+'px;';
 const css=getComputedStyle(document.documentElement);for(const key of ['--bg','--fg','--sub','--line','--card','--soft','--accent','--wash','--ring','--shadow','--cta','--ctaText','--off'])host.style.setProperty(key,css.getPropertyValue(key));host.style.color=css.getPropertyValue('--fg');host.style.backgroundColor=css.getPropertyValue('--bg');
 const sh=host.attachShadow({mode:'closed'});if(!ghostStyle){try{for(const sheet of document.styleSheets)for(const r of sheet.cssRules){if(r.type!==5)ghostStyle+=r.cssText+'\n'}}catch(e){return null}}
 const sheet=document.createElement('style');sheet.textContent=ghostStyle+'\n#viewport{height:100%;background:var(--bg)}*,*::before,*::after{transition:none!important;animation:none!important}';sh.appendChild(sheet);
 const clone=viewport.cloneNode(true);sh.appendChild(clone);document.body.appendChild(host);const sc=clone.querySelector('#content');if(sc)sc.scrollTop=main.scrollTop;ghost=host;return host}
function sceneMove(old,to,layer,previousStep){if(!layer||reduced())return;
 const width=viewport.clientWidth,h=viewport.clientHeight,k=Math.min(130,Math.round(width*.28)),y=Math.min(154,Math.round(h*.19)),tab=(old==='routes'&&to==='regions'||old==='regions'&&to==='routes'),back=to==='home'||old==='apps'&&to==='routes'||old==='discard'||old==='wizard'&&to==='wizard'&&wizard<previousStep;
 let enter,exit;const pt=(x,y,scale,opacity)=>({transform:'translate3d('+x+'px,'+y+'px,0) scale('+scale+')',opacity});
 if(!tab&&to==='regions'){enter=[pt(0,y,.976,.2),pt(0,0,1,1)];exit=[pt(0,0,1,1),pt(0,-20,.972,.26)]}
 else if(!tab&&old==='regions'){enter=[pt(0,-18,.978,.39),pt(0,0,1,1)];exit=[pt(0,0,1,1),pt(0,y,.985,0)]}
 else{const dir=tab?(to==='routes'?1:-1):(back?-1:1);enter=[pt(dir*k,0,.992,.16),pt(0,0,1,1)];exit=[pt(0,0,1,1),pt(-dir*(back?k:Math.round(k*.56)),0,.988,0)]}
 // Incoming content and header stay attached even if native polling refreshes their children.
 animate(viewport,enter,tab?345:390,true);animate(layer,exit,tab?265:285,true,()=>{if(ghost===layer)ghost=null;layer.remove()});}
function ripple(){if(reduced())return;const h=main.querySelector('.hero');if(!h)return;const b=h.getBoundingClientRect(),el=document.createElement('i');el.className='tapwave';el.dataset.tone=dialTone(h.dataset.state);el.setAttribute('aria-hidden','true');el.style.left=b.left+'px';el.style.top=b.top+'px';el.style.width=b.width+'px';el.style.height=b.height+'px';document.body.appendChild(el);transients.add(el);animate(el,[{transform:'scale(.62)',opacity:.86},{transform:'scale(1.07)',opacity:0}],480,false,()=>{el.remove();transients.delete(el)});animate(h,[{transform:'scale(.93)'},{transform:'scale(1.026)',offset:.6},{transform:'scale(1)'}],300)}
function renderDock(){const show=['home','regions','routes'].includes(view);dock.hidden=!show;if(!show)return;dock.dataset.active=view;
 for(const key of ['home','regions','routes']){const b=dock.querySelector('[data-act="'+key+'"]'),isReg=key==='regions',title={home:'Главная',regions:'Регионы',routes:'Маршруты'}[key],ico={home:'home',regions:'pin',routes:'route'}[key];const html=ic(ico,20)+'<span class="tablabel">'+title+'</span>'+(isReg?'<small class="place">'+(cfg.region!=='auto'?flag(cfg.region):'')+esc(countries[cfg.region]||countries.auto)+'</small>':'');
 if(b._label!==html){b.innerHTML=html;b._label=html}b.setAttribute('aria-current',view===key?'page':'false');b.setAttribute('aria-label',isReg?'Регионы: '+(countries[cfg.region]||countries.auto):title)}}
function theme(){readSystemMotion();let sys=media.matches;if(api&&cfg.theme==='system'&&typeof api.systemDark==='function'){try{sys=api.systemDark()===true}catch(err){}}const theme=cfg.theme==='dark'||(cfg.theme!=='light'&&sys)?'dark':'light';const prev=document.documentElement.dataset.theme,changed=prev!==theme,layer=prev&&changed&&!reduced()&&!document.hidden?snapshot():null;document.documentElement.dataset.theme=theme;if(layer)animate(layer,[{opacity:1},{opacity:0}],285,true,()=>{if(ghost===layer)ghost=null;layer.remove()});stopIfReduced();if(changed)try{api.theme(theme)}catch(e){}}
window.emberThemeChanged=theme;
if(media.addEventListener)media.addEventListener('change',theme);else media.addListener(theme);
const button=(label,act,primary=false,disabled=false)=>'<button type="button" class="action '+(primary?'primary':'secondary')+'" data-act="'+act+'"'+(disabled?' disabled':'')+'>'+esc(label)+'</button>';
const radio=b=>'<i class="radio '+(b?'on':'')+'" aria-hidden="true"></i>';
const chk=(b,mix=false)=>'<span aria-hidden="true" class="check '+(b?'on':mix?'mix':'')+'">'+(b?ic('tick',14):'')+'</span>';
const tog=b=>'<span class="switch '+(b?'on':'')+'" aria-hidden="true"></span>';
const stack=(a,b='')=>'<span class="stack"><b>'+esc(a)+'</b>'+(b?'<small>'+esc(b)+'</small>':'')+'</span>';
const row=(key,title,sub,act,end=ic('chev',18),attrs='')=>'<button class="s-row rowbtn" data-act="'+act+'" '+attrs+'>'+ic(key,21)+stack(title,sub)+end+'</button>';
const flags={
 de:[5,3,'<path fill="#161616" d="M0 0h5v1H0z"/><path fill="#dd0000" d="M0 1h5v1H0z"/><path fill="#ffce00" d="M0 2h5v1H0z"/>'],
 nl:[3,2,'<path fill="#ae1c28" d="M0 0h3v2H0z"/><path fill="#fff" d="M0 .6667h3v.6667H0z"/><path fill="#21468b" d="M0 1.3333h3V2H0z"/>'],
 fi:[18,11,'<path fill="#fff" d="M0 0h18v11H0z"/><path fill="#002f6c" d="M5 0h3v4h10v3H8v4H5V7H0V4h5z"/>'],
 ca:[60,30,'<path fill="#fff" d="M0 0h60v30H0z"/><path fill="#d80621" d="M0 0h15v30H0zM45 0h15v30H45zM30 3.25l2.04 4.04 1.84-1.02-.66 6.35 2.85-3.21.81 1.78 3.45-.78-.97 3.56 1.7.79-5.83 5.05 1 2.04-5.7-.63.29 5.4h-1.64l.29-5.4-5.7.63 1-2.04-5.83-5.05 1.7-.79-.97-3.56 3.45.78.81-1.78 2.85 3.21-.66-6.35 1.84 1.02z"/>']
};
const flag=k=>'<span class="flag" aria-hidden="true">'+(flags[k]?'<svg class="countryflag" width="24" height="'+(Math.round(24*flags[k][1]/flags[k][0]))+'" viewBox="0 0 '+flags[k][0]+' '+flags[k][1]+'" preserveAspectRatio="none">'+flags[k][2]+'</svg>' :ic('pin',18))+'</span>';
const info=(t)=>'<p class="hint">'+esc(t)+'</p>';
const badge=(state)=>({off:'Выключено',permission:'Нужно разрешение',connecting:'Подключение…',up:'Подключено',blocked:'Трафик приостановлен',failed:'Не подключено',stopping:'Отключение…',unknown:'Нет связи с приложением'}[state]||'Нет связи с приложением');
const action=(state)=>({off:'Подключиться',permission:'Отменить',connecting:'Отменить',up:'Отключить',blocked:'Отключить',failed:'Повторить',stopping:'Отключение',unknown:'Недоступно'}[state]||'Недоступно');
const locked=()=>!['off','failed'].includes(st.state),regionLocked=()=>!['off','failed','up'].includes(st.state);
const validApps=a=>Array.isArray(a)?Array.from(new Set(a.filter(x=>typeof x==='string'&&x.length<=255))):[];
function toast(t){clearTimeout(toastTimer);$('notice').textContent=t;toastTimer=setTimeout(()=>{$('notice').textContent=''},3400)}
function cleanMsg(msg,fallback){if(typeof msg!=='string'||!msg.trim()||msg.length>220||/WebTunnel|\btor\b|\.onion|https?:|\d+\.\d+\.\d+\.\d+|\[[a-f0-9:]+\]|bridge|SOCKS|stacktrace|Exception/i.test(msg))return fallback;return msg;}
function save(patch){if(!api){saveErr='Служба приложения недоступна.';return false}let next=Object.assign({},cfg,patch),out;try{out=json(api.saveConfig(JSON.stringify(next)),{})}catch(e){out={}}if(!out||out.ok!==true){saveErr=cleanMsg(out&&out.error,'Не удалось сохранить. Попробуйте ещё раз.');toast(saveErr);return false}cfg=normalizeRegion(Object.assign({},next,get('config',next)));saveErr='';theme();return true;}
function navigate(v){const old=view,wasStep=priorStep,layer=snapshot();if(old==='regions'&&v!=='regions'){endChecks();dismissConfirm(false)}view=v;saveErr='';main.scrollTop=0;render(true);sceneMove(old,v,layer,wasStep);priorStep=wizard}
function beginDraft(){draft={mode:cfg.mode==='white'?'white':'black',ids:new Set(validApps(cfg.apps))};expanded.clear();query='';only=false;limit=45;saveErr=''}
function ensureCatalog(reload=false){if(loading||(!reload&&catalog!==null))return;loading=true;badApps=false;const startAt=Date.now();function load(){
 if(!(view==='routes'||view==='apps'||(view==='wizard'&&wizard>=2))){loading=false;return}
 if(document.hidden){loading=false;return}
 let ready=true;try{if(api&&typeof api.appsReady==='function')ready=api.appsReady()===true}catch(e){}
 if(!ready&&Date.now()-startAt<18000){setTimeout(load,180);return}
 const a=ready?get('apps',null):null;badApps=!Array.isArray(a);const unique=new Map();if(Array.isArray(a))for(const e of a){if(e&&typeof e.id==='string'&&e.id.length<=255&&typeof e.label==='string'&&!unique.has(e.id))unique.set(e.id,{id:e.id,label:e.label||e.id,system:e.system===true,shared:e.shared===true})}catalog=Array.from(unique.values()).sort((a,b)=>a.label.localeCompare(b.label,'ru'));loading=false;if(view==='routes'||view==='apps'||view==='wizard')render();}
 requestAnimationFrame(()=>setTimeout(load,10))}
function actualCount(draftObj){if(!draftObj)return 0;if(!catalog)return 0;return catalog.reduce((n,a)=>n+Number(draftObj.ids.has(a.id)),0)}
function readOnly(){return view!=='wizard'&&locked()}
function routeHint(mode){return mode==='white'?'Только отмеченные приложения идут через прокси. Остальные идут напрямую.':'Отмеченные приложения идут напрямую. Остальные идут через прокси.'}
const pickMode=(mode,full)=>full?['black','white'].map(k=>'<button class="pick '+(mode===k?'sel':'')+'" data-mode="'+k+'" aria-pressed="'+(mode===k)+'">'+stack(k==='white'?'Белый список':'Чёрный список',k==='white'?'Только выбранные через прокси':'Все, кроме выбранных, через прокси')+radio(mode===k)+'</button>').join(''):'<div class="segment" role="group" aria-label="Режим маршрутизации">'+['black','white'].map(k=>'<button data-mode="'+k+'" class="'+(k===mode?'selected':'')+'" aria-pressed="'+(k===mode)+'" '+(readOnly()?'disabled':'')+'>'+(k==='white'?'Белый список':'Чёрный список')+'</button>').join('')+'</div>';
function appRow(a){let id=esc(a.id),b=draft.ids.has(a.id);return '<button class="app-row" type="button" data-pkg="'+id+'" aria-pressed="'+b+'" '+(readOnly()?'disabled':'')+'><span class="iconbox nativeicon" data-img="'+id+'">'+ic('apps',17)+'</span>'+stack(a.label,a.shared?'Android применит этот маршрут и к связанным приложениям.':'')+chk(b)+'</button>'}
function hydrateIcons(){const epoch=++iconEpoch;let nodes=Array.from(main.querySelectorAll('[data-img]'));if(!nodes.length||!api)return;
 function next(){if(epoch!==iconEpoch||document.hidden)return;let count=0;const bound=main.getBoundingClientRect(),bottom=bound.bottom+95;
 for(const e of nodes){if(!e.dataset.img)continue;const r=e.getBoundingClientRect();if(r.top>bottom||r.bottom<bound.top-95)continue;const id=e.dataset.img;delete e.dataset.img;let url=icons.get(id);if(url===undefined){try{url=String(api.icon(id)||'')}catch(err){url=''}if(!/^data:image\/png;base64,[a-z\d+/=\r\n]+$/i.test(url)||url.length>200000)url='';if(icons.size>=128)icons.delete(icons.keys().next().value);icons.set(id,url)}if(url){const img=new Image();img.alt='';img.onload=()=>{if(e.isConnected&&img.naturalWidth>0){e.textContent='';e.appendChild(img)}};img.onerror=()=>{icons.set(id,'')};img.src=url}if(++count>=3)break}
 if(count>=3)requestAnimationFrame(next);
 }requestAnimationFrame(next)}
let scrollFrame=0;main.addEventListener('scroll',()=>{if(!scrollFrame)scrollFrame=requestAnimationFrame(()=>{scrollFrame=0;hydrateIcons()})},{passive:true});
function cats(){if(!catalog)return '<p class="empty" role="status">Загружаем приложения…</p>';if(badApps)return row('retry','Список недоступен','Обновить список приложений','reload');return cat.map(g=>{const members=catalog.filter(a=>g.ids.includes(a.id)),n=members.filter(a=>draft.ids.has(a.id)).length,all=!!members.length&&n===members.length,open=expanded.has(g.id);
 const preview=members.slice(0,3).map(a=>a.label).join(', ')+(members.length>3?' и ещё '+(members.length-3):'');
 return '<div class="group"><div class="grouphead" aria-expanded="'+open+'"><button class="s-row" data-group="'+g.id+'" aria-expanded="'+open+'">'+ic(g.icon,22)+stack(g.name,preview||'Нет установленных приложений')+'<span class="arr">'+ic('down',16)+'</span></button><button class="toggleall" data-preset="'+g.id+'" aria-label="'+esc((all?'Снять выбор: ':'Выбрать набор: ')+g.name)+'" aria-pressed="'+(all?'true':n?'mixed':'false')+'" '+(!members.length||readOnly()?'disabled':'')+'>'+chk(all,n>0)+'</button></div>'+(open?'<div class="members">'+(members.length?members.map(appRow).join(''):'<p class="empty">В этом наборе на устройстве ничего не найдено.</p>')+'</div>':'')+'</div>'
 }).join('')}
function lista(){if(!catalog)return info('Загружаем приложения…');if(badApps)return row('retry','Не удалось получить список','Нажмите, чтобы повторить','reload');const q=query.trim().toLocaleLowerCase('ru');const a=catalog.filter(x=>(!only||draft.ids.has(x.id))&&(!q||x.label.toLocaleLowerCase('ru').includes(q)||x.id.toLowerCase().includes(q)));
 return (a.length?a.slice(0,limit).map(appRow).join(''):info(query?'Ничего не найдено. Проверьте название.':only?'Пока ничего не выбрано.':'Android не вернул приложения для выбора.'))+(a.length>limit?button('Показать ещё '+Math.min(45,a.length-limit),'more'):'')}
function listSection(){return '<div class="split"><h3>Приложения</h3><button type="button" class="mini" data-act="filter" aria-pressed="'+only+'">'+(only?'Все приложения':'Выбранные · '+actualCount(draft))+'</button></div><label class="find">'+ic('search',18)+'<input id="search" type="search" autocomplete="off" aria-label="Найти приложение" placeholder="Найти приложение" value="'+esc(query)+'"></label><div id="app-list">'+lista()+'</div>'}
function validate(){return draft.mode!=='white'||actualCount(draft)>0}
function persistRoutes(intro){if(locked()){toast('Сначала отключите прокси, чтобы изменить маршруты.');return false}if(!validate()){toast('Для белого списка выберите хотя бы одно установленное приложение.');return false}if(loading||badApps){toast('Дождитесь списка приложений или обновите его.');return false}const ids=catalog?catalog.map(a=>a.id).filter(id=>draft.ids.has(id)):validApps(cfg.apps);return save({mode:draft.mode,apps:ids,intro:!!(cfg.intro||intro)})}
function headerFor(title,brand){if(brand){header.innerHTML='<div class="brand"><span class="emblem"><img src="assets/flame.svg" alt=""></span><span>Flaryo</span></div>'+(view==='home'?'<button class="iconbtn" data-act="settings" aria-label="Настройки">'+ic('gear',23)+'</button>':'')}else header.innerHTML='<div class="headleft"><button class="iconbtn" data-act="back" aria-label="Назад">'+ic('back',22)+'</button><h1>'+esc(title)+'</h1></div>'}
// Production Windows dial geometry (including the four traces, side terminals and sweep).
const windowsDialArt=`<svg class="graduation" viewBox="0 0 280 280" fill="none" aria-hidden="true">
  <circle cx="140" cy="140" r="114" class="dial-scale"/>
  <path class="dial-major" d="M140 18v9m0 226v9M18 140h9m226 0h9"/>
  <path class="dial-back" d="M18 105h16l9-17C62 54 95 30 135 28 M262 105h-16l-9-17C218 54 185 30 145 28 M18 175h16l9 17c19 34 52 58 92 60 M262 175h-16l-9 17c-19 34-52 58-92 60"/>
  <path class="dial-trace upper-left" pathLength="100" d="M18 105h16l9-17C62 54 95 30 135 28"/>
  <path class="dial-trace upper-right" pathLength="100" d="M262 105h-16l-9-17C218 54 185 30 145 28"/>
  <path class="dial-trace lower-left" pathLength="100" d="M18 175h16l9 17c19 34 52 58 92 60"/>
  <path class="dial-trace lower-right" pathLength="100" d="M262 175h-16l-9 17c-19 34-52 58-92 60"/>
  <g class="dial-left"><circle cx="16" cy="105" r="3"/><circle cx="16" cy="175" r="3"/><path d="M8 129h14m-14 22h14"/></g>
  <g class="dial-right"><circle cx="264" cy="105" r="3"/><circle cx="264" cy="175" r="3"/><path d="M258 129h14m-14 22h14"/></g>
  <g class="dial-seal"><path d="M132 140h16m-8-8v16"/><circle cx="140" cy="140" r="135"/></g>
</svg>
<div class="dial-runner" aria-hidden="true"><svg viewBox="0 0 280 280" fill="none"><path d="M140 26c29 0 55 10 75 27"/><circle cx="140" cy="26" r="3"/></svg></div>`;
const dialTone=s=>s==='up'?'ready':['permission','connecting','stopping'].includes(s)?'busy':['failed','blocked'].includes(s)?'error':'off';
const powerMark=s=>s==='failed'?ic('retry',38):'<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2.8v8.8M7.2 5.4a8.2 8.2 0 1 0 9.6 0"/></svg>';
function home(){let label=action(st.state),s=st.state,extra='';
 if(s==='permission')extra='Подтвердите запрос Android.';if(s==='connecting'&&Number.isFinite(st.progress)&&st.progress>0&&st.progress<100)extra=Math.floor(st.progress)+'%';if(s==='blocked'||s==='failed')extra=cleanMsg(st.message,s==='blocked'?'До восстановления соединения трафик не передаётся.':'Не удалось установить соединение.');if(s==='unknown')extra='Перезапустите приложение.';
 return '<section class="home"><aside id="release-banner" class="release-banner" aria-label="Новая версия Flaryo" hidden></aside><div class="motor"><div class="win-dial" data-tone="'+dialTone(s)+'">'+windowsDialArt+'<button class="hero" data-act="power" data-state="'+esc(s)+'" aria-label="'+label+'" '+(['unknown','stopping'].includes(s)?'disabled':'')+'>'+'<span class="powerglyph">'+powerMark(s)+'</span><svg class="realArc" viewBox="0 0 100 100" aria-hidden="true"><circle cx="50" cy="50" r="47" pathLength="100"/></svg><b>'+label+'</b></button></div><h1 id="headline">'+badge(s)+'</h1><p class="statusmsg">'+esc(extra)+'</p><dl class="home-stats" hidden><div><dt>Время подключения</dt><dd id="home-uptime">Нет данных</dd></div><div><dt>Отклик HTTPS</dt><dd id="home-latency">Нет замера</dd></div></dl></div></section>'
}
function wizardPage(){if(!draft)beginDraft();const dots='<div class="step"><span class="dots" aria-hidden="true">'+[0,1,2,3].map(i=>'<i class="'+(wizard===i?'on':'')+'"></i>').join('')+'</span><small>Шаг '+(wizard+1)+' из 4</small></div>';let body='';
 if(!wizard)body='<div class="crest">'+ic('route',29)+'</div><h1>Настроим Flaryo?</h1><p class="lead">Выберите, какие приложения будут использовать прокси. Маршруты можно изменить позднее.</p><div class="note">'+ic('lock',18)+'<span>При первом подключении Android попросит разрешение на VPN.</span></div>'+button('Настроить','next',true)+button('Позже','skip');
 if(wizard===1)body='<h1>Выберите режим</h1><p class="lead">Что делать с отмеченными приложениями?</p>'+pickMode(draft.mode,true)+button('Дальше','next',true);
 if(wizard===2)body='<h1>'+(draft.mode==='white'?'Что пойдёт через прокси?':'Что пойдёт напрямую?')+'</h1><p class="lead">Раскройте набор, чтобы увидеть, какие приложения в него входят.</p>'+cats()+'<div class="actions">'+button('Проверить приложения','next',true)+'</div>';
 if(wizard===3)body='<h1>Проверьте список</h1><p class="lead">'+routeHint(draft.mode)+'</p>'+listSection()+'<p class="hint">'+(validate()?'Сохранение не включает прокси.':'Выберите хотя бы одно установленное приложение.')+'</p>'+button('Сохранить','savewizard',true,!validate()||loading||badApps);
 return '<section class="wizardwrap"><div class="panel wizard">'+dots+body+(wizard?button('Назад','back'):'')+(saveErr?'<p role="alert" class="err">'+esc(saveErr)+'</p>':'')+'</div></section>'}
function routes(){if(!draft)beginDraft();return '<section class="routes">'+pickMode(draft.mode,false)+'<p class="lead">'+routeHint(draft.mode)+'</p>'+(readOnly()?'<p class="emptybox">Чтобы изменить маршруты, сначала отключите прокси.</p>':'')+'<h3>Наборы приложений</h3>'+cats()+row('apps','Все приложения','Отмечено: '+actualCount(draft),'allapps')+'<div class="actions">'+(!validate()?info('Для белого списка выберите хотя бы одно приложение.'):'')+button('Сохранить','saveroutes',true,readOnly()||loading||badApps||!validate())+'</div></section>'}
function appsPage(){return '<section class="applist"><p class="lead">'+routeHint(draft.mode)+'</p>'+listSection()+'<div class="actions">'+button('К маршрутам','back',true)+'</div></section>'}
function settings(){return '<section><h3>Оформление</h3><div class="segment" role="group" aria-label="Тема">'+[['system','Системная'],['light','Светлая'],['dark','Тёмная']].map(([k,l])=>'<button data-theme="'+k+'" aria-pressed="'+(cfg.theme===k)+'" class="'+(cfg.theme===k?'selected':'')+'">'+l+'</button>').join('')+'</div>'+row('motion','Меньше движения','Без пульсации и переходов','motion',tog(cfg.reduced),'role="switch" aria-checked="'+!!cfg.reduced+'"')+'<h3>Подключение</h3>'+row('retry','Повтор при обрыве','Восстановить соединение автоматически','retry',tog(cfg.retry),'role="switch" aria-checked="'+!!cfg.retry+'"')+'<div id="release-settings"></div></section>'}
function liveSample(){const time=Number(st.measuredAt||0),age=Date.now()-time;return st.state==='up'&&!['queued','applying','failed'].includes(st.regionState)&&st.latencyState!=='unavailable'&&Number.isFinite(st.latencyMs)&&st.latencyMs>0&&time>0&&age>=-5000&&age<120000}
function syncHomeStats(){if(view!=='home')return;const box=main.querySelector('.home-stats');if(!box)return;box.hidden=st.state!=='up';if(box.hidden)return;const elapsed=st.connectedElapsedMs,sec=Number.isFinite(elapsed)&&elapsed>=0?Math.floor(elapsed/1000):null;
 const z=x=>String(x).padStart(2,'0'),uptime=sec===null?'Нет данных':z(Math.floor(sec/3600))+':'+z(Math.floor(sec/60)%60)+':'+z(sec%60),lat=liveSample()?Math.round(st.latencyMs)+' мс':'Нет замера';if($('home-uptime').textContent!==uptime)$('home-uptime').textContent=uptime;if($('home-latency').textContent!==lat)$('home-latency').textContent=lat}
function regionMeta(){const time=Number(st.measuredAt||0);const valid=liveSample();
 const code=String(st.actualRegion||'').toLowerCase(),country=exitNames[code]||(/^[a-z]{2}$/.test(code)?code.toUpperCase():'');const ago=time?new Date(time).toLocaleTimeString('ru',{hour:'2-digit',minute:'2-digit'}):'';
 let desc=st.state!=='up'?'Доступно после подключения.':st.regionState==='applying'||st.regionState==='queued'?'Применяем регион…':st.regionState==='failed'?'Не удалось применить регион.':st.latencyState==='unavailable'?'Проверка не удалась.':valid?'От отправки запроса до ответа · '+ago+(country?' · Выход: '+country:' · Страна выхода не подтверждена'):'Свежего результата пока нет.';
 return '<div class="statbox"><div class="split"><span class="stack"><small>Текущий маршрут · отклик HTTPS</small><b class="metric">'+(valid?Math.round(st.latencyMs)+' мс':'Нет замера')+'</b></span><button class="iconbtn" data-act="measure" aria-label="Обновить замер" '+(st.state==='up'?'':'disabled')+'>'+ic('retry',20)+'</button></div><p class="hint">'+esc(desc)+'</p></div>'}
const countryCodes=['de','nl','fi','ca'];
let checks={running:false,rows:{},message:''},askCheck=false,explained=false,checkHold=0,drawnTimes='';
function supportsChecks(){return !!api&&typeof api.regionChecks==='function'&&typeof api.startRegionChecks==='function'&&typeof api.cancelRegionChecks==='function'}
function readChecks(){const r=(supportsChecks()?get('regionChecks',{}):{})||{};return {running:r.running===true,rows:r.rows&&typeof r.rows==='object'?r.rows:{},message:typeof r.message==='string'?r.message:'',phase:typeof r.phase==='string'?r.phase:r.running?'binding':'idle',progress:Number.isFinite(r.progress)?r.progress:-1,elapsedMs:Number.isFinite(r.elapsedMs)?r.elapsedMs:-1,phaseElapsedMs:Number.isFinite(r.phaseElapsedMs)?r.phaseElapsedMs:-1,current:countryCodes.includes(r.current)?r.current:'',errorCode:typeof r.errorCode==='string'&&/^[A-Za-z][A-Za-z0-9_-]{0,39}$/.test(r.errorCode)?r.errorCode:''}}
function endChecks(){if(supportsChecks())try{if(readChecks().running)api.cancelRegionChecks()}catch(e){}}
function sampleIndicator(k){const s=(checks.rows[k]||{}).state;return checks.running&&s==='measuring'?'<span class="probe-pulse" aria-hidden="true"></span>':''}
function sampleTime(at){const now=Date.now(),age=now-at;if(age< -5000||age>=600000||!Number.isFinite(at)||at<=0)return '';const when=new Date(at),day=new Date().toDateString()===when.toDateString();return (day?'':when.toLocaleDateString('ru',{day:'numeric',month:'short'})+' · ')+when.toLocaleTimeString('ru',{hour:'2-digit',minute:'2-digit'})}
const secs=ms=>Number.isFinite(ms)&&ms>=0?Math.floor(ms/1000)+' с':'';
function sampleText(k){const r=checks.rows[k]||{};if(r.state==='measured'&&Number.isFinite(r.ms)&&r.ms>=0){const at=sampleTime(Number(r.at));return at?Math.round(r.ms)+' мс · '+at:'Нет свежего замера'}const dur=secs(r.elapsedMs),s=r.state;
 if(s==='failed')return cleanMsg(r.reason,'Нет ответа на проверку')+(dur?' · '+dur:'');
 if(s==='measuring')return 'Проверяем соединение'+(dur?' · '+dur:'…');
 if(s==='pending')return checks.phase==='countries'?'Ждёт своей проверки':'После подготовки соединения';
 return s==='cancelled'?'Замер отменён':'Нет замера'}
let confirmLayer=null,confirmTrigger=null;
function showConfirm(){if(confirmLayer)return;askCheck=true;confirmTrigger=document.activeElement;const layer=document.createElement('div');layer.className='confirm-layer';layer.innerHTML='<button class="confirm-scrim" data-act="nochecks" aria-label="Закрыть" tabindex="-1"></button><section class="confirm-panel" role="dialog" aria-modal="true" aria-labelledby="confirm-title" aria-describedby="confirm-info"><i class="handle" aria-hidden="true"></i><span class="iconbox">'+ic('pin',23)+'</span><h2 id="confirm-title">Проверить четыре региона?</h2><p id="confirm-info">Flaryo установит временное соединение для замеров. VPN для приложений останется как есть. Вы можете остановить проверку в любой момент.</p>'+button('Начать проверку','startchecks',true)+button('Не сейчас','nochecks')+'</section>';document.body.appendChild(layer);confirmLayer=layer;shell.inert=true;shell.setAttribute('aria-hidden','true');layer.querySelector('[data-act=startchecks]').focus({preventScroll:true});animate(layer.querySelector('.confirm-scrim'),[{opacity:0},{opacity:1}],240);animate(layer.querySelector('.confirm-panel'),[{transform:'translateY(85px) scale(.987)',opacity:.22},{transform:'translateY(0) scale(1)',opacity:1}],340)}
function dismissConfirm(returnFocus=true){askCheck=false;const layer=confirmLayer;if(!layer)return;confirmLayer=null;shell.inert=false;shell.removeAttribute('aria-hidden');layer.style.pointerEvents='none';layer.inert=true;const close=()=>{layer.remove()};animate(layer.querySelector('.confirm-panel'),[{opacity:1,transform:'translateY(0)'},{opacity:0,transform:'translateY(55px)'}],185,false,close);animate(layer.querySelector('.confirm-scrim'),[{opacity:1},{opacity:0}],175);if(returnFocus&&confirmTrigger&&confirmTrigger.isConnected)try{confirmTrigger.focus({preventScroll:true})}catch(e){}confirmTrigger=null}
function checkActions(){if(!supportsChecks())return '<p class="hint">Проверка регионов недоступна в этой версии службы.</p>';
 let controls='';if(checks.running){controls=button('Остановить проверку','cancelchecks',false)}else{controls=button('Обновить задержку','askchecks',true)}
 return controls+info('Результаты действуют 10 минут. При выходе с экрана проверка остановится.')}
function probeStatusMarkup(){return '<section id="probe-banner" class="probe-banner" hidden><div class="probehead"><i class="probe-busy" aria-hidden="true"></i><strong id="probe-title"></strong><small id="probe-time"></small></div><p id="probe-detail"></p><div id="probe-bar" class="probe-bar" role="progressbar" aria-label="Готовность соединения"><i></i></div><small id="probe-count"></small><small id="probe-code"></small></section>'}
const phaseTitles={binding:'Подготавливаем проверку',files:'Проверяем файлы подключения',transport:'Запускаем транспорт',engine:'Запускаем сетевую службу',control:'Подключаемся к службе',bootstrap:'Устанавливаем соединение',countries:'Проверяем регионы',done:'Проверка завершена',failed:'Проверка не завершилась',cancelled:'Проверка остановлена'};
function updateBanner(){const box=$('probe-banner');if(!box)return;const ph=checks.phase||'idle',rows=countryCodes.map(k=>checks.rows[k]||{}),measured=rows.filter(r=>r.state==='measured'&&sampleTime(Number(r.at))).length,failed=rows.filter(r=>r.state==='failed').length,done=measured+failed;
 const title=ph==='countries'&&checks.current?'Проверяем: '+countries[checks.current]:phaseTitles[ph]||'Подготавливаем проверку';box.hidden=ph==='idle'&&!checks.running;box.dataset.busy=String(!!checks.running);if(box.hidden)return;
 const assign=(el,val)=>{if(el.textContent!==val)el.textContent=val};assign($('probe-title'),title);assign($('probe-time'),secs(checks.elapsedMs));
 let detail='';const bootstrap=ph==='bootstrap'&&checks.progress>=0&&checks.progress<=100,bar=$('probe-bar');bar.hidden=!bootstrap;if(bootstrap){bar.setAttribute('aria-valuenow',String(Math.floor(checks.progress)));bar.firstChild.style.transform='scaleX('+checks.progress/100+')';detail='Подготовка соединения: '+Math.floor(checks.progress)+'%. Это ещё не замер задержки.'}
 else if(ph==='countries')detail='Измеряем отклик через выбранную страну. VPN приложений не переключается.';
 else if(checks.running)detail=({binding:'Открываем отдельную службу. Приложения пока не используют это соединение.',files:'Проверяем локальные ресурсы перед запуском.',transport:'Готовим вход в сеть для измерений.',engine:'Готовим отдельное подключение для измерений.',control:'Ожидаем ответ локальной сетевой службы.',bootstrap:'До проверки стран нужно дождаться готовности сети.'})[ph]||'Подготавливаем отдельное соединение.';
 else if(ph==='failed')detail=cleanMsg(checks.message,'Не удалось установить соединение для замеров. Проверьте доступ в интернет и попробуйте ещё раз.');
 else if(ph==='done')detail=measured?'Замеры завершены. Вы можете выбрать подходящий регион.':cleanMsg(checks.message,'Ни один регион не ответил. Причина указана рядом со страной.');
 else if(ph==='cancelled')detail='Полученные до остановки результаты остаются в списке.';
 assign($('probe-detail'),detail);assign($('probe-count'),ph==='countries'||ph==='done'||done?'Обработано: '+done+' из 4 · С ответом: '+measured:'');assign($('probe-code'),checks.errorCode?'Код: '+checks.errorCode:'')}
const geoSites={ca:[173.72,48.47,161,81],nl:[317.64,59.52,211,46],de:[325.18,61.22,419,95],fi:[343.26,40.38,432,26]};
function geometry(id){const u='assets/world.svg#'+id;return '<use href="'+u+'" xlink:href="'+u+'"/>'}
function atlas(){return '<figure class="geo-card"><svg id="geo-world" viewBox="0 0 620 315" xmlns:xlink="http://www.w3.org/1999/xlink" role="img" aria-label="Карта мира">'+
 '<g class="geosea">'+geometry('sphere')+'</g><g class="geogrid">'+geometry('grid')+'</g><g class="geoland">'+geometry('land')+'</g>'+
 countryCodes.map(k=>'<g class="geotarget" data-map-pick="'+k+'">'+geometry('land-'+k)+'</g>').join('')+
 countryCodes.map(k=>{const [x,y,lx,ly]=geoSites[k];return '<g class="geocall" data-map-caption="'+k+'"><path class="callout-lead" d="M'+x+' '+y+' L'+lx+' '+(ly-4)+'"/><circle class="mapring" cx="'+x+'" cy="'+y+'" r="5.3"/><circle class="mapdot" cx="'+x+'" cy="'+y+'" r="2.2"/><text x="'+lx+'" y="'+ly+'" text-anchor="middle">'+esc(countries[k].toLocaleUpperCase('ru'))+'</text></g>'}).join('')+
 '</svg><figcaption><span id="geo-note">Автовыбор</span><small>Natural Earth</small></figcaption></figure>'}
function syncAtlas(){const el=$('geo-world');if(!el)return;const manual=cfg.region!=='auto',actual=liveSample()?String(st.actualRegion||'').toLowerCase():'',mark=manual?cfg.region:countryCodes.includes(actual)?actual:'',text=manual?'Выбрано вручную: '+countries[mark]:(actual?'Автовыбор · Узел проверки: '+(exitNames[actual]||actual.toUpperCase()):'Автовыбор · Страна не задана');if(el._prior===text)return;el._prior=text;el.setAttribute('aria-label','Карта мира. '+text);for(const n of el.querySelectorAll('[data-map-pick]'))n.classList.toggle('chosen',n.dataset.mapPick===mark);for(const n of el.querySelectorAll('[data-map-caption]'))n.classList.toggle('chosen',n.dataset.mapCaption===mark);$('geo-note').textContent=text;}
function regions(){return '<section class="choices"><p class="lead">Выберите страну выхода или оставьте автовыбор. Доступность конкретной страны зависит от сети.</p>'+atlas()+'<div id="active-sample">'+regionMeta()+'</div>'+probeStatusMarkup()+'<div id="region-lock"></div>'+Object.keys(countries).map(k=>'<button class="s-row" data-region="'+k+'" aria-pressed="'+(k===cfg.region)+'" '+(regionLocked()?'disabled':'')+'>'+flag(k)+stack(countries[k],k==='auto'?'Без ограничения страны':sampleText(k))+'<span class="check-marker" aria-hidden="true">'+sampleIndicator(k)+'</span>'+radio(k===cfg.region)+'</button>').join('')+'<div id="probe-actions" class="regionactions">'+checkActions()+'</div></section>'}
function htmlOnce(el,html){if(el&&el._lastHTML!==html){const focus=el.contains(document.activeElement)&&document.activeElement.dataset?document.activeElement.dataset.act:'';el.innerHTML=html;el._lastHTML=html;if(focus){const b=Array.from(el.querySelectorAll('[data-act]')).find(b=>b.dataset.act===focus);if(b&&!b.disabled)try{b.focus({preventScroll:true})}catch(e){}}}}
function syncRegions(){if(view!=='regions'||!$('probe-banner'))return;syncAtlas();drawnTimes=countryCodes.map(sampleText).join('|');updateBanner();htmlOnce($('active-sample'),regionMeta());htmlOnce($('region-lock'),regionLocked()?info('Дождитесь завершения подключения, чтобы сменить регион.'):'');htmlOnce($('probe-actions'),checkActions());
 for(const b of main.querySelectorAll('[data-region]')){const k=b.dataset.region;b.disabled=regionLocked();const selected=k===cfg.region;b.setAttribute('aria-pressed',String(selected));const r=b.querySelector('.radio');if(r)r.classList.toggle('on',selected);if(k==='auto')continue;const x=b.querySelector('.stack small'),txt=sampleText(k);if(x&&x.textContent!==txt)x.textContent=txt;htmlOnce(b.querySelector('.check-marker'),sampleIndicator(k))}
}
function connectionDetail(){if(st.state!=='connecting')return '';const phase=String(st.connectPhase||''),titles={preparing:'Подготавливаем подключение',engine:'Запускаем сетевую службу',first_hop:'Ждём ответа сети',directory:'Получаем данные сети',circuit:'Строим маршрут',verify:'Проверяем соединение',vpn:'Включаем VPN',retry:'Пробуем запасной маршрут'},n=st.progress,duration=Number.isFinite(st.connectElapsedMs)&&st.connectElapsedMs>=0?' · '+Math.floor(st.connectElapsedMs/1000)+' с':'',number=Number.isFinite(n)&&n>0&&n<100&&!['verify','vpn'].includes(phase)?Math.floor(n)+'% · ':'';
 return number+(titles[phase]||((n>=100)?'Проверяем соединение':'Ждём ответа сети'))+duration}
function syncHome(){const h=main.querySelector('.hero');if(!h)return;const old=h.dataset.state,s=st.state;h.parentNode.dataset.tone=dialTone(s);h.dataset.state=s;h.disabled=['unknown','stopping'].includes(s);const act=action(s);h.setAttribute('aria-label',act);h.querySelector('b').textContent=act;if(old!==s)h.querySelector('.powerglyph').innerHTML=powerMark(s);
 const circle=h.querySelector('.realArc circle'),exact=s==='connecting'&&Number.isFinite(st.progress)&&st.progress>0&&st.progress<=100;h.dataset.known=String(exact);circle.style.strokeDashoffset=exact?String(100-Math.floor(st.progress)):'100';
 const title=main.querySelector('#headline'),capt=main.querySelector('.statusmsg');title.textContent=badge(s);capt.textContent= s==='permission'?'Подтвердите запрос Android.':s==='connecting'?connectionDetail():s==='failed'||s==='blocked'?cleanMsg(st.message,s==='failed'?'Не удалось установить соединение.':'До восстановления соединения трафик не передаётся.'):s==='unknown'?'Перезапустите приложение.':'';
 if(old!==s)animate(title,[{opacity:.4,transform:'translateY(5px)'},{opacity:1,transform:'translateY(0)'}],250)}
function render(fresh=false){shell.dataset.view=view;renderDock();const scroll=fresh?0:main.scrollTop,old=(!fresh&&document.activeElement&&main.contains(document.activeElement))?document.activeElement:null;let foc=old&&old.id==='search'?['id','search']:null;
 if(old&&!foc&&old.tagName==='BUTTON'){for(const key of ['act','pkg','group','preset','mode','region','theme'])if(old.dataset[key]){foc=[key,old.dataset[key]];break}}
 let caret=null;if(old&&old.id==='search')caret=old.selectionStart;
 headerFor(({routes:'Маршрутизация',apps:'Все приложения',regions:'Регион выхода',settings:'Настройки',discard:'Несохранённые изменения'})[view],view==='home'||view==='wizard');
 const pages={home,wizard:wizardPage,routes,apps:appsPage,settings,regions,discard:()=>'<section><p class="lead">Вернуться без сохранения изменений маршрутизации?</p>'+button('Продолжить настройку','stay',true)+button('Выйти без сохранения','discard')+'</section>'};
 main.innerHTML=(pages[view]||home)();if((view==='home'||view==='settings')&&window.emberReleaseChanged)window.emberReleaseChanged();main.scrollTop=scroll;
 if(foc){let e=foc[0]==='id'?$(foc[1]):Array.from(main.querySelectorAll('button')).find(b=>b.dataset[foc[0]]===foc[1]);if(e&&!e.disabled){try{e.focus({preventScroll:true});if(e.id==='search'&&caret!==null)e.setSelectionRange(caret,caret)}catch(err){}main.scrollTop=scroll}}
 hydrateIcons();if(view==='home'){syncHome();syncHomeStats()}if(view==='regions')syncRegions();
}
function measure(force=false){if(!api||document.hidden||!['regions','home'].includes(view)||st.state!=='up')return;const elapsed=Date.now()-shownMeasure;if(elapsed<(force?20000:55000)){if(force)toast('Проверка уже запрошена. Попробуйте чуть позже.');return}shownMeasure=Date.now();try{api.measure();if(force)toast('Проверяем отклик через прокси…')}catch(err){toast('Не удалось запросить замер.')}}
function signature(s){return JSON.stringify([s.state,s.message,s.progress,s.latencyMs,s.measuredAt,s.actualRegion,s.regionState,s.latencyState])}
function poll(){if(document.hidden)return;const n=Object.assign({},stDefault,get('status',{})),prev=st;st=n;if(n.state!=='up'&&prev.state==='up')shownMeasure=0;let redraw= prev.state!==n.state || ((view==='home')&&(n.message!==prev.message||n.progress!==prev.progress)) || (view==='regions'&&signature(n)!==signature(prev));
 if(view==='regions'){const next=readChecks();if(JSON.stringify(next)!==JSON.stringify(checks)){checks=next;redraw=true}if(drawnTimes!==countryCodes.map(sampleText).join('|'))redraw=true}
 if(view==='home'){syncHomeStats();if(n.state==='up')measure();if(n.state==='connecting'){const line=main.querySelector('.statusmsg'),t=connectionDetail();if(line&&line.textContent!==t)line.textContent=t}}
 if(view==='regions'&&n.state==='up'){measure();const staleBefore=prev.measuredAt&&(Date.now()-prev.measuredAt>=120000);if(staleBefore&&main.querySelector('.metric')&&main.querySelector('.metric').textContent!=='Нет замера')redraw=true}
 if(redraw&&view==='home'){syncHome()}else if(redraw&&view==='regions'){syncRegions()}else if(redraw&&['routes','apps','settings'].includes(view))render()
}
function start(){if(timer)clearInterval(timer);timer=0;if(!document.hidden){poll();timer=setInterval(poll,700)}}
function openRoutes(){if(view==='routes')return;from=view==='regions'?regionOrigin:view==='settings'?'settings':'home';beginDraft();navigate('routes');ensureCatalog(true)}
function openRegions(){if(view==='regions')return;if(view==='routes'&&dirty()&&!locked()){routeDest='regions';navigate('discard');return}regionOrigin=view==='routes'?from:view==='settings'?'settings':'home';askCheck=false;checks=readChecks();navigate('regions');measure()}
function dirty(){if(!draft)return false;let a=new Set(cfg.apps),b=draft.ids;return draft.mode!==cfg.mode||a.size!==b.size||Array.from(b).some(x=>!a.has(x))}
function back(){if(view==='home')return false;
 if(view==='wizard'){if(wizard>0){wizard--;if(wizard<3){query='';only=false}navigate('wizard')}else{if(save({intro:true})){draft=null;navigate('home')}}return true}
 if(view==='apps'){query='';only=false;navigate('routes');return true}if(view==='routes'){if(dirty()&&!locked()){routeDest=null;navigate('discard');return true}draft=null;navigate(from);return true}
 if(view==='discard'){navigate('routes');return true}if(view==='regions'){if(askCheck){dismissConfirm();return true}navigate(regionOrigin);return true}navigate('home');return true
}
window.emberBack=back;
function animateGroup(key,oldHeight){const head=main.querySelector('[data-group="'+key+'"]');if(!head)return;const group=head.closest('.group'),newHeight=group.getBoundingClientRect().height;group.style.overflow='hidden';animate(group,[{height:oldHeight+'px'},{height:newHeight+'px'}],280,false,()=>{group.style.overflow=''});const members=group.querySelector('.members');if(members)animate(members,[{opacity:.15,transform:'translateY(-8px)'},{opacity:1,transform:'translateY(0)'}],230)}
function openMode(k){if(readOnly()||!['white','black'].includes(k)||draft.mode===k)return;if(!draft.byMode)draft.byMode={};draft.byMode[draft.mode]=draft.ids;draft.mode=k;draft.ids=draft.byMode[k]||new Set();saveErr='';render()}
function selectRegion(k){if(!Object.prototype.hasOwnProperty.call(countries,k)||regionLocked())return;if(cfg.region!==k){if(!save({region:k}))return;shownMeasure=0;st=Object.assign({},stDefault,get('status',st));toast(st.state==='up'?'Запрошена смена региона.':'Регион сохранён.')}syncRegions();renderDock()}
function onClick(e){const mapPick=e.target.closest('[data-map-pick]');if(mapPick&&view==='regions'){selectRegion(mapPick.dataset.mapPick);return}const b=e.target.closest('button');if(!b||b.disabled)return;const d=b.dataset,act=d.act;
 if(d.mode){openMode(d.mode);return}
 if(d.pkg){if(readOnly()||!catalog||!catalog.some(a=>a.id===d.pkg))return;draft.ids.has(d.pkg)?draft.ids.delete(d.pkg):draft.ids.add(d.pkg);saveErr='';render();return}
 if(d.group){const height=b.closest('.group').getBoundingClientRect().height;expanded.has(d.group)?expanded.delete(d.group):expanded.add(d.group);render();animateGroup(d.group,height);return}
 if(d.preset){if(readOnly()||!catalog)return;const group=cat.find(g=>g.id===d.preset);if(!group)return;const list=catalog.filter(a=>group.ids.includes(a.id));const remove=list.every(a=>draft.ids.has(a.id));for(const a of list)if(remove)draft.ids.delete(a.id);else draft.ids.add(a.id);render();return}
 if(d.theme&&['system','dark','light'].includes(d.theme)){if(save({theme:d.theme}))render();return}
 if(d.region){selectRegion(d.region);return}
 if(act==='askchecks'||act==='startchecks'||act==='cancelchecks'||act==='nochecks'){
  if(!supportsChecks()||view!=='regions')return;checks=readChecks();
  if(act==='nochecks'){dismissConfirm();return}
  if(act==='askchecks'&&!explained&&!checks.running){showConfirm();return}
  if(Date.now()<checkHold)return;checkHold=Date.now()+400;dismissConfirm(false);
  try{if(act==='cancelchecks'){if(checks.running)api.cancelRegionChecks()}else if(!checks.running){explained=true;api.startRegionChecks()}}catch(err){toast('Не удалось запросить проверку.')}
  checks=readChecks();syncRegions();const banner=$('probe-banner');if(banner&&!banner.hidden)banner.scrollIntoView({block:'nearest',behavior:reduced()?'auto':'smooth'});setTimeout(poll,160);return
 }
 if(act==='power'){if(!api||Date.now()<hold)return;ripple();poll();if(['stopping','unknown'].includes(st.state))return;hold=Date.now()+450;
 if(locked()){try{api.disconnect()}catch(err){toast('Не удалось отменить подключение.')}}else if(cfg.mode==='white'&&!validApps(cfg.apps).length){openRoutes();toast('Сначала выберите приложения для белого списка.')}else{try{api.connect()}catch(err){toast('Не удалось запросить подключение.')}}setTimeout(poll,0);return}
 if(act==='next'&&wizard<3){wizard++;query='';only=false;limit=45;navigate('wizard');if(wizard===2)ensureCatalog(true);return}
 if(act==='skip'&&save({intro:true})){draft=null;navigate('home');return}if(act==='savewizard'||act==='saveroutes'){if(persistRoutes(act==='savewizard')){draft=null;navigate(act==='savewizard'?'home':from);toast('Маршруты сохранены.')}else render();return}
 if(act==='back'){back();return}if(act==='home'){if(view==='home')return;if(view==='routes'&&dirty()&&!locked()){routeDest='home';navigate('discard');return}draft=null;navigate('home');return}if(act==='settings'){navigate('settings');return}if(act==='routes'){openRoutes();return}if(act==='regions'){openRegions();return}if(act==='measure'){measure(true);return}
 if(act==='motion'||act==='retry'){const k=act==='motion'?'reduced':'retry';if(save({[k]:!cfg[k]})){render();const sw=main.querySelector('[data-act='+act+'] .switch');if(sw)sw.dataset.sliding=cfg[k]?'right':'left'}return}
 if(act==='allapps'){query='';only=false;limit=45;navigate('apps');return}if(act==='filter'){only=!only;limit=45;render();return}if(act==='more'){limit+=45;render();return}
 if(act==='reload'){ensureCatalog(true);render();return}if(act==='stay'){navigate('routes');return}if(act==='discard'){draft=null;if(routeDest==='regions'){routeDest=null;regionOrigin=from;checks=readChecks();navigate('regions');measure()}else if(routeDest==='home'){routeDest=null;navigate('home')}else navigate(from)}
}
document.addEventListener('click',onClick);
main.addEventListener('input',e=>{if(e.target.id==='search'){query=e.target.value;limit=45;const list=$('app-list');if(list)list.innerHTML=lista();hydrateIcons()}});
document.addEventListener('visibilitychange',()=>{if(document.hidden&&view==='regions')endChecks();start();if(!document.hidden){theme();if((view==='apps'||view==='routes'||view==='wizard'&&wizard>=2)&&!catalog)ensureCatalog();const n=get('config',null);if(n&&!draft){cfg=normalizeRegion(Object.assign({},defs,n));theme();render()}hydrateIcons()}});
document.addEventListener('keydown',e=>{if(confirmLayer&&e.key==='Tab'){const items=Array.from(confirmLayer.querySelectorAll('.confirm-panel button')),i=items.indexOf(document.activeElement);e.preventDefault();items[(i+(e.shiftKey?-1:1)+items.length)%items.length].focus();return}if(e.key==='Escape'&&back())e.preventDefault()});
theme();render(true);start();
})();
