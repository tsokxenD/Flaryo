'use strict';
// No external fonts, scripts or asset requests. All dynamic user text enters via textContent.
const $=id=>document.getElementById(id), all=q=>[...document.querySelectorAll(q)];
const icoPaths={
tick:'<path d="m4 12 5 5L20 6"/>',
power:'<path d="M12 2.8v8.8M7.2 5.4a8.2 8.2 0 1 0 9.6 0"/>',
sidebar:'<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M8.4 4v16"/>',
route:'<path stroke-width="1.8" d="M3 17h4c3.5 0 4.2-2.3 5.4-5.2C13.7 8.6 15.3 7 18.2 7H21m-3-3 3 3-3 3M8.3 17H21m-3-3 3 3-3 3"/>',
settings:'<path d="m9.4 3 .4-1h4.3l.5 2.3 1.8 1 2.2-.7 2.2 3.6-1.6 1.8v2.1l1.6 1.9-2.2 3.7-2.2-.7-1.8 1-.5 2.1H9.9l-.5-2.1-1.8-1-2.2.7-2.1-3.7 1.5-1.9v-2.1L3.3 7.9l2.1-3.6 2.2.7 1.8-1Z" transform="translate(0 1)"/><circle cx="12" cy="12" r="3"/>',
globe:'<circle cx="12" cy="12" r="8.8"/><path d="M3.3 12h17.4M12 3.2c4.8 3.9 4.8 13.7 0 17.6-4.8-3.9-4.8-13.7 0-17.6Z"/>',
chevron:'<path d="m9 5 7 7-7 7"/>',plus:'<path d="M5 12h14M12 5v14"/>',
close:'<path d="m6 6 12 12M18 6 6 18"/>',search:'<circle cx="10.4" cy="10.4" r="6.7"/><path d="m15.6 15.6 5 5"/>',refresh:'<path d="M20 10a8 8 0 1 0-2 7M20 4v6h-6"/>',
profiles:'<path d="M6 6v12m0-9h5l3-3h4M6 15h5l3 3h4"/><circle cx="5" cy="12" r="2"/><circle cx="19" cy="6" r="2"/><circle cx="19" cy="18" r="2"/>',
app:'<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M6 6.6h1"/>',bridge:'<path d="M2 16h20M5 19V6m14 13V6M5 7c2 8 12 8 14 0M8 12v4m4-3v3m4-4v4"/>'
};
const icon=n=>'<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">'+(icoPaths[n]||'')+'</svg>';
function hydrate(scope){scope.querySelectorAll('[data-icon]:empty').forEach(el=>el.innerHTML=icon(el.dataset.icon))}
hydrate($('rail'));hydrate(document.querySelector('[data-panel=home]'));
const regions=[['auto','Автоматически'],['de','Германия'],['nl','Нидерланды'],['fi','Финляндия'],['ca','Канада']];
const stripes=(a,b,c)=>'<path fill="'+a+'" d="M0 0h30v7H0z"/><path fill="'+b+'" d="M0 6.8h30v6.8H0z"/><path fill="'+c+'" d="M0 13.4h30V20H0z"/>';
const cross=(base,c)=>'<path fill="'+base+'" d="M0 0h30v20H0z"/><path fill="'+c+'" d="M9 0h4.5v20H9zM0 8h30v4.5H0z"/>';
const flags={
auto:'<path d="M19 9.4c0 5.2-7 11.7-7 11.7S5 14.6 5 9.4a7 7 0 1 1 14 0Z"/><circle cx="12" cy="9.3" r="2.15"/>',
de:stripes('#232428','#e54047','#ffce52'),nl:stripes('#d43446','#fff8ed','#38599b'),se:cross('#176396','#ffd449'),fi:cross('#f7f8f8','#284f93'),
ch:'<path fill="#dc3740" d="M0 0h30v20H0z"/><path fill="#fff" d="M13 4h4v4h4v4h-4v4h-4v-4H9V8h4Z"/>',
fr:'<path fill="#fff" d="M0 0h30v20H0z"/><path fill="#294d9c" d="M0 0h10v20H0z"/><path fill="#e34752" d="M20 0h10v20H20z"/>',
gb:'<rect width="30" height="20" fill="#29417c"/><path d="m-2-1 34 22m0-22L-2 21" stroke="#fff" stroke-width="4"/><path d="m-2-1 34 22m0-22L-2 21" stroke="#d94757" stroke-width="1.3"/><path d="M15 0v20M0 10h30" stroke="#fff" stroke-width="6"/><path d="M15 0v20M0 10h30" stroke="#e0414b" stroke-width="3.5"/>',
us:'<rect width="30" height="20" fill="#fffaf4"/><path d="M0 1h30m-30 3h30m-30 3h30m-30 3h30m-30 3h30m-30 3h30m-30 3h30" stroke="#d74856" stroke-width="1.5"/><path fill="#34477a" d="M0 0h13v10H0z"/><path d="M2 2h9M2 5h9M2 8h9" stroke="#fff" stroke-dasharray="1 2"/>',
ca:'<rect width="30" height="20" fill="#fffbf6"/><path fill="#de3442" d="M0 0h7v20H0zM23 0h7v20h-7zM15 3l1.2 3 1.4-.7-.4 3.5 2-1.4.1 1.5 1.7.5-3.2 3 .7 1.4-3-.1v3h-1v-3l-3.2.1.7-1.3-3.1-3.2 1.7-.4.2-1.5 2 1.4-.4-3.4 1.3.7z"/>'};
function flag(code){if(code==='auto'||!Object.hasOwn(flags,code))return '<svg class="auto-marker" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'+flags.auto+'</svg>';return '<svg class="country-marker" viewBox="0 0 30 20" aria-hidden="true">'+flags[code]+'</svg>'}
const text=(id,s)=>{const el=$(id);if(el.textContent!==s)el.textContent=s};
const prop=(id,k,v)=>{const el=$(id);if(el[k]!==v)el[k]=v};
const attr=(id,k,v)=>{const el=$(id);if(el.getAttribute(k)!==v)el.setAttribute(k,v)};const make=(tag,cls,txt)=>{const n=document.createElement(tag);if(cls)n.className=cls;if(txt)n.textContent=txt;return n};
let data=null,page='home',tab='apps',statusN=0,pollTimer=0,siteSig='',sitesBlocked=false,powerBusy=false,appsBusy=false,appPending='',regionPending=false,appsFetched=false,appTimer=0,apps=[],visibleApps=32,appError='',lastRegion='',toastTimer=0;
let statusAbort=null,appRev=0,appInput='',appSortKey='',appResults=[],siteInput='';
const appOrder=new Intl.Collator('ru');
// Keep detailed local errors, without naming the network or surfacing protocol logs.
const internalName=/\b(?:Tor(?:\s+Project|\s+Browser)?|web[\s-]*tunnel|lyrebird)\b|(?<![\p{L}])тор(?:а|у|ом|е)?(?![\p{L}])/iu;
function plainMessage(raw,fallback){
 if(typeof raw!=='string')return fallback;
 const msg=raw.trim();
 if(!msg||msg.length>320||!/[а-яё]/i.test(msg)||/[<>\r\n]/.test(msg))return fallback;
 if(!internalName.test(msg))return msg;
 if(/до восьми|слишком много данных/i.test(msg))return 'Можно сохранить до восьми строк. По одному мосту на строку.';
 if(/не ответил вовремя|превышено время/i.test(msg))return 'Сервис мостов не ответил вовремя. Попробуйте позже.';
 if(/не найдена|не найден|не хватает/i.test(msg))return 'Не хватает файлов подключения. Переустановите Flaryo.';
 if(/сохран[её]нные мосты/i.test(msg))return 'Сохранённые мосты не отвечают. Других пока нет.';
 if(/локальн(?:ая|ую|ой) папк/i.test(msg))return 'Нет доступа к папке подключения.';
 if(/другой процесс|другая копия/i.test(msg))return 'Другая копия Flaryo использует папку подключения.';
 if(/параметры запуска/i.test(msg))return 'Модуль подключения не принял настройки запуска.';
 if(/в строке нет|некорректн|неизвестный параметр|строк[ау] формат|нужна одна строка/i.test(msg)){const line=msg.match(/^Строка (\d+):/i)?.[1];return line?'Проверьте строку '+line+'. Вставьте её целиком.':'Проверьте строку моста. Вставьте её целиком.'}
 if(/не удалось (?:запустить|подготовить)/i.test(msg))return 'Не удалось запустить подключение. Проверьте установку Flaryo.';
 if(/вместо настроек|другой ответ/i.test(msg))return 'Сервис мостов вернул неожиданный ответ. Проверьте интернет.';
 return fallback;
}
const safeError=(e,fallback)=>plainMessage(e?.message,fallback);
function toast(s){const target=document.querySelector('dialog[open]')||document.body;if($('toast').parentElement!==target)target.append($('toast'));text('toast',s);$('toast').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>{$('toast').hidden=true},4200)}
async function api(path,payload,picker=false,c=new AbortController()){const t=setTimeout(()=>c.abort(),picker?300000:12000);try{
 const r=await fetch('api/'+path,{credentials:'same-origin',cache:'no-store',signal:c.signal,...(payload?{method:'POST',headers:{'Content-Type':'application/json','X-Emberlane-Request':'1'},body:JSON.stringify(payload)}:{})});
 let j;try{j=await r.json()}catch{throw new Error('Flaryo не ответил. Попробуйте ещё раз.')}
 if(!r.ok)throw new Error(plainMessage(j.error,'Не удалось выполнить действие.'));return j
}catch(e){if(e.name==='AbortError'||e instanceof TypeError)throw new Error('Нет ответа от Flaryo.');throw e}finally{clearTimeout(t)}}
const act=(op,fields={})=>api('action',{op,...fields});
const contentScroll=document.querySelector('#shell > main');let mainScrollTimer=0;
function markScrolling(){document.documentElement.setAttribute('data-main-scroll','');clearTimeout(mainScrollTimer);mainScrollTimer=setTimeout(()=>document.documentElement.removeAttribute('data-main-scroll'),720)}
contentScroll.addEventListener('scroll',markScrolling,{passive:true});
contentScroll.addEventListener('pointermove',e=>{if(e.clientX>contentScroll.getBoundingClientRect().right-14)markScrolling()},{passive:true});
let railPinned=false,railHover=false,railFocus=false,railSuppress=false;
function rail(){const expanded=railPinned||!railSuppress&&(railHover||railFocus);$('rail').dataset.expanded=String(expanded);$('rail-toggle').setAttribute('aria-expanded',String(expanded));$('rail-toggle').setAttribute('aria-pressed',String(railPinned));$('rail-toggle').setAttribute('aria-label',railPinned?'Открепить и свернуть меню':'Закрепить меню открытым')}
$('rail').onpointerenter=e=>{if(e.pointerType==='mouse'){railHover=true;railSuppress=false;rail()}};
$('rail').onpointerleave=()=>{railHover=false;railSuppress=false;rail()};
document.addEventListener('keydown',e=>{if((e.key==='Tab'||e.key.startsWith('Arrow'))&&$('rail').contains(document.activeElement)){railFocus=true;railSuppress=false;rail()}},true);
$('rail').addEventListener('focusin',e=>{railFocus=e.target.matches(':focus-visible');if(railFocus)railSuppress=false;rail()});
$('rail').addEventListener('focusout',e=>{if(!$('rail').contains(e.relatedTarget)){railFocus=false;rail()}});
$('rail-toggle').onpointerenter=e=>{if(e.pointerType==='mouse'&&railSuppress){railSuppress=false;railHover=true;rail();}};
$('rail-toggle').onclick=()=>{if(railPinned){railPinned=false;railSuppress=true}else{railPinned=true;railSuppress=false}rail()};
function navigate(p,focus=true){if(!['home','routes','prefs'].includes(p))return;const changed=page!==p;page=p;if(!appView())pauseApps();hydrate(document.querySelector('[data-panel='+p+']'));all('[data-panel]').forEach(el=>el.hidden=el.dataset.panel!==p);
 all('[data-page]').forEach(el=>{if(el.dataset.page===p)el.setAttribute('aria-current','page');else el.removeAttribute('aria-current')});
 railFocus=false;rail();contentScroll.scrollTop=0;window.scrollTo(0,0);if(focus)$(p+'-title').focus({preventScroll:true});if(data)render();if(appView()&&(changed||!appsFetched))queueAppLoad(24,changed)}
all('[data-page]').forEach(el=>el.onclick=()=>navigate(el.dataset.page));$('go-routes').onclick=()=>navigate('routes');$('bridge-shortcut').onclick=()=>{navigate('prefs');$('bridge').focus()};
function setTab(which,focus=false){const changed=tab!==which;tab=which;syncSiteIconVisibility();if(!appView())pauseApps();for(const x of ['sites','apps']){let on=x===which;$(x+'-tab').setAttribute('aria-selected',String(on));$(x+'-tab').tabIndex=on?0:-1;$(x+'-view').hidden=!on}if(focus)$(which+'-tab').focus();if(which==='apps'){listApps();if(changed||!appsFetched)queueAppLoad(24,changed)}else listSites()}
for(const x of ['sites','apps']){$(x+'-tab').onclick=()=>setTab(x);$(x+'-tab').onkeydown=e=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){e.preventDefault();setTab(e.key==='Home'?'apps':e.key==='End'?'sites':x==='sites'?'apps':'sites',true)}}}
function dialogOpen(id,el){const d=$(id);if(d.open)return;hydrate(d);d.showModal();(el||d.querySelector('.closing')).focus({preventScroll:true})}
all('dialog .closing').forEach(b=>b.onclick=()=>b.closest('dialog').close());
all('dialog').forEach(d=>d.addEventListener('click',e=>{if(e.target!==d||false)return;const r=d.getBoundingClientRect();if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)d.close()}));
document.addEventListener('keydown',e=>{if(e.key==='Escape'&&!document.querySelector('dialog[open]')){railPinned=false;railSuppress=true;rail()}});
const helpText=['Включите Flaryo и откройте обычную вкладку браузера. Кнопка появится в правом нижнем углу окна.','Нажмите «+», чтобы сайт открывался напрямую, или «−», чтобы снова открыть его через прокси.','В полноэкранном режиме и на служебных страницах кнопка скрыта.'];
$('extension-help').onclick=$('extension-setup').onclick=()=>{if(!$('extension-steps').childElementCount)$('extension-steps').replaceChildren(...helpText.map(s=>make('li','',s)));dialogOpen('extension-dialog')};
const regionButtons=[];
function initRegions(){if(regionButtons.length)return;const frag=document.createDocumentFragment();for(const [code,name] of regions){let b=make('button','region-item');b.type='button';b.dataset.region=code;b.innerHTML=flag(code)+icon('tick');b.lastElementChild.classList.add('region-check');const label=make('span','region-name',name);label.append(make('small','region-latency','Нет замера'));b.insertBefore(label,b.lastElementChild);b.onclick=async()=>{
 if(regionPending||!data)return;if(data.config.region===code){setCam(fullCam,'world');syncMap();return}
 regionPending=true;regionButtons.forEach(x=>x.disabled=true);try{await act('region',{region:code});await refresh();if(data?.tor.state!=='off'&&data?.tor.state!=='failed')toast('Регион сменится при следующем подключении.')}catch(e){toast(e.message)}finally{regionPending=false;regionButtons.forEach(x=>x.disabled=false)}
};regionButtons.push(b);frag.append(b)}
 $('region-list').append(frag);markRegion();
}
function markRegion(){syncMap();for(const b of regionButtons){const on=String(b.dataset.region===(data?.config.region||'auto'));if(b.getAttribute('aria-pressed')!==on)b.setAttribute('aria-pressed',on)}}
$('choose-region').onclick=()=>{initRegions();dialogOpen('region-dialog',regionButtons.find(x=>x.getAttribute('aria-pressed')==='true'));drawRegionPings();updateMetrics()};
function regionRender(){let code=data.config.region||'auto';if(code===lastRegion)return;lastRegion=code;let pair=regions.find(x=>x[0]===code);$('current-flag').innerHTML='<svg class="flag-spread" viewBox="0 0 42 42" fill="none" aria-hidden="true"><path d="M4 12V7l3-3h5m18 0h5l3 3v5m0 18v5l-3 3h-5m-18 0H7l-3-3v-5"/><path d="M2 21h4m30 0h4"/></svg>'+flag(code);text('current-region',pair?.[1]||String(code).toUpperCase());markRegion()}
function readHost(raw){raw=raw.trim();if(!raw||raw.length>2048||/\s/.test(raw))throw Error('Введите домен, например example.org.');
 const sub=raw.startsWith('*.');if(sub){raw=raw.slice(2);if(/[/*:?#]/.test(raw))throw Error('Для поддоменов укажите только *.example.org.')} let u;try{u=new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(raw)?raw:'https://'+raw)}catch{throw Error('Проверьте адрес сайта.')}
 const h=u.hostname.toLowerCase().replace(/\.$/,'');if(!['http:','https:'].includes(u.protocol)||u.username||u.password||!h.includes('.')||h.length>253||/^[\d.]+$/.test(h)||!h.split('.').every(s=>s.length<=63&&/^[a-z\d](?:[a-z\d-]*[a-z\d])?$/.test(s)))throw Error('Нужен домен сайта, а не IP или локальный адрес.');return (sub?'*.':'')+h}
let siteIconsVisibilitySent=false;
function syncSiteIconVisibility(){const visible=page==='routes'&&tab==='sites'&&data?.config?.autoSiteIcons===true&&!document.hidden;if(!visible){siteIconsVisibilitySent=false;return}if(siteIconsVisibilitySent)return;siteIconsVisibilitySent=true;void act('siteIconsVisible').catch(()=>{});}
const siteRows=new Map(),siteRefresh=new Set(),siteRefreshWait=new Map();
function iconHost(rule){
 const h=String(rule||'').toLowerCase().replace(/^\*\./,'').replace(/\.$/,'');
 if(h.length>253||!h.includes('.')||/^[\d.]+$|[\s@:/#?\[\]\\]/.test(h)||/(^|\.)(?:localhost|local|internal|lan|home|onion|invalid|test|example)$/.test(h))return '';
 return h.split('.').every(v=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(v))?h:'';
}
function iconForSite(rec,rev){
 const host=rec.host;if(!host||rec.last===rev||rec.shown&&!rec.renew)return;
 rec.last=rev;const ticket=++rec.ticket,im=make('img','site-image');im.alt='';im.decoding='async';im.loading='lazy';im.width=20;im.height=20;
 im.setAttribute('aria-hidden','true');im.classList.add('loading');rec.mark.append(im);
 im.onload=()=>{if(ticket!==rec.ticket||rec.el.parentNode!==$('site-list')){im.remove();return}
  if(rec.shown)rec.shown.remove();rec.shown=im;rec.renew=false;im.classList.remove('loading');rec.initial.hidden=true;rec.mark.dataset.kind='favicon';};
 im.onerror=()=>{im.remove();if(ticket===rec.ticket&&!rec.shown){rec.initial.hidden=false;rec.mark.dataset.kind='monogram'}};
 // This endpoint only reads native, stored, pre-validated raster bytes for saved domains. WebView never contacts the site.
 im.src='api/site-icon?host='+encodeURIComponent(host)+'&v='+encodeURIComponent(rev);
}
function setSiteControls(rec,disabled){
 rec.remove.disabled=disabled;
 const wait=(siteRefreshWait.get(rec.host)||0)>Date.now();
 rec.update.disabled=disabled||!rec.host||siteRefresh.has(rec.host)||wait;
}
async function refreshSiteIcon(rec){
 if(!rec.host||siteRefresh.has(rec.host)||(siteRefreshWait.get(rec.host)||0)>Date.now())return;
 siteRefresh.add(rec.host);setSiteControls(rec,!data||sitesBlocked);
 try{
  await act('siteIconRefresh',{host:rec.host});rec.renew=true;await refresh();
  toast('Обновление значка запрошено.');
  const limit=Date.now()+5500;siteRefreshWait.set(rec.host,limit);setTimeout(()=>{if(siteRefreshWait.get(rec.host)===limit){siteRefreshWait.delete(rec.host);for(const r of siteRows.values())if(r.host===rec.host)setSiteControls(r,!data||sitesBlocked)}},5550);
 }catch(e){toast(safeError(e,'Не удалось обновить значок сайта.'))}
 finally{siteRefresh.delete(rec.host);for(const r of siteRows.values())if(r.host===rec.host)setSiteControls(r,!data||sitesBlocked);}
}
function siteRow(host){
 const el=make('div','domain-row'),mark=make('span','list-icon site-mark'),canonical=iconHost(host),name=make('span','dom-name',host),remove=make('button','sq site-remove'),update=make('button','site-icon-update'),initial=make('span','site-initial');
 const base=(canonical||host.replace(/^\*\./,'')).replace(/^www\./,'');
 initial.textContent=(Array.from(base)[0]||'·').toLocaleUpperCase();mark.setAttribute('aria-hidden','true');mark.dataset.kind='monogram';mark.append(initial);
 el.dataset.rule=host;remove.type=update.type='button';remove.innerHTML=icon('close');remove.setAttribute('aria-label','Убрать '+host);remove.title='Вернуть под прокси';remove.onclick=()=>toggleSite(host,false);
 const glyph=make('span','site-refresh-glyph'),caption=make('span','','Обновить значок');glyph.innerHTML=icon('refresh');glyph.setAttribute('aria-hidden','true');update.append(glyph,caption);update.setAttribute('aria-label','Обновить значок '+host);update.title='Получить значок '+(canonical||host);
 const rec={el,host:canonical,mark,remove,update,initial,last:-1,ticket:0,shown:null,renew:false};update.onclick=()=>refreshSiteIcon(rec);el.append(mark,name,update,remove);return rec;
}
// Verified first-party web hosts; never include a shared CDN, game server or
// the user's entire browser. Old exact/site rules are left unchanged until clicked.
const faceitWebHosts=['*.faceit.com','cdn-frontend.faceit-cdn.net','assets.faceit-cdn.net'];
function faceitHint(){
 const relevant=data?.config?.faceitAppSelected===true;
 const box=$('faceit-companion'),button=$('faceit-add');box.hidden=!relevant;
 if(!relevant){button.disabled=true;return;}
 const complete=faceitWebHosts.every(setupCovered);
 text('faceit-scopes',faceitWebHosts.join(' · '));button.disabled=complete||!data||sitesBlocked;
 button.textContent=complete?'Уже в списке':'Добавить набор';
}
$('faceit-add').onclick=async()=>{
 if(data?.config?.faceitAppSelected!==true||sitesBlocked)return;
 const hosts=faceitWebHosts.filter(h=>!setupCovered(h));if(!hosts.length)return;
 sitesBlocked=true;listSites();
 try{await act('applySetupRoutes',{hosts,paths:[]});await refresh();toast('Адреса FACEIT добавлены. Обновите страницу клиента или сайта.')}
 catch(e){toast(safeError(e,'Не удалось добавить адреса FACEIT.'))}
 finally{sitesBlocked=false;listSites()}
};
function listSites(){
 if(windowMoving||page!=='routes'||tab!=='sites')return;
 faceitHint();
 const rules=data?.config.rules||[],disabled=!data||sitesBlocked,rev=Number.isSafeInteger(data?.siteIconRev)&&data.siteIconRev>=0?data.siteIconRev:0;
 const signature=JSON.stringify([rules,disabled,rev]);if(signature===siteInput)return;siteInput=signature;
 $('domain-form').querySelector('button').disabled=disabled;const list=$('site-list'),hosts=rules.map(x=>(x.subdomains?'*.':'')+x.host).sort((a,b)=>appOrder.compare(a,b)),keep=new Set(hosts);
 for(const [key,rec] of siteRows){if(!keep.has(key)){rec.ticket++;rec.el.remove();siteRows.delete(key);}}
 text('site-count',String(hosts.length));if(!hosts.length){if(!list.querySelector('.empty'))list.replaceChildren(make('p','empty','Пока нет исключений.'));return;}
 const ordered=hosts.map(h=>{let rec=siteRows.get(h);if(!rec){rec=siteRow(h);siteRows.set(h,rec)}return rec;});
 reconcileRows(list,ordered.map(r=>r.el));for(const rec of ordered){setSiteControls(rec,disabled);iconForSite(rec,rev);}
}
async function toggleSite(h,add){if(sitesBlocked||!data)return;if((data.config.rules||[]).some(x=>(x.subdomains?'*.':'')+x.host===h)===add){if(add)toast('Этот домен уже в списке.');return}
 sitesBlocked=true;listSites();try{await act('siteSet',{host:h,enabled:add});if(add)$('domain').value='';await refresh();toast(add?'Домен добавлен в исключения.':'Домен удалён из исключений.')}catch(e){toast(safeError(e,'Не удалось изменить правило.'))}finally{sitesBlocked=false;listSites()}}
function readSiteList(raw){if(raw.length>16000)throw Error('Вставляй не больше 100 адресов за раз.');let rows=raw.trim().split(/[\s,;]+/).filter(Boolean);if(rows.length>100)throw Error('Вставляй не больше 100 адресов за раз.');if(!rows.length)throw Error('Введите домен или список сайтов.');return [...new Set(rows.map(readHost))];}
async function addSiteList(raw){if(sitesBlocked||!data)return;let hosts=readSiteList(raw);if(hosts.length===1){return toggleSite(hosts[0],true)}sitesBlocked=true;listSites();try{await act('siteBatch',{hosts});$('domain').value='';await refresh();toast('Список сайтов обновлён.')}catch(e){toast(safeError(e,'Не удалось добавить сайты.'))}finally{sitesBlocked=false;listSites()}}
$('domain').addEventListener('paste',e=>{const raw=e.clipboardData?.getData('text');if(!raw||!/[\r\n]/.test(raw))return;try{const rows=readSiteList(raw);e.preventDefault();$('domain').value=rows.join(', ');toast('Нажми «Добавить», чтобы сохранить '+rows.length+' сайт(ов).');}catch(err){e.preventDefault();toast(err.message)}});
$('domain-form').onsubmit=e=>{e.preventDefault();try{void addSiteList($('domain').value).catch(err=>toast(err.message))}catch(err){toast(err.message)}};

const appPages=new Map(), appRows=new Map();
let appQuery='',appTotal=0,appGeneration=0,catalogAbort=null,iconsAbort=null,iconTimer=0,appFrame=0;
const appKey=p=>p.toLowerCase();
function appPathKeys(a){return a.keys||[appKey(a.path)]}
function directApp(a,paths){return appPathKeys(a).some(p=>paths.has(p))}
function fullAppList(){
 const known=new Set(apps.flatMap(appPathKeys));
 return [...apps,...(data?.config.directApps||[]).filter(path=>!known.has(appKey(path))).map(path=>({path,name:path.replaceAll(String.fromCharCode(92),'/').split('/').pop()||path}))];
}
function safeImg(url){if(typeof url!=='string'||url.length>150000)return '';if(/^data:image\/png;base64,[A-Za-z0-9+=/]+$/.test(url))return url;if(/^api\/[a-zA-Z0-9_/-]+(?:\?[a-zA-Z0-9_=&%-]+)?$/.test(url))return url;return ''}
function appView(){return !windowMoving&&!document.hidden&&page==='routes'&&tab==='apps'}
function searchTerm(){return $('app-search').value.trim().toLocaleLowerCase()}
function pauseApps(){
 clearTimeout(appTimer);clearTimeout(iconTimer);cancelAnimationFrame(appFrame);
 appFrame=0;appGeneration++;catalogAbort?.abort();catalogAbort=null;iconsAbort?.abort();iconsAbort=null;appsBusy=false;
}
function queueAppLoad(delay=24,force=false){clearTimeout(appTimer);appTimer=setTimeout(()=>{if(appView()&&(force||!appsFetched))loadApps()},delay)}
function appRequest(q,offset,icons){
 const params=new URLSearchParams();
 if(q)params.set('q',q);
 if(offset)params.set('offset',String(offset));
 if(!icons)params.set('icons','0');
 return 'apps'+(params.size?'?'+params:'');
}
function listApps(){if(appView()&&!appFrame)appFrame=requestAnimationFrame(()=>{appFrame=0;renderApps()})}
const appIconObserver=new IntersectionObserver(entries=>{
 if(!appView())return;
 for(const entry of entries){const rec=entry.target.appRecord;if(!rec)continue;rec.inView=entry.isIntersecting;if(rec.inView)hydrateAppIcon(rec)}
 queuePageIcons();
},{rootMargin:'120px 0px'});
function createAppRow(){
 const el=make('div','app-row'),mark=make('span','list-icon'),title=make('div','app-title'),label=make('div','app-label'),nm=make('span','app-name'),runtime=make('span','app-tag'),path=make('small'),actions=make('div','row-actions'),button=make('button','outline small');
 const placeholder=make('span','app-fallback'),img=make('img');
 placeholder.innerHTML=icon('app');img.alt='';img.hidden=true;img.decoding='async';mark.append(placeholder,img);
 const rec={el,button,title,nm,runtime,path,placeholder,img,iconRaw:'',shownIcon:'',inView:false};
 el.appRecord=rec;img.onload=()=>{img.hidden=false;placeholder.hidden=true};img.onerror=()=>{img.hidden=true;placeholder.hidden=false};
 button.setAttribute('role','switch');button.onclick=()=>{if(rec.pathValue)toggleApp(rec.pathValue,!rec.direct)};
 const launch=make('button','text-action discord-direct-start');launch.type='button';launch.textContent='Открыть без прокси';launch.hidden=true;
 launch.title='Для демонстраций: сначала выйди из Discord через трей. Прямой режим действует до перезапуска Discord.';
 launch.onclick=async()=>{if(launch.disabled)return;launch.disabled=true;try{await act('discordDirectLaunch',{path:rec.pathValue});toast('Discord запущен напрямую до его следующего выхода.')}catch(e){toast(e.message)}finally{launch.disabled=false}};
 rec.launch=launch;label.append(nm,runtime);title.append(label,path);actions.append(launch,button);el.append(mark,title,actions);
 return rec;
}
function hydrateAppIcon(rec){
 if(rec.shownIcon===rec.iconRaw)return;
 rec.shownIcon=rec.iconRaw;const src=safeImg(rec.iconRaw);
 if(src&&rec.img.getAttribute('src')!==src){rec.img.hidden=true;rec.placeholder.hidden=false;rec.img.src=src}
 // A background metadata refresh omits icons. Keep already displayed icons.
}
function updateAppRow(rec,a,isDirect,disabled){
 const states=a.family?(a.running?'Группа · открыто':'Группа приложений'):(a.running===true?'Открыто':a.running===false?'Не открыто':'Не проверено');
 rec.launch.hidden=!(isDirect&&typeof a.family==='string'&&/^Discord(?:$| )/.test(a.family));rec.pathValue=a.path;rec.pageOffset=a.pageOffset;rec.direct=isDirect;rec.iconRaw=a.icon||rec.iconRaw;
 rec.nm.textContent===a.name||(rec.nm.textContent=a.name);
 const isDiscord=typeof a.family==='string'&&/^Discord(?:$| )/.test(a.family);const note=isDiscord?(isDirect?'Домены Discord напрямую · ':'')+((a.aliases||[]).length+1)+' файлов программы':a.path;rec.path.textContent===note||(rec.path.textContent=note);
 rec.title.title===a.path||(rec.title.title=a.path);
 rec.runtime.textContent===states||(rec.runtime.textContent=states);
 rec.runtime.classList.toggle('app-running',a.running===true);
 const b=rec.button,checked=String(isDirect),caption=isDirect?'Напрямую':'Через прокси',bname='Напрямую для '+a.name,tip=isDirect?'Вернуть под прокси':'Пустить напрямую';
 if(b.getAttribute('aria-checked')!==checked)b.setAttribute('aria-checked',checked);
 if(b.getAttribute('aria-label')!==bname)b.setAttribute('aria-label',bname);
 if(b.textContent!==caption)b.textContent=caption;
 if(b.title!==tip)b.title=tip;if(b.dataset.appPath!==a.path)b.dataset.appPath=a.path;
 if(b.disabled!==disabled)b.disabled=disabled;
 if(rec.inView)hydrateAppIcon(rec);
}
function reconcileRows(list,children){
 let at=list.firstChild;
 for(const node of children){if(node===at)at=at.nextSibling;else list.insertBefore(node,at)}
 while(at){const next=at.nextSibling;at.remove();at=next}
}
const moreApps=make('button','text-action'),appHint=make('p','empty');
moreApps.onclick=()=>{
 visibleApps+=32;listApps();
 if(appQuery===searchTerm()&&visibleApps>apps.length&&apps.length<appTotal&&!catalogAbort)loadAppPage(nextAppsOffset());
};
function renderApps(){
 if(!appView())return;
 const q=searchTerm(),paths=data?.config.directApps||[],sortKey=JSON.stringify([appRev,paths,q]);
 const input=JSON.stringify([sortKey,appsBusy,appError,appPending,visibleApps,!!data,appTotal,appQuery]);
 if(input===appInput)return;appInput=input;
 const direct=new Set(paths.map(appKey));
 if(sortKey!==appSortKey){
  appSortKey=sortKey;
  appResults=fullAppList().filter(a=>!q||(a.search||(a.name+' '+a.path).toLocaleLowerCase()).includes(q))
   .map(a=>[a,directApp(a,direct)]).sort(([a,ad],[b,bd])=>(q?Number(b.running===true)-Number(a.running===true):0)||Number(bd)-Number(ad)||appOrder.compare(a.name,b.name));
 }
 const shown=appResults.slice(0,visibleApps),disabled=!!appPending||!data;
 prop('reload-apps','disabled',appsBusy);prop('browse-app','disabled',disabled);
 const nodes=[],keep=new Set(),newRecords=[];
 for(const [a,isDirect] of shown){
  const key=appKey(a.path);keep.add(key);let rec=appRows.get(key);
  if(!rec){rec=createAppRow();appRows.set(key,rec);newRecords.push(rec)}
  updateAppRow(rec,a,isDirect,disabled);nodes.push(rec.el);
 }
 for(const [k,rec] of appRows){if(!keep.has(k)){appIconObserver.unobserve(rec.el);appRows.delete(k)}}
 if(appError||!shown.length){
  const hint=appError||(appsBusy||q!==appQuery?'Ищем приложения…':q?'Ничего не найдено.':'Список пуст. Выберите .exe вручную.');
  if(appHint.textContent!==hint)appHint.textContent=hint;nodes.push(appHint);
 }
 const remaining=Math.max(appResults.length,q===appQuery?appTotal:0)-shown.length;
 if(remaining>0){const t='Показать ещё ('+remaining+')';if(moreApps.textContent!==t)moreApps.textContent=t;if(moreApps.disabled!==appsBusy)moreApps.disabled=appsBusy;nodes.push(moreApps)}
 reconcileRows($('app-list'),nodes);
 for(const r of newRecords)appIconObserver.observe(r.el);
 queuePageIcons();
}
function updateAppsFromPages(){
 const byPath=new Map();
 for(const [offset,p] of [...appPages].sort((a,b)=>a[0]-b[0])){
  for(const a of p.rows){
   if(typeof a?.path!=='string'||!a.path||typeof a.name!=='string')continue;
   const key=appKey(a.path);if(byPath.has(key))continue;
   const aliases=Array.isArray(a.aliases)?a.aliases.filter(x=>typeof x==='string'):[];
   byPath.set(key,{...a,pageOffset:offset,keys:[key,...aliases.map(appKey)],search:(a.name+' '+a.path+' '+aliases.join(' ')).toLocaleLowerCase()});
  }
 }
 apps=[...byPath.values()];appRev++;listApps();
}
function nextAppsOffset(){
 let offset=0;
 for(const [at,p] of appPages)offset=Math.max(offset,at+p.rows.length);
 return offset;
}
async function loadApps(){
 if(!appView())return;
 await loadAppPage(0,searchTerm());
}
async function loadAppPage(offset,q=appQuery){
 if(!appView()||offset>5000||(offset&&catalogAbort))return;
 clearTimeout(appTimer);if(offset===0){catalogAbort?.abort();iconsAbort?.abort();clearTimeout(iconTimer);appGeneration++}
 const generation=appGeneration,ctl=new AbortController();catalogAbort=ctl;appsBusy=true;appError='';listApps();
 try{
  const result=await api(appRequest(q,offset,false),undefined,false,ctl);
  if(generation!==appGeneration||!appView()||q!==searchTerm())return;
  const batch=Array.isArray(result.apps)?result.apps:[];
  const oldPage=q===appQuery?appPages.get(offset):null;
  if(batch.length||!result.loading){
   if(q!==appQuery){appPages.clear();appQuery=q}
   const oldIcons=new Map((oldPage?.rows||[]).filter(a=>a?.path&&a.icon).map(a=>[a.path,a.icon]));
   const rows=batch.map(a=>a?.path&&!a.icon&&oldIcons.has(a.path)?{...a,icon:oldIcons.get(a.path)}:a);
   appPages.set(offset,{rows,needIcons:rows.length>0,nextIconAt:performance.now()+35,attempts:0});
   appTotal=Math.max(batch.length,Number(result.total)||0);
   for(const at of appPages.keys())if(at&&at>=appTotal)appPages.delete(at);
   updateAppsFromPages();
  }
  appsFetched=!result.loading;
  if(result.loading){clearTimeout(appTimer);appTimer=setTimeout(()=>{if(appView()&&q===searchTerm())loadAppPage(offset,q)},150)}
 }catch(e){
  if(generation===appGeneration&&!ctl.signal.aborted){appsFetched=false;appError=safeError(e,'Не удалось получить список приложений.')}
 }finally{
  if(catalogAbort===ctl){catalogAbort=null;appsBusy=false;listApps();queuePageIcons()}
 }
}
function queuePageIcons(){
 clearTimeout(iconTimer);
 if(!appView()||iconsAbort||catalogAbort||appQuery!==searchTerm())return;
 let due=Infinity,selected;
 for(const row of appRows.values()){
  if(!row.inView)continue;
  const p=appPages.get(row.pageOffset);
  if(p?.needIcons&&p.attempts<32&&p.nextIconAt<due){due=p.nextIconAt;selected=row.pageOffset}
 }
 if(selected!==undefined)iconTimer=setTimeout(()=>loadPageIcons(selected),Math.max(0,due-performance.now()));
}
async function loadPageIcons(offset){
 if(!appView()||catalogAbort||iconsAbort||appQuery!==searchTerm())return;
 const p=appPages.get(offset);
 if(!p?.needIcons||![...appRows.values()].some(r=>r.pageOffset===offset&&r.inView))return;
 const generation=appGeneration,ctl=new AbortController();iconsAbort=ctl;p.attempts++;
 try{
  const response=await api(appRequest(appQuery,offset,true),undefined,false,ctl);
  if(appGeneration!==generation||!appView()||appPages.get(offset)!==p)return;
  // Only merge returned icons by exact executable path, without reordering metadata.
  const icons=new Map((Array.isArray(response.apps)?response.apps:[]).filter(a=>typeof a?.path==='string'&&a.icon).map(a=>[appKey(a.path),a.icon]));
  let changed=false;
  for(const row of p.rows){if(typeof row?.path!=='string')continue;const icon=icons.get(appKey(row.path));if(icon&&icon!==row.icon){row.icon=icon;changed=true}}
  p.needIcons=response.iconsPending===true;
  if(changed)updateAppsFromPages();
 }catch(e){if(!ctl.signal.aborted)p.needIcons=false}
 finally{
  p.nextIconAt=performance.now()+220;
  if(iconsAbort===ctl){iconsAbort=null;queuePageIcons()}
 }
}
async function toggleApp(path,toDirect){if(appPending||!data)return;appPending=path;listApps();try{await act('appToggle',{path});await refresh();toast(toDirect?'Приложение добавлено в исключения.':'Исключение снято.')}catch(e){toast(e.message)}finally{appPending='';listApps()}}
$('app-search').oninput=()=>{
 visibleApps=32;listApps();
 clearTimeout(appTimer);iconsAbort?.abort();iconsAbort=null;
 if(catalogAbort){catalogAbort.abort();catalogAbort=null;appsBusy=false;appGeneration++}
 // The cached first page gives instant matches; the query checks the entire catalog.
 queueAppLoad(180,true);
};
$('reload-apps').onclick=()=>loadApps();
$('browse-app').onclick=async()=>{if(appPending)return;appPending='picker';listApps();try{await api('action',{op:'appBrowse'},true);await refresh();await loadApps()}catch(e){toast(e.message)}finally{appPending='';listApps()}};
$('bridge-form').onsubmit=async e=>{e.preventDefault();const val=$('bridge').value.trim();if(val)await setBridge(val)};$('clear-bridge').onclick=()=>setBridge('');
async function setBridge(bridge){const b=$('bridge-form').querySelector('button');b.disabled=$('clear-bridge').disabled=true;try{await act('bridge',{bridge});$('bridge').value='';await refresh();toast(bridge?'Мосты сохранены. Повторите подключение.':'Мосты удалены.')}catch(e){toast(e.message)}finally{b.disabled=$('clear-bridge').disabled=false}}
const bridgeFailures={
 tls:'Не удалось проверить сертификат сервиса мостов. Проверьте дату и время Windows. Вставьте мосты вручную, если проверка не проходит.',
 dns:'Не нашли адрес сервиса мостов. Проверьте интернет или добавьте мосты вручную.',
 timeout:'Сервис мостов не ответил вовремя. Можно добавить мосты вручную.',
 network:'Сервис мостов недоступен из этой сети. Попробуйте другую сеть или добавьте мосты вручную.',
 response:'Сервис мостов вернул неожиданный ответ. Проверьте, не нужно ли войти в сеть.',
 rate:'Сервис мостов временно ограничил запросы. Попробуйте позже или добавьте мосты вручную.',
 denied:'Автоматическая выдача недоступна. Запросите мосты вручную.',
 server:'Сервис мостов вернул ошибку. Можно добавить мосты вручную.',
 empty:'Сервис не выдал ни одного моста. Можно добавить мосты вручную.',
 'manual-format':'Проверьте сохранённые строки. Нужен один мост на строку.'
};
let metricStamp=performance.now(),metricsTimer=0,pingKey=0,lastPingRequest=0,pingBusy=false;
const metricTime=new Intl.DateTimeFormat('ru',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit'});
const metricFailures={
 timeout:'Сервис не ответил вовремя',unavailable:'Сервис недоступен',
 unverified:'Сервис не подтвердил маршрут',stale:'Замер устарел'
};
function validPing(x){return x&&Number.isFinite(x.ms)&&x.ms>=0&&Number.isFinite(x.checkedAt)&&x.checkedAt>0}
function metricConnection(m=data?.metrics){return !!m&&data?.tor?.state==='ready'&&data?.proxy?.enabled===true&&!stoppingConnection&&!progressFinishing}
function metricVisible(){return !windowMoving&&!document.hidden&&(page==='home'||$('region-dialog').open)}
function pingStatus(m){
 if(pingBusy||m?.measuring||m?.probeState==='measuring')return 'Измеряем…';
 const failure=Object.hasOwn(metricFailures,m?.probeState)?metricFailures[m.probeState]:'';
 return failure||(validPing(m?.ping)?Math.round(m.ping.ms)+' мс':'Нет замера');
}
function pingWait(m){
 return Math.max(0,Math.ceil((Math.max(Number(m?.probeAfter)||0,lastPingRequest?lastPingRequest+1000:0)-Date.now())/1000));
}
let scanActionPending='',scanCheckTimer=0;
function briefScanMessage(v){if(typeof v!=='string'||v.length>125||/[<>{}@\\/]|(?:[a-z0-9-]+\.)+[a-z]{2,}|(?:\d{1,3}\.){3}\d|[a-f0-9]{20,}/iu.test(v))return '';return plainMessage(v,'');}

function drawRegionPings(){
 clearTimeout(scanCheckTimer);
 if(!$('region-dialog').open||document.hidden||windowMoving)return;
 const scan=data?.regionScan,rows=scan?.rows||{},now=Date.now(),numbers=regions.filter(x=>x[0]!=='auto');
 const activeNames=[];let complete=0,okCount=0,until=Infinity,hadResults=false;
 for(const item of regionButtons){
  const code=item.dataset.region,el=item.querySelector('.region-latency');let value='',state='idle',description='';
  if(code==='auto'){value='Выбор сетью';}
  else{
   const st=rows[code]||{},at=Number(st.at),ms=st.ms,age=now-at,fresh=Number.isFinite(at)&&at>0&&age>=0&&age<600000;
   state=String(st.status||'idle');
   switch(state){
    case 'queued':value='В очереди';break;
    case 'running':activeNames.push(numbers.find(x=>x[0]===code)?.[1]||code);value='Проверяем…';break;
    case 'ok':
     if(fresh&&typeof ms==='number'&&Number.isFinite(ms)&&ms>=0){
      value=Math.round(ms)+' мс';description='HTTPS-отклик, измерено '+metricTime.format(new Date(at));okCount++;until=Math.min(until,600000-age);hadResults=true;
     } else{state='stale';value='Нет свежего замера';}
     complete++;break;
    case 'error':value='Нет результата';description=briefScanMessage(st.detail)||'Выход страны не подтверждён или не ответил.';complete++;hadResults=true;break;
    case 'cancelled':value='Отменено';complete++;hadResults=true;break;
    case 'stale':value='Нет свежего замера';break;
    default:state='idle';value='Нет замера';
   }
  }
  el.textContent=value;el.title=description;item.dataset.probeState=state;
 }
 const phase=briefScanMessage(scan?.phase),errorsOnly=numbers.length===4&&numbers.every(([k])=>rows[k]?.status==='error');
 const active=scan?.running===true,reason=scanActionPending==='cancel'?'Останавливаем проверку…':scanActionPending==='start'?'Запускаем проверку…':active?(activeNames.length?'Проверяем: '+activeNames.join(', '):phase||'Подготавливаем маршруты…'):!scan?'Проверка сейчас недоступна.':hadResults?(okCount?'Свежих замеров: '+okCount+' из 4.':'Нет подтверждённых замеров.'+(errorsOnly&&phase?' '+phase:'')):'Можно проверить и при выключенном прокси.';
 text('region-probe-status',reason);
 const btn=$('measure-active-route');btn.disabled=!scan||!!scanActionPending;btn.textContent=active?'Отменить проверку':'Проверить все страны';btn.dataset.busy=String(active||scanActionPending==='start');
 if(Number.isFinite(until))scanCheckTimer=setTimeout(drawRegionPings,Math.max(100,until+20));
}
async function handleScan(){
 if(!data?.regionScan||scanActionPending)return;
 const active=data.regionScan.running===true;scanActionPending=active?'cancel':'start';drawRegionPings();
 try{await act(active?'regionScanCancel':'regionScan');await refresh()}
 catch(e){toast(safeError(e,'Не удалось запустить или остановить проверку.'))}
 finally{scanActionPending='';drawRegionPings()}
}
function requestRoutePing(){
 const m=data?.metrics;
 if(!metricVisible()||!metricConnection(m)||pingBusy||m.measuring||m.probeState==='measuring'||pingWait(m)>0)return;
 lastPingRequest=Date.now();pingBusy=true;drawRegionPings();
 act('ping').then(()=>{if(metricVisible()&&!statusAbort)refresh()}).catch(()=>{}).finally(()=>{pingBusy=false;drawRegionPings()});
}
$('measure-active-route').onclick=handleScan;
function updateMetrics(){
 clearTimeout(metricsTimer);
 const m=data?.metrics,enabled=metricConnection(m),visible=metricVisible();
 if(windowMoving||document.hidden)return;
 prop('route-metrics','hidden',page!=='home');
 if(!enabled||!visible){text('elapsed-time','—');text('proxy-ping','—');$('proxy-ping').title='Нет замера активного подключения';drawRegionPings();return}
 const since=Number(m.since);
 const validStart=Number.isFinite(since)&&since>0;
 const nativeElapsed=typeof m.elapsedMs==='number'&&Number.isFinite(m.elapsedMs)&&m.elapsedMs>=0;
 const timeAvailable=validStart&&(nativeElapsed||since<=Date.now());
 const elapsed=timeAvailable?Math.max(0,Math.floor((nativeElapsed?m.elapsedMs+Math.max(0,performance.now()-metricStamp):Date.now()-since)/1000)):0;
 const fmt=n=>String(n).padStart(2,'0');
 text('elapsed-time',timeAvailable?(elapsed>=3600?fmt(Math.floor(elapsed/3600))+':':'')+fmt(Math.floor(elapsed/60)%60)+':'+fmt(elapsed%60):'—');
 if(since!==pingKey){pingKey=since;lastPingRequest=0}
 const source=m.ping,age=source?Date.now()-source.checkedAt:Infinity;
 const authoritative=validStart&&validPing(source)&&source.checkedAt>=since&&age>=0&&age<=120000&&!Object.hasOwn(metricFailures,m.probeState);
 text('proxy-ping',authoritative?Math.round(source.ms)+' мс':'—');
 $('proxy-ping').title=authoritative?'HTTPS-ответ через активное подключение, '+metricTime.format(new Date(source.checkedAt)):pingStatus(m);
 drawRegionPings();
 if(Date.now()-lastPingRequest>=45000)requestRoutePing();
 metricsTimer=setTimeout(updateMetrics,1000);
}
let windowMoving=window.__emberlaneNativePaused===true;
if(windowMoving)document.documentElement.toggleAttribute('data-window-moving',true);
// The numbers lag verified status by a fraction of a second, never lead it.
const reduceProgress=matchMedia('(prefers-reduced-motion: reduce)');
let displayProgress=0,progressGoal=0,progressTimer=0,progressAttempt=false,progressFinishing=false,progressSnap=false,stoppingConnection=false;
function stopProgress(snap=false){
 clearTimeout(progressTimer);progressTimer=0;
 displayProgress=progressGoal=0;progressAttempt=progressFinishing=false;progressSnap=snap;
}
function drawProgress(on){
 prop('progress-box','hidden',!on||displayProgress===0);
 if(on&&displayProgress>0){prop('progress','value',displayProgress);text('progress-text',displayProgress+'%')}
 else text('progress-text','');
}
function advanceProgress(){
 progressTimer=0;
 if(document.hidden||windowMoving||page!=='home'||stoppingConnection){stopProgress(true);return}
 if(displayProgress<progressGoal){
  displayProgress=Math.min(displayProgress+5,progressGoal);drawProgress(true);
  if(displayProgress<progressGoal)progressTimer=setTimeout(advanceProgress,progressFinishing?33:41);
  else if(progressFinishing)progressTimer=setTimeout(advanceProgress,115);
 }else if(progressFinishing){stopProgress();render()}
}
function syncProgress(t,pending,sys){
 const connecting=t.state==='connecting'||pending;
 const visible=page==='home'&&!document.hidden&&!windowMoving&&!stoppingConnection;
 if(!visible){stopProgress(true);return false}
 const reduced=reduceProgress.matches||data?.config?.reduceMotion===true;
 if(connecting||t.state==='bridge'){
  const recovering=progressFinishing;
  if(recovering){clearTimeout(progressTimer);progressTimer=0}
  progressAttempt=true;progressFinishing=false;
  let goal=connecting?Math.max(0,Math.min(95,Math.floor((Number(t.progress)||0)/5)*5)):0;
  if(reduced||progressSnap||displayProgress>goal){clearTimeout(progressTimer);progressTimer=0;displayProgress=goal;progressSnap=false}
  progressGoal=goal;drawProgress(connecting);
  if(displayProgress<goal&&!progressTimer)progressTimer=setTimeout(advanceProgress,41);
  return false;
 }
 if(t.state==='ready'&&sys&&progressAttempt&&!reduced){
  if(!progressFinishing){
   progressFinishing=true;progressGoal=100;
   clearTimeout(progressTimer);progressTimer=setTimeout(advanceProgress,33);
  }
  drawProgress(true);return true
 }
 stopProgress();drawProgress(false);return false;
}
reduceProgress.addEventListener('change',()=>{if(data&&!document.hidden&&!windowMoving)render()});
const busyStates=['bridge','connecting'];function render(){const t=data?.tor;if(!t||windowMoving)return;const busy=busyStates.includes(t.state),failed=t.state==='failed',ready=t.state==='ready',known=['ready','off','failed',...busyStates].includes(t.state),sys=data.proxy?.enabled===true,pending=ready&&data.proxy?.pending===true&&!sys;
 const finishing=syncProgress(t,pending,sys);if(stoppingConnection)drawProgress(false);
 const summary=stoppingConnection?'Отключаем прокси':finishing?'Завершаем подключение':pending?'Включаем прокси':ready?(sys?'Подключено':'Прокси не включён'):failed?'Ошибка':busy?'Подключаемся':t.state==='off'?'Отключено':'Проверяем';
 const heading=stoppingConnection?'Отключаем прокси':finishing?'Завершаем подключение':pending?'Включаем прокси Windows':ready?(sys?'Подключено':'Прокси не включён'):failed?'Не подключились':t.state==='bridge'?'Ищем мост':t.state==='connecting'?'Подключаемся':t.state==='off'?'Прокси выключен':'Проверяем подключение';
 const details=stoppingConnection||finishing||pending?'':ready?(sys?'Сайты и приложения из исключений подключаются напрямую.':plainMessage(data.proxy?.message,'Проверьте настройки прокси Windows.')):failed?plainMessage(t.message,Object.hasOwn(bridgeFailures,t.failure)?bridgeFailures[t.failure]:'Не удалось подключиться. Попробуйте ещё раз.'):t.state==='off'?'Системный прокси Windows не включён.':t.state==='bridge'?'':plainMessage(t.message,'');
 const tone=stoppingConnection||finishing||pending?'busy':ready?(sys?'ready':'error'):failed?'error':busy?'busy':'off';
 const stage=stoppingConnection||finishing||pending?'busy':ready?(sys?'ready':'limited'):busy?'busy':failed?'error':known?'off':'unknown';
 text('short-state',summary);attr('session-chip','data-tone',tone);
 if(page==='home'){
  text('home-title',heading);text('state-note',details);prop('state-note','hidden',!details);

  attr('stage','data-state',stage);const caption=stoppingConnection?'Отключаем':pending?'Отменить':ready?'Отключить':busy?'Отменить':failed?'Повторить':known?'Подключить':'Подождите';text('power-caption',caption);prop('connect','disabled',powerBusy||!known);
  prop('choose-region','disabled',false);
  prop('bridge-shortcut','hidden',!failed);regionRender();
 }else if(page==='prefs'){
  prop('bridge-block','hidden',!failed&&!data.config.bridgeSaved);prop('clear-bridge','hidden',!data.config.bridgeSaved);prop('bridge-source','hidden',!failed);text('bridge-info',data.config.bridgeSaved?'Вставьте до восьми новых строк, чтобы заменить список. Удалите список, чтобы снова выбирать автоматически.':'Вставьте до восьми строк. По одному мосту на строку.');
  text('sys-info',plainMessage(data.proxy?.message,sys?'Прокси Windows включён.':'Прокси Windows не включён.'));text('version-note','Flaryo '+(data.version||''));

 }else if(page==='routes'){
  const r=data.routing||{},app=Number(r.apps)||0,site=Number(r.sites)||0,px=Number(r.proxy)||0,failed=Number(r.errors)||0;
  const line=app+site+px===0?'Новых соединений через Flaryo пока нет.':`Запросы с запуска: напрямую от приложений: ${app}; напрямую по списку сайтов: ${site}; через прокси: ${px}.`+(failed?` Не удалось открыть прямое соединение: ${failed}.`:'');
  const media=Number(r.discordMedia)||0;
  text('route-diag-summary',line+(media>0?' Медиасоединений Discord напрямую: '+media+'.':''));
  if(tab==='sites')listSites();else listApps();
 }
 updateMetrics();syncHybrid();
}
$('connect').onclick=async()=>{
 if(powerBusy||!data)return;
 powerBusy=true;stoppingConnection=['ready',...busyStates].includes(data.tor.state);
 if(stoppingConnection)stopProgress();
 render();
 try{await act(stoppingConnection?'disconnect':'connectBuiltin');await refresh()}
 catch(e){toast(e.message)}
 finally{powerBusy=false;stoppingConnection=false;if(data)render()}
};
function offline(){
 stopProgress();clearTimeout(metricsTimer);prop('route-metrics','hidden',true);
 if(data===null&&$('short-state').textContent==='Нет ответа')return;
 data=null;lastRegion='';text('short-state','Нет ответа');text('home-title','Flaryo недоступен');text('state-note','Нет ответа от фонового процесса.');
 prop('state-note','hidden',false);attr('session-chip','data-tone','error');attr('stage','data-state','unknown');text('power-caption','Недоступно');
 prop('connect','disabled',true);prop('choose-region','disabled',true);prop('progress-box','hidden',true);prop('bridge-shortcut','hidden',true);text('sys-info','Нет связи с Flaryo.');
 if(page==='routes'){listSites();listApps()}
 syncOffline();
}
function scheduleStatus(){
 clearTimeout(pollTimer);if(document.hidden||windowMoving)return;
 const cold=!document.hasFocus(),busy=busyStates.includes(data?.tor?.state);
 const pending=data?.tor?.state==='ready'&&data?.proxy?.pending===true&&!data.proxy.enabled;
 const scanning=!!data?.regionScan?.running&&$('region-dialog').open;
 const delay=data?.update?.state==='checking'?1250:scanning?700:cold?12000:pending?250:busy?450:page==='home'&&data?.metrics?.measuring?1050:page==='routes'?2600:6500;
 pollTimer=setTimeout(refresh,delay);
}
async function refresh(){
 if(document.hidden||windowMoving)return;
 clearTimeout(pollTimer);statusAbort?.abort();const controller=new AbortController();statusAbort=controller;const epoch=++statusN;
 try{const result=await api('status',undefined,false,controller);if(epoch!==statusN)return;if(!result?.tor||!result?.config)throw Error('Некорректный статус.');data=result;metricStamp=performance.now();render()}
 catch(e){if(epoch===statusN)offline()}
 finally{if(epoch===statusN){statusAbort=null;scheduleStatus()}}
}
window.emberlaneSetMoving=on=>{
 on=on===true;if(windowMoving===on)return;
 windowMoving=on;if(on)clearTimeout(metricsTimer);document.documentElement.toggleAttribute('data-window-moving',on);
 if(on){
  stopProgress(true);clearTimeout(pollTimer);statusN++;statusAbort?.abort();statusAbort=null;pauseApps();
 }else if(!document.hidden){
  render();refresh();if(appView()){if(!appsFetched)queueAppLoad();else queuePageIcons()}
 }
};
document.addEventListener('visibilitychange',()=>{
 clearTimeout(pollTimer);
 if(document.hidden){clearTimeout(metricsTimer);stopProgress(true);statusN++;statusAbort?.abort();statusAbort=null;pauseApps();return}
 refresh();if(appView())queueAppLoad(24,true);
});
window.addEventListener('focus',()=>{if(!document.hidden&&!statusAbort)refresh()});
window.addEventListener('blur',scheduleStatus);
refresh();



// Flaryo desktop chrome. Every connection, region and rule action goes through the native API.
const availableTheme=v=>['light','dark','system','graphite','fog','midnight','terminal'].includes(v)?v:'system';
const systemTheme=matchMedia('(prefers-color-scheme: dark)');
let requestedTheme='system',reduceLocal=false,appearancePending=false,browserPending=false,startupPending=false,settingsFetched=false,prefsFetchID=0;
let welcomeOpenOnce=false,introStep=0,introChoice='apps',introBusy=false;
const themeNames={system:'Системная',dark:'Тёмная',light:'Светлая',graphite:'Графитовая',fog:'Мягкая светлая',midnight:'Полуночная',terminal:'Терминальная'};
let previewAppearance=null,nativeThemeNext=null,nativeThemeWorking=false;
function paintTheme(v){document.documentElement.dataset.theme=v==='system'?(systemTheme.matches?'dark':'light'):v}
function queueNativeTheme(v){nativeThemeNext=v;if(nativeThemeWorking||window.__emberlaneShapeEvents!==true)return;nativeThemeWorking=true;void(async()=>{try{while(nativeThemeNext!==null){const next=nativeThemeNext;nativeThemeNext=null;await act('themePreview',{theme:next}).catch(()=>{})}}finally{nativeThemeWorking=false}})()}
function applyAppearance(theme,motion){
 requestedTheme=availableTheme(theme);reduceLocal=motion===true;
 paintTheme(previewAppearance||requestedTheme);
 document.documentElement.toggleAttribute('data-reduced',reduceLocal);
 all('[data-theme-choice]').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.themeChoice===requestedTheme)));
 text('current-theme',themeNames[requestedTheme]);$('open-themes')?.querySelector('.theme-current-swatch')?.setAttribute('data-swatch',requestedTheme);
 $('reduced').setAttribute('aria-checked',String(reduceLocal));
}
function previewChosenTheme(v){if(!$('theme-dialog').open)return;previewAppearance=availableTheme(v);paintTheme(previewAppearance);all('[data-theme-choice]').forEach(b=>b.classList.toggle('previewed',b.dataset.themeChoice===previewAppearance));queueNativeTheme(previewAppearance)}
function restoreThemePreview(){previewAppearance=null;paintTheme(requestedTheme);all('[data-theme-choice]').forEach(b=>b.classList.remove('previewed'));queueNativeTheme(requestedTheme)}
systemTheme.addEventListener('change',()=>applyAppearance(requestedTheme,reduceLocal));
applyAppearance('system',false);
let atlasKey='',atlasFrame=0,atlasBuilt=false;
function equipAtlas(){
 if(atlasBuilt)return;atlasBuilt=true;
 const svg=document.querySelector('svg.world');
 for(const [iso,path] of Object.entries(atlasDetails)){
  const existing=svg.querySelector('[data-iso="'+iso+'"]');
  if(existing){existing.setAttribute('d',path);continue}
  const p=document.createElementNS('http://www.w3.org/2000/svg','path');p.setAttribute('class','land');p.setAttribute('data-detail-extra',iso);p.setAttribute('d',path);svg.insertBefore(p,svg.querySelector('.world-place'));
 }
}
// Keep one finite camera and one animation callback. No network or re-render during pan/zoom.
const mapSvg=document.querySelector('svg.world'),labelLayer=document.querySelector('.map-callout');
const labelName=labelLayer.querySelector('text'),labelLeader=labelLayer.querySelector('path'),labelPin=labelLayer.querySelector('circle');
const mapPoints={ca:[173.72,48.47,-35,48],nl:[317.64,59.52,-46,49],de:[325.18,61.22,42,56],fi:[343.26,40.38,45,50]};
const clamp=(n,min,max)=>Math.min(max,Math.max(min,n));
const fullCam=[0,0,620,315];let viewCam=fullCam.slice(),wantCam=fullCam.slice(),mapMode='world',mapCode='',dragMap=null,lastMapFrame=0,skipMapClickUntil=0,labelState='';
function boundsCam(box){
 const width=clamp(box[2],4.65,620),height=width*315/620;
 return [clamp(box[0],-.18*width,620-.82*width),clamp(box[1],-.18*height,315-.82*height),width,height];
}
function updateMapLabel(){
 const frame=mapPoints[mapCode],label=regions.find(x=>x[0]===mapCode)?.[1]||'';
 if(!frame||!label){labelLayer.style.opacity='0';labelState='';return}
 const ax=(frame[0]-viewCam[0])*620/viewCam[2],ay=(frame[1]-viewCam[1])*315/viewCam[3];
 if(ax<2||ay<2||ax>618||ay>313){labelLayer.style.opacity='0';labelState='';return}
 const tw=label.length*10.2,sgn=(ax>310?1:-1);
 // Close coastal labels try their preferred side, then mirror at the viewport edge.
 let dx=frame[2]<0?-1:1;if(dx<0&&ax<tw+45)dx=1;else if(dx>0&&ax>620-tw-45)dx=-1;
 const tx=clamp(ax+dx*Math.abs(frame[2])*.76,dx<0?tw+7:7,dx<0?613:613-tw),ty=clamp(ay+(ay<204?frame[3]*.75:-33),23,294);
 const near=tx-dx*4,el=near-dx*14,textAnchor=dx<0?'end':'start';
 labelPin.setAttribute('cx',ax.toFixed(2));labelPin.setAttribute('cy',ay.toFixed(2));
 labelLeader.setAttribute('d','M'+ax.toFixed(2)+' '+ay.toFixed(2)+'L'+el.toFixed(2)+' '+(ty-6).toFixed(2)+'H'+near.toFixed(2));
 labelName.setAttribute('x',tx.toFixed(2));labelName.setAttribute('y',ty.toFixed(2));labelName.setAttribute('text-anchor',textAnchor);
 if(labelState!==mapCode){labelName.textContent=label.toLocaleUpperCase('ru-RU');labelState=mapCode}
 labelLayer.style.opacity='1';
}
function writeMap(){
 mapSvg.setAttribute('viewBox',viewCam.map(x=>Math.round(x*10000)/10000).join(' '));updateMapLabel();
 const nearHome=Math.abs(viewCam[2]-620)<.03&&Math.abs(viewCam[0])<.05&&Math.abs(viewCam[1])<.05;
 $('atlas-reset').disabled=nearHome;$('atlas-zoom-out').disabled=viewCam[2]>619.95;$('atlas-zoom-in').disabled=viewCam[2]<4.66;
}
function driveMap(fast=false){
 if(atlasFrame)return;
 const tick=now=>{atlasFrame=0;if(!$('region-dialog').open)return;
  const diff=Math.max(...viewCam.map((v,i)=>Math.abs(v-wantCam[i]))),dt=clamp(now-(lastMapFrame||now-16.67),1,64);lastMapFrame=now;
  if(fast||dragMap?.panning||reduceLocal||reduceProgress.matches||diff<Math.max(.003,wantCam[2]*.00012)){viewCam=wantCam.slice();writeMap();return}
  const t=1-Math.exp(-dt/58),ow=viewCam[2],nw=ow*Math.pow(wantCam[2]/ow,t),nh=nw*315/620;
  const cx=viewCam[0]+ow/2,cy=viewCam[1]+viewCam[3]/2,tx=wantCam[0]+wantCam[2]/2,ty=wantCam[1]+wantCam[3]/2;
  viewCam=[cx+(tx-cx)*t-nw/2,cy+(ty-cy)*t-nh/2,nw,nh];writeMap();atlasFrame=requestAnimationFrame(tick);
 };atlasFrame=requestAnimationFrame(tick);
}
function setCam(box,mode='free',snap=false){mapMode=mode;wantCam=boundsCam(box);driveMap(snap)}
function reframe(factor,rx=.5,ry=.5){
 const m=wantCam,nw=clamp(m[2]*factor,4.65,620),nh=nw*315/620;
 setCam([m[0]+(m[2]-nw)*rx,m[1]+(m[3]-nh)*ry,nw,nh]);
}
function drawAtlas(code){
 if(!$('region-dialog').open)return;equipAtlas();
 $('atlas-overview').hidden=!Object.hasOwn(atlasCamera,code);
 if(code!==mapCode){mapCode=code;setCam(fullCam,'world',!atlasKey);updateMapLabel()}
 if(!atlasKey){atlasKey='world';mapSvg.classList.remove('focused');mapSvg.closest('.atlas-pane').classList.remove('zoom-mode');writeMap()}
}
$('atlas-overview').onclick=()=>{if(Object.hasOwn(atlasCamera,mapCode))setCam(atlasCamera[mapCode],'country')};
$('atlas-reset').onclick=()=>setCam(fullCam,'world');$('atlas-zoom-in').onclick=()=>reframe(1/1.55);$('atlas-zoom-out').onclick=()=>reframe(1.55);
mapSvg.addEventListener('wheel',e=>{
 if(!$('region-dialog').open)return;e.preventDefault();const r=mapSvg.getBoundingClientRect(),rx=clamp((e.clientX-r.left)/r.width,0,1),ry=clamp((e.clientY-r.top)/r.height,0,1);
 const delta=clamp(e.deltaY*(e.deltaMode===1?16:e.deltaMode===2?250:1),-240,240);if(delta)reframe(Math.exp(delta*.0026),rx,ry);
},{passive:false});
mapSvg.addEventListener('pointerdown',e=>{
 if(!e.isPrimary||e.button!==0)return;mapSvg.focus({preventScroll:true});const r=mapSvg.getBoundingClientRect();
 dragMap={id:e.pointerId,x:e.clientX,y:e.clientY,base:viewCam.slice(),w:r.width,h:r.height,panning:false};
});
mapSvg.addEventListener('pointermove',e=>{
 if(!dragMap||dragMap.id!==e.pointerId)return;const d=dragMap,dx=e.clientX-d.x,dy=e.clientY-d.y;
 if(!d.panning){if(Math.abs(dx)+Math.abs(dy)<4)return;d.panning=true;mapSvg.setPointerCapture(e.pointerId);mapSvg.classList.add('is-panning')}
 e.preventDefault();const box=d.base;setCam([box[0]-dx*box[2]/d.w,box[1]-dy*box[3]/d.h,box[2],box[3]],'free',true);
});
function releaseMap(e){if(!dragMap||dragMap.id!==e.pointerId)return;const moved=dragMap.panning;dragMap=null;if(moved)skipMapClickUntil=performance.now()+250;mapSvg.classList.remove('is-panning');if(mapSvg.hasPointerCapture(e.pointerId))mapSvg.releasePointerCapture(e.pointerId)}
mapSvg.addEventListener('pointerup',releaseMap);mapSvg.addEventListener('pointercancel',releaseMap);mapSvg.addEventListener('lostpointercapture',releaseMap);
mapSvg.addEventListener('pointerleave',e=>{if(dragMap&&!dragMap.panning)releaseMap(e)});
mapSvg.addEventListener('click',e=>{if(performance.now()<skipMapClickUntil){e.preventDefault();e.stopImmediatePropagation()}},true);
mapSvg.addEventListener('keydown',e=>{
 if(e.ctrlKey||e.altKey||e.metaKey)return;const m=wantCam;
 if(e.key==='+'||e.key==='=')reframe(1/1.5);else if(e.key==='-'||e.key==='_')reframe(1.5);
 else if(e.key==='Home'||e.key==='0')setCam(fullCam,'world');
 else if(['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key))setCam([m[0]+({'ArrowLeft':-.13,'ArrowRight':.13}[e.key]||0)*m[2],m[1]+({'ArrowUp':-.13,'ArrowDown':.13}[e.key]||0)*m[3],m[2],m[3]]);
 else return;e.preventDefault();
});
$('region-done').onclick=()=>$('region-dialog').close();
$('region-dialog').addEventListener('close',()=>{cancelAnimationFrame(atlasFrame);atlasFrame=0;atlasKey='';mapCode='';mapMode='world';dragMap=null;viewCam=fullCam.slice();wantCam=fullCam.slice();mapSvg.classList.remove('is-panning')});
function syncMap(){
 const selected=(data?.config?.region||'auto'),display=regions.find(x=>x[0]===selected)?.[1]||'Автоматически';
 text('map-name',display);drawAtlas(selected);
 all('[data-land]').forEach(p=>p.classList.toggle('is-selected',p.dataset.land===selected));
 all('[data-dot]').forEach(p=>p.classList.toggle('is-selected',p.dataset.dot===selected));
 all('[data-map-code]').forEach(b=>{
  b.disabled=regionPending||!data;b.setAttribute('aria-pressed',String(b.dataset.mapCode===selected));
 });
}
all('[data-map-code]').forEach(b=>{b.onclick=()=>{if(regionPending||!data)return;const row=regionButtons.find(r=>r.dataset.region===b.dataset.mapCode);if(row&&!row.disabled)row.click()}});
all('svg.world [data-land]').forEach(country=>country.addEventListener('click',()=>{if(!data||regionPending)return;regionButtons.find(row=>row.dataset.region===country.dataset.land)?.click()}));
function showRegion(){
 if(!data)return;initRegions();markRegion();dialogOpen('region-dialog',regionButtons.find(x=>x.getAttribute('aria-pressed')==='true'));drawRegionPings();updateMetrics();syncMap();
}
$('choose-region').onclick=showRegion;$('line-region').onclick=showRegion;
$('line-action').onclick=()=>{if(!powerBusy&&data)void $('connect').onclick()};
$('quick-prefs').onclick=()=>navigate('prefs');
hydrate(document.querySelector('.topbar'));hydrate($('connection-line'));
function pullPreferences(){
 const my=++prefsFetchID;$('startup').disabled=true;settingsFetched=true;
 void api('preferences').then(info=>{if(my!==prefsFetchID||page!=='prefs')return;$('startup').setAttribute('aria-checked',String(info.startupEnabled===true));$('startup').disabled=!info.startupSupported||startupPending;
  $('startup').title=info.startupSupported?'':'Windows не удалось прочитать настройку автозапуска';
 }).catch(()=>{if(my===prefsFetchID){$('startup').disabled=true;$('startup').title='Автозапуск недоступен';}});
}
const rootUI=document.documentElement;
const isSetupEntry=new URLSearchParams(location.search).get('setup')==='1';
let setupStartup=null,setupStartupGen=0,setupInitialBusy=false,setupSaving='',iconsSaving=false;
// Declared preset websites never cause a network lookup in the wizard. Only available, installed
// native rows are offered as applications, and nothing is routed until the explicit final action.
const presetCatalog=[
 {key:'ru',title:'Российские сервисы',app:[['MAX.exe','MAX'],['VK Messenger.exe','VK Мессенджер'],['yandex.exe','Яндекс Браузер']],sites:[['MAX','*.max.ru'],['ВКонтакте','*.vk.com'],['Яндекс','*.yandex.ru'],['Госуслуги','*.gosuslugi.ru']]},
 {key:'chat',title:'Общение',app:[['Discord.exe','Discord'],['DiscordPTB.exe','Discord PTB'],['DiscordCanary.exe','Discord Canary'],['Telegram.exe','Telegram Desktop']],sites:[['Discord','*.discord.com'],['Приглашения Discord','*.discord.gg'],['Telegram','*.telegram.org'],['Ссылки Telegram','*.t.me']]},
 {key:'ai',title:'ИИ-сервисы',app:[['ChatGPT.exe','ChatGPT']],sites:[['ChatGPT','*.chatgpt.com'],['OpenAI','*.openai.com']]},
 {key:'games',title:'Игры',app:[['cs2.exe','Counter-Strike 2'],['Steam.exe','Steam'],['FACEIT.exe','FACEIT']],sites:[['FACEIT: сайт и поддомены',faceitWebHosts[0]],['FACEIT: интерфейс',faceitWebHosts[1]],['FACEIT: изображения',faceitWebHosts[2]],['Магазин Steam','*.steampowered.com'],['Сообщество Steam','*.steamcommunity.com']]}
];
let presetTab='apps',presetOpened='',presetGen=0,presetRows=new Map(),draftPaths=new Set(),draftHosts=new Set(),setupDraft=null;
function setupCovered(domain){const base=domain.replace(/^\*\./,'');return (data?.config.rules||[]).some(r=>r.subdomains&&(base===r.host||base.endsWith('.'+r.host))||r.host===base&&!domain.startsWith('*.'))}
function alreadyApp(row){const aliases=[row.path,...(row.aliases||[])].map(x=>x.toLowerCase());return (data?.config.directApps||[]).some(path=>aliases.includes(path.toLowerCase()))}
function updatePresetCounters(){text('preset-total','Выбрано: '+(draftHosts.size+draftPaths.size));}
function resetPresetDraft(){
 presetGen++;presetTab='apps';presetOpened='';presetRows=new Map();draftHosts=new Set();draftPaths=new Set();
 const cfg=data.config;setupDraft={theme:availableTheme(cfg.theme),motion:cfg.reduceMotion===true,browser:cfg.browserButton!==false,search:typeof cfg.searchDirectEnabled==='boolean'?cfg.searchDirectEnabled:null,region:cfg.region||'auto',startup:null};
}
async function getPresetApps(group,retry=false){
 if(presetRows.has(group.key)&&!retry)return;
 const epoch=presetGen,previous=presetRows.get(group.key);presetRows.set(group.key,{pending:true,items:previous?.items||[]});renderPresets();
 try{
  const out=new Map();let pending=false,iconsPending=false;
  await Promise.all(group.app.map(async ([exe,label])=>{
   const page=await api('apps?'+new URLSearchParams({installed:'1',q:exe,icons:'1',limit:'25'}));
   pending||=!!page.loading;iconsPending||=!!page.iconsPending;
   for(const a of Array.isArray(page.apps)?page.apps:[]){
    if(typeof a.path!=='string'||a.path.split(String.fromCharCode(92)).at(-1)?.toLowerCase()!==exe.toLowerCase())continue;
    const path=a.path.toLowerCase();if(!out.has(path))out.set(path,{path:a.path,label,icon:safeImg(a.icon),aliases:Array.isArray(a.aliases)?a.aliases.filter(x=>typeof x==='string'):[]});
   }
  }));
  if(presetGen!==epoch)return;
  const attempts=(previous?.attempts||0)+1;
  presetRows.set(group.key,{pending,items:[...out.values()].sort((a,b)=>appOrder.compare(a.label,b.label)),attempts,failed:false});
  if((pending&&attempts<7||iconsPending&&attempts<2)&&$('welcome').open)setTimeout(()=>{if(presetGen===epoch&&$('welcome').open)void getPresetApps(group,true)},800);
  else if(pending)presetRows.get(group.key).failed=true;
 }catch{if(presetGen!==epoch)return;presetRows.set(group.key,{pending:false,items:[],failed:true})}
 if(presetOpened===group.key&&presetTab==='apps'&&introStep===2&&$('welcome').open&&!introBusy)renderPresets();
}
function presetCheck(item,isSite){
 const row=make('label','preset-item'),box=make('input'),mark=make('span','preset-mark'),body=make('span','preset-item-copy'),label=make('strong','',item.label),desc=make('small'),source=isSite?item.host:item.path;
 const existing=isSite?setupCovered(source):alreadyApp(item);const set=isSite?draftHosts:draftPaths;
 box.type='checkbox';box.value=source;box.checked=existing||set.has(source);box.disabled=existing||introBusy;box.setAttribute('aria-label',item.label+' · '+source);box.dataset.presetKind=isSite?'site':'app';
 mark.setAttribute('aria-hidden','true');mark.textContent=(Array.from(item.label)[0]||'·').toUpperCase();
 if(!isSite&&item.icon){const im=make('img');im.alt='';im.src=item.icon;im.onload=()=>{mark.replaceChildren(im)}}
 else if(isSite&&existing&&iconHost(source)){
   const im=make('img');im.alt='';im.onload=()=>mark.replaceChildren(im);im.src='api/site-icon?host='+encodeURIComponent(iconHost(source))+'&v='+encodeURIComponent(data.siteIconRev||0);
 }
 desc.textContent=(existing?'Уже напрямую · ':'')+source;desc.title=source;
 box.onchange=()=>{if(existing||introBusy)return;if(box.checked)set.add(source);else set.delete(source);updatePresetCounters()};
 body.append(label,desc);row.append(box,mark,body);return row;
}
function renderPresets(){
 const frame=$('setup-presets');if(!frame)return;
 const preserved=frame.scrollTop,hadFocus=frame.contains(document.activeElement),keyF=document.activeElement?.dataset?.presetGroup||'',vF=document.activeElement?.value||'';
 for(const b of all('[data-preset-tab]')){const active=b.dataset.presetTab===presetTab;b.setAttribute('aria-selected',String(active));b.tabIndex=active?0:-1}
 frame.setAttribute('aria-labelledby','preset-'+presetTab+'-tab');const tree=document.createDocumentFragment();
 for(const group of presetCatalog){
  const section=make('section','preset-group'),head=make('button','preset-group-title'),name=make('strong','',group.title),end=make('span','preset-caret'),items=make('div','preset-items');
  const opened=presetOpened===group.key;head.type='button';head.dataset.presetGroup=group.key;head.setAttribute('aria-expanded',String(opened));head.setAttribute('aria-controls','preset-pane-'+group.key);items.id='preset-pane-'+group.key;items.hidden=!opened;end.innerHTML=icon('chevron');
  head.append(name,end);head.onclick=()=>{if(introBusy)return;presetOpened=opened?'':group.key;renderPresets();if(!opened&&presetTab==='apps')void getPresetApps(group)};
  if(opened&&presetTab==='sites'){for(const [label,host] of group.sites)items.append(presetCheck({label,host},true))}
  if(opened&&presetTab==='apps'){
   const g=presetRows.get(group.key);
   if(!g||g.pending&&!g.items.length&&!g.failed)items.append(make('p','preset-empty','Сверяем с программами на этом компьютере…'));
   if(g?.items?.length)for(const item of g.items)items.append(presetCheck(item,false));
   if(g?.failed&&!g.items.length){const again=make('button','preset-retry','Повторить поиск');again.type='button';again.onclick=()=>void getPresetApps(group,true);items.append(make('p','preset-empty','Не удалось проверить установленные программы.'),again)}
   else if(g&&!g.pending&&!g.items.length)items.append(make('p','preset-empty','Подходящие программы на этом компьютере не найдены.'));
  }
  section.append(head,items);tree.append(section);
 }
 frame.replaceChildren(tree);frame.scrollTop=preserved;updatePresetCounters();
 if(hadFocus){const old=keyF?all('#setup-presets [data-preset-group]').find(b=>b.dataset.presetGroup===keyF):vF?all('#setup-presets input').find(b=>b.value===vF):null;if(old)old.focus({preventScroll:true})}
}
for(const b of all('[data-preset-tab]')){
 b.onclick=()=>{if(introBusy)return;presetTab=b.dataset.presetTab;presetOpened='';renderPresets();$('setup-presets').scrollTop=0};
 b.onkeydown=e=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key)){e.preventDefault();const k=e.key==='Home'?'apps':e.key==='End'?'sites':presetTab==='apps'?'sites':'apps';const tab=$('preset-'+k+'-tab');tab.click();tab.focus()}}
}
async function commitSetupDraft(){
 const d=setupDraft,c=data.config;
 if(draftPaths.size||draftHosts.size)await act('applySetupRoutes',{paths:[...draftPaths],hosts:[...draftHosts]});
 if(d.theme!==availableTheme(c.theme)||d.motion!==(c.reduceMotion===true))await act('appearance',{theme:d.theme,reduceMotion:d.motion});
 if(d.search!==null&&d.search!==c.searchDirectEnabled)await act('searchDirect',{enabled:d.search});
 if(d.browser!==(c.browserButton!==false))await act('browserButton',{enabled:d.browser});
 if(setupStartup?.startupSupported&&d.startup!==null&&d.startup!==setupStartup.startupEnabled)await act('startup',{enabled:d.startup});
 if(d.region!==(c.region||'auto'))await act('region',{region:d.region});
}
function syncSetupTheme(){
 const blocked=introBusy||!!setupSaving||appearancePending;
 const ss=$('setup-search-direct');ss.checked=setupDraft?.search===true;ss.disabled=blocked||typeof setupDraft?.search!=='boolean';
 all('[data-setup-theme]').forEach(b=>{b.setAttribute('aria-pressed',String(b.dataset.setupTheme===requestedTheme));b.disabled=blocked});
 $('setup-motion').disabled=blocked;$('setup-motion').setAttribute('aria-checked',String(reduceLocal));
 $('setup-browser').disabled=blocked;$('setup-browser').setAttribute('aria-checked',String(setupDraft?.browser??(data?.config?.browserButton!==false)));
 $('setup-startup').disabled=blocked||setupInitialBusy||!setupStartup?.startupSupported;$('setup-startup').setAttribute('aria-checked',String(setupDraft?.startup??(setupStartup?.startupEnabled===true)));
 $('setup-region').disabled=blocked;if(document.activeElement!==$('setup-region')&&!setupSaving)$('setup-region').value=setupDraft?.region||data?.config?.region||'auto';
 $('welcome-back').disabled=$('welcome-next').disabled=$('welcome-skip').disabled=blocked;
}
async function initSetupStartup(){
 const id=++setupStartupGen;setupInitialBusy=true;syncSetupTheme();
 try{const info=await api('preferences');if(id===setupStartupGen)setupStartup=info}
 catch{if(id===setupStartupGen)setupStartup=null}
 finally{if(id===setupStartupGen){setupInitialBusy=false;syncSetupTheme();$('setup-startup').title=setupStartup?.startupSupported?'':'Автозапуск недоступен';}}
}
function drawIntro(){
 const dlg=$('welcome');dlg.dataset.step=String(introStep+1);
 const heads=['Оформление','Поведение в Windows','Что пойдёт напрямую?'],copy=['Выбери тему и настрой движение интерфейса.','Реши, как приложение запускается и что показывает в браузере.','Поиск уже настроен отдельно. Дополнительные программы и сайты ниже пойдут без прокси, только если их отметить.'];
 text('welcome-step',(introStep+1)+' из 3');text('welcome-title',heads[introStep]);text('welcome-copy',copy[introStep]);
 prop('welcome-theme','hidden',introStep!==0);prop('welcome-windows','hidden',introStep!==1);prop('welcome-final','hidden',introStep!==2);prop('welcome-back','hidden',introStep===0);
 if(introStep===2)renderPresets();text('welcome-next',introStep===2?'Готово':'Далее');text('welcome-skip','Пропустить');
 all('[data-intro]').forEach(b=>b.setAttribute('aria-pressed',String(b.dataset.intro===introChoice)));syncSetupTheme();
}
function showWelcome(revisit=false){
 if($('welcome').open||!data)return;welcomeOpenOnce=true;introStep=0;introChoice='home';setupStartup=null;resetPresetDraft();
 rootUI.setAttribute('data-wizard','');rootUI.removeAttribute('data-ui-boot');drawIntro();
 hydrate($('welcome'));dialogOpen('welcome',$('welcome-next'));
 if(revisit)void act('setupWindow',{enabled:true}).catch(e=>toast(safeError(e,'Не удалось изменить размер окна.')));
 void initSetupStartup();
}
function setupWait(ms){return new Promise(r=>setTimeout(r,Math.max(0,ms)))}
async function finishWelcome(commit){
 if(introBusy||appearancePending||setupSaving||!data)return;introBusy=true;syncSetupTheme();
 try{if(commit)await commitSetupDraft();else applyAppearance(data.config.theme,data.config.reduceMotion)}
 catch(e){introBusy=false;syncSetupTheme();toast(safeError(e,'Не удалось применить настройки. Выбор сохранён в мастере.'));return}
 const animated=!reduceLocal&&!reduceProgress.matches,t=performance.now(),nativeEvents=window.__emberlaneShapeEvents===true;
 let completeShape=()=>{},alarm=0;
 const nativeSettled=new Promise(resolve=>{completeShape=e=>{if(e&&e.detail?.compact!==false)return;clearTimeout(alarm);window.removeEventListener('emberlane:shape',completeShape);resolve()};if(nativeEvents){window.addEventListener('emberlane:shape',completeShape);alarm=setTimeout(completeShape,animated?750:130)}else resolve()});
 try{
  await act('welcomeDone');rootUI.setAttribute('data-setup-finishing','');
  if(nativeEvents)await nativeSettled;else if(animated)await setupWait(365-(performance.now()-t));
  // The OS confirms this very HWND reached full size before the rail is rendered.
  if(data?.config)data.config.welcomeDone=true;
  navigate('home',false);
  rootUI.setAttribute('data-setup-underlay','');
  if(animated)await setupWait(185);
  if(isSetupEntry){const u=new URL(location.href);u.searchParams.delete('setup');try{history.replaceState(null,'',u.href)}catch{}}
  $('welcome').close();presetGen++;setupDraft=null;for(const key of ['data-wizard','data-ui-boot','data-setup-finishing','data-setup-underlay'])rootUI.removeAttribute(key);
  $(''+page+'-title')?.focus({preventScroll:true});await refresh();
 }catch(e){rootUI.removeAttribute('data-setup-finishing');rootUI.removeAttribute('data-setup-underlay');toast(safeError(e,'Не удалось сохранить настройку. Попробуй ещё раз.'))}
 finally{completeShape();introBusy=false;syncSetupTheme();}
}
$('setup-search-direct').onchange=()=>{if(setupDraft)setupDraft.search=$('setup-search-direct').checked};
$('setup-motion').onclick=()=>{setupDraft.motion=!setupDraft.motion;applyAppearance(setupDraft.theme,setupDraft.motion);syncSetupTheme()};
$('setup-browser').onclick=()=>{setupDraft.browser=!setupDraft.browser;syncSetupTheme()};
$('setup-startup').onclick=()=>{if(setupStartup?.startupSupported){setupDraft.startup=!(setupDraft.startup??setupStartup.startupEnabled);syncSetupTheme()}};
$('setup-region').onchange=()=>{setupDraft.region=$('setup-region').value;syncSetupTheme()};
$('welcome-next').onclick=()=>{if(introStep<2){introStep++;drawIntro();$('welcome-title').focus({preventScroll:true})}else void finishWelcome(true)};
$('welcome-back').onclick=()=>{if(introStep>0){introStep--;drawIntro();$('welcome-title').focus({preventScroll:true})}};
$('welcome-skip').onclick=()=>finishWelcome(false);
$('welcome').addEventListener('cancel',e=>{e.preventDefault();void finishWelcome(false)});
all('[data-intro]').forEach(b=>b.onclick=()=>{introChoice=b.dataset.intro;drawIntro()});
all('[data-setup-theme]').forEach(b=>b.onclick=()=>{if(!introBusy&&!appearancePending){setupDraft.theme=b.dataset.setupTheme;applyAppearance(setupDraft.theme,setupDraft.motion);syncSetupTheme()}});
$('revisit-welcome').onclick=()=>showWelcome(true);

$('pref-check').onclick=async()=>{if($('pref-check').disabled)return;$('pref-check').disabled=true;await refresh();if(page==='prefs'&&data)pullPreferences();toast(data?'Статус обновлён.':'Нет связи с фоновым процессом.');$('pref-check').disabled=false};
async function changeAppearance(theme,motion){
 if(!data||appearancePending)return;appearancePending=true;
 const was=availableTheme(data.config.theme),oldMotion=data.config.reduceMotion===true;applyAppearance(theme,motion);
 try{await act('appearance',{theme,reduceMotion:motion});await refresh()}
 catch(e){restoreThemePreview();applyAppearance(was,oldMotion);queueNativeTheme(was);toast(safeError(e,'Не удалось сохранить оформление.'))}
 finally{appearancePending=false;if(data){applyAppearance(data.config.theme,data.config.reduceMotion);queueNativeTheme(requestedTheme)}}
}
$('open-themes').onclick=()=>dialogOpen('theme-dialog');
$('theme-dialog').addEventListener('close',()=>restoreThemePreview());
all('[data-theme-choice]').forEach(b=>{
 b.addEventListener('pointerenter',()=>previewChosenTheme(b.dataset.themeChoice));b.addEventListener('pointerleave',()=>restoreThemePreview());b.addEventListener('focus',()=>previewChosenTheme(b.dataset.themeChoice));b.addEventListener('blur',()=>restoreThemePreview());
 b.onclick=async()=>{const chosen=b.dataset.themeChoice;previewAppearance=null;requestedTheme=chosen;$('theme-dialog').close();await changeAppearance(chosen,reduceLocal)}
});
$('reduced').onclick=()=>changeAppearance(requestedTheme,!reduceLocal);
$('browser-button').onclick=async()=>{if(browserPending||!data)return;browserPending=true;$('browser-button').disabled=true;
 try{await act('browserButton',{enabled:data.config.browserButton===false});await refresh()}catch(e){toast(safeError(e,'Не удалось изменить настройку кнопки.'))}
 finally{browserPending=false;$('browser-button').disabled=!data}};
$('startup').onclick=async()=>{if(startupPending||!data||$('startup').disabled)return;startupPending=true;$('startup').disabled=true;
 try{await act('startup',{enabled:$('startup').getAttribute('aria-checked')!=='true'})}catch(e){toast(safeError(e,'Не удалось изменить автозапуск.'))}
 finally{startupPending=false;pullPreferences()}};
window.addEventListener('focus',()=>{if(page==='prefs'&&data)pullPreferences()});
let searchDirectBusy=false,lastSearchHosts='';
function syncSearchPreset(){
 const enabled=data?.config?.searchDirectEnabled,available=typeof enabled==='boolean',hosts=Array.isArray(data?.searchDirectHosts)?data.searchDirectHosts.filter(v=>typeof v==='string'&&v.length<254):[],sig=JSON.stringify(hosts);
 for(const b of all('[data-search-direct]')){b.disabled=searchDirectBusy||!available;b.setAttribute('aria-checked',String(enabled===true))}
 if(lastSearchHosts!==sig){lastSearchHosts=sig;for(const area of all('[data-search-hosts]')){
  area.replaceChildren(...(hosts.length?hosts.map(h=>make('code','',h)):[make('span','','Список адресов пока недоступен.')]));
 }}
}
for(const b of all('[data-search-direct]'))b.onclick=async()=>{if(searchDirectBusy||typeof data?.config?.searchDirectEnabled!=='boolean')return;searchDirectBusy=true;syncSearchPreset();
 try{await act('searchDirect',{enabled:!data.config.searchDirectEnabled});await refresh()}
 catch(e){toast(safeError(e,'Не удалось изменить правило для поиска.'))}finally{searchDirectBusy=false;syncSearchPreset()}};
function syncHybrid(){
 if(!data)return;window.emberlaneSyncUpdates?.(data);syncSiteIconVisibility();syncSearchPreset();
 if(!appearancePending){if($('welcome').open&&setupDraft&&!introBusy)applyAppearance(setupDraft.theme,setupDraft.motion);else if(!$('welcome').open)applyAppearance(data.config.theme,data.config.reduceMotion);}
 if(page==='prefs'){if(!settingsFetched)pullPreferences()}else{if(settingsFetched)prefsFetchID++;settingsFetched=false}
 $('browser-button').setAttribute('aria-checked',String(data.config.browserButton!==false));$('browser-button').disabled=browserPending;
 text('line-state',$('short-state').textContent);const active=data.tor?.state==='ready',transition=busyStates.includes(data.tor?.state),known=['ready','off','failed',...busyStates].includes(data.tor?.state);
 const caption=stoppingConnection?'Отключаем':active?'Отключить':transition?'Отменить':data.tor?.state==='failed'?'Повторить':'Подключить';
 $('line-action').querySelector('b').textContent=caption;$('line-action').disabled=powerBusy||!known;
 $('connection-line').dataset.tone=$('session-chip').dataset.tone||'off';$('line-region').disabled=false;
 const region=data.config.region||'auto';text('line-region-label',(regions.find(x=>x[0]===region)||regions[0])[1]);
 if($('line-flag').dataset.region!==region){$('line-flag').innerHTML=flag(region);$('line-flag').dataset.region=region}
 if(page==='home'&&data.tor?.region==='profile'&&active)text('state-note','Используется ранее выбранный профиль. После отключения следующее подключение будет встроенным.');
 syncMap();
 if(data.config.welcomeDone===false&&!welcomeOpenOnce&&!document.querySelector('dialog[open]'))showWelcome();
 if(!$('welcome').open)rootUI.removeAttribute('data-ui-boot');else syncSetupTheme();
}
function syncOffline(){window.emberlaneSyncUpdates?.(null);syncSearchPreset();rootUI.removeAttribute('data-ui-boot');drawRegionPings();text('line-state','Нет связи');$('line-action').disabled=$('line-region').disabled=$('startup').disabled=$('browser-button').disabled=true;}

