'use strict';
const $=id=>document.getElementById(id);
const icons={
 home:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
 user:'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M4 21a8 7 0 0 1 16 0',
 gift:'M3 8h18v4H3z M5 12v9h14v-9 M12 8v13 M12 8C-2 7 8-5 12 8c14-1 4-13 0 0',
 bag:'M4 8h16l1 13H3z M8 9V6a4 4 0 1 1 8 0v3 M9 14h6',
 book:'M3 4q4-1 9 2 5-3 9-2v15q-5-1-9 2-5-3-9-2z M12 6v15',
 clock:'M12 3a9 9 0 1 0 .1 0 M12 7v5l4 2',
 refresh:'M20 4v6h-6 M4 20v-6h6 M20 10a8 8 0 0 0-15-2 M4 14a8 8 0 0 0 15 2',
 save:'M5 3h12l4 4v14H3V3z M7 3v6h9V3 M7 21v-8h10v8',
 wallet:'M21 10V7H5a2 2 0 0 1 0-4h13v4 M3 5v14q0 2 2 2h16v-5 M21 11h-5a2 2 0 0 0 0 5h5z',
 arrow:'M3 18 10 11 14 15 21 6 M14 6h7v7',
 gold:'M12 2a10 10 0 1 0 .1 0 M12 7l4 5-4 5-4-5Z',
 gem:'M3 9l4-5h10l4 5-9 12z M3 9h18 M9 9l3-5 3 5-3 12z',
 energy:'M14 2 4 14h7l-1 8 10-13h-7z',
 sp:'m12 2 3 7 7 3-7 3-3 7-3-7-7-3 7-3Z',
 info:'M12 2a10 10 0 1 0 .1 0M12 11v6M12 7v.3',
 power:'M12 2v10 M6 5a9 9 0 1 0 12 0',
 search:'M10 3a7 7 0 1 0 .1 0 M15 15l6 6',
 sword:'M3 21l6-6 M5 12l7 7 M7 14 17 4l4-1-1 5-10 9'
};
function glyph(i,key){
 const ns='http://www.w3.org/2000/svg',s=document.createElementNS(ns,'svg'),p=document.createElementNS(ns,'path');
 for (const [k,v] of Object.entries({viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'}))s.setAttribute(k,v);
 p.setAttribute('d',icons[key]);s.append(p);i.append(s);return i;
}
document.querySelectorAll('[data-i]').forEach(i=>glyph(i,i.dataset.i));
const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text!=null)n.textContent=text;if(cls)n.className=cls;return n};
const btn=(text,action,cls)=>{const n=el('button',text,cls);n.type='button';n.onclick=action;return n};
const fmt=n=>Number(n||0).toLocaleString('zh-CN');
const jobs=['鬼剑士（男）','格斗家（女）','神枪手（男）','魔法师（女）','圣职者（男）','神枪手（女）','暗夜使者','格斗家（男）','魔法师（男）','黑暗武士','缔造者','鬼剑士（女）','守护者','魔枪士','圣职者（女）','枪剑士','弓箭手','协战师'];
const kinds={weapon:'武器',coat:'上衣',pants:'下装',shoes:'鞋',waist:'腰带',shoulder:'头肩',amulet:'项链',wrist:'手镯',ring:'戒指',support:'辅助装备','magic stone':'魔法石',earring:'耳环','title name':'称号',waste:'消耗品',material:'材料','usable cera package':'商城礼包',booster:'礼盒','booster selection':'自选礼盒',etc:'其他',quest:'任务道具',creature:'宠物'};
const kind=t=>t.includes('avatar')?'装扮':kinds[t.slice(1,-1)]||t.replace(/[\[\]]/g,'')||'其他';
Object.assign(kinds,{'artifact red':'红色宠物装备','artifact blue':'蓝色宠物装备','artifact green':'绿色宠物装备'});
const petKind=t=>t==='[creature]'||t.startsWith('[artifact ');
const ampNames=['','体力','精神','力量','智力'];
function growthText(level,type,value){
 if(type)return '增幅 +'+(level||0)+' · '+(ampNames[type]||'异次元属性')+(value?' +'+value:'');
 return level?'强化 +'+level:''
}
const spaces={0:'主背包',1:'装扮',2:'金库',3:'穿戴',7:'宠物栏'};
const ns='epic-gm:';
$('version18').onclick=()=>location.assign('/v18/');
const secret=location.hash.slice(1)||sessionStorage.getItem(ns+'token')||'';
if(location.hash){history.replaceState(null,'',location.pathname);sessionStorage.setItem(ns+'token',secret)}
let roles=[],current,meta,entries=[],inventory,view='home',currency='gold',space='3',busy=false,refreshID=0,queryID=0,pages=[0],next=0,filters,cart=[],timer;
function say(text,bad=false){
 $('toast').textContent=text;$('toast').classList.toggle('bad',bad);$('toast').hidden=false;
 clearTimeout(timer);timer=setTimeout(()=>$('toast').hidden=true,bad?8200:4800)
}
async function api(path,data){
 const response=await fetch('/api/'+path,{method:data?'POST':'GET',headers:{Authorization:'Bearer '+secret,...(data?{'Content-Type':'application/json'}:{})},body:data?JSON.stringify(data):undefined});
 let raw=await response.text(),v;
 try{v=JSON.parse(raw)}catch{throw Error(raw.trim()||'本地服务未响应')}
 if(!response.ok)throw Error(v.error||'操作失败');return v
}
function confirmAction(title,body,label='确认',tip='请先退到角色选择界面。写入前会自动备份存档。'){
 const dialog=$('confirm');$('title').textContent=title;$('summary').textContent=body;$('ok').textContent=label;$('tip').textContent=tip;
 dialog.returnValue='';dialog.showModal();
 return new Promise(resolve=>dialog.onclose=()=>resolve(dialog.returnValue==='ok'))
}
function table(id,titles,rows,empty){
 const host=$(id);host.replaceChildren();
 if(!rows.length){host.append(el('div',empty||'暂无记录','empty'));return}
 const box=el('div',null,'scroll'),t=el('table'),head=t.createTHead().insertRow();
 for(const h of titles)head.append(el('th',h));
 const tb=t.createTBody();
 for(const row of rows){const tr=tb.insertRow();for(const v of row)tr.insertCell().textContent=v}
 box.append(t);host.append(box)
}
function changeView(v){
 if(busy)return;
 view=v;document.querySelectorAll('.view').forEach(n=>n.hidden=n.id!==v);
 for(const n of $('nav').children){
  n.classList.toggle('active',n.dataset.view===v);
  if(n.dataset.view===v)$('heading').textContent=n.textContent
 }
 if(v==='give'&&!filters)search(true);
 if(v==='bag'||v==='task')loadInspect();
 if(v==='logs')refresh();
 window.scrollTo(0,0)
}
for(const b of $('nav').children)if(b.dataset.view)b.onclick=()=>changeView(b.dataset.view);
$('allHistory').onclick=()=>changeView('logs');
function metrics(){
 const r=current;
 $('metrics').replaceChildren();
 for(const [icon,label,num,max] of [['gold','金币',r.Gold],['gem','点券',r.Cera],['energy','剩余疲劳',Math.max(0,r.Fatigue-r.FatigueUsed),r.Fatigue],['sp','可用 SP',r.SP,r.TotalSP]]){
  const m=el('div',null,'metric'),box=el('div'),value=el('b',fmt(num));
  if(max)value.append(el('em','/ '+fmt(max)));
  box.append(el('small',label),value);m.append(glyph(el('i'),icon),box);$('metrics').append(m)
 }
}
function wallet(){
 const gold=currency==='gold';
 for(const b of $('currency').children)b.classList.toggle('on',b.dataset.c===currency);
 $('pay').textContent=gold?'发放金币':'发放点券';
 $('walletHint').textContent=gold?'发至当前角色钱包':current.WalletMode;
 $('quick').replaceChildren(...(gold?[100000,1000000,10000000,100000000]:[1000,10000,50000,100000]).map(n=>btn(fmt(n),()=>{$('amount').value=n})))
}
for(const b of $('currency').children)b.onclick=()=>{currency=b.dataset.c;$('amount').value='';wallet()};
function renderRole(){
 const r=current;
 $('heroName').textContent=r.Name;$('level').textContent='Lv. '+r.Level;
 $('heroDesc').textContent=(jobs[r.Profession]||'职业 '+r.Profession)+'　 /　角色 ID '+r.ID+'　 /　'+r.Account;
 $('permanent').textContent=meta.permanent?'永久道具已开启':'原始道具期限';
 $('xp').textContent='累计经验 '+fmt(r.XP);
 $('targetLevel').min=Math.min(115,r.Level+1);$('targetLevel').value=Math.min(r.Level+1,115);
 for(const id of ['targetLevel','levelUp','maxLevel'])$(id).disabled=!meta.progress||!r.CanLevel;
 $('levelHint').textContent=r.LevelHint||'只可提升等级，技能点随等级同步更新。';
 $('fatigueText').textContent=Math.max(0,r.Fatigue-r.FatigueUsed)+' / '+r.Fatigue;
 $('energy').max=r.Fatigue||1;$('energy').value=Math.max(0,r.Fatigue-r.FatigueUsed);
 $('restore').disabled=!meta.progress||r.FatigueUsed===0;
 $('receiver').textContent='接收角色　'+r.Name+'  ·  Lv. '+r.Level+'  ·  #'+r.ID;
 metrics();wallet();renderCart()
}
function renderLog(){
 const logs=entries.map(op=>{
  let v;try{v=JSON.parse(op.Result)}catch{v={}}
  const role=roles.find(r=>r.ID===v.role);
  let label='操作',detail='—';
  if(op.Kind==='recharge'){label=v.currency==='gold'?'发放金币':'发放点券';detail=fmt(v.before)+' → '+fmt(v.after)}
  if(op.Kind==='progress'){label=v.action==='level'?'提升等级':'恢复疲劳';detail=fmt(v.before)+' → '+fmt(v.after)}
  if(op.Kind==='grant'){label='发放物品';detail=v.items.map(i=>[i.Name||'#'+i.Template,growthText(i.Reinforcement,i.AmplifyType,i.AmplifyValue),'× '+fmt(i.Count)].filter(Boolean).join(' ')).join('、')}
  if(op.Kind==='mail'){label='邮件发放';detail='邮件 #'+v.mail_id}
  return [new Date(op.Created).toLocaleString('zh-CN',{hour12:false}),role?.Name||'#'+v.role,label,detail,op.Key]
 });
 const heads=['操作时间','角色','操作','变更内容','流水号'];
 table('recent',heads.slice(0,4),logs.slice(0,3).map(row=>row.slice(0,4)),'暂无操作记录，完成发放或调整后会显示在这里。');
 table('allLogs',heads,logs,'还没有通过 GM 工具修改过存档。')
}
async function refresh(selected){
 const version=++refreshID;
 try{
  const [rs,history]=await Promise.all([api('roles'),api('history')]);if(version!==refreshID)return;
  roles=rs;entries=history;
  if(!roles.length)throw Error('存档中还没有角色，请先创建角色再刷新。');
  const id=Number(selected||current?.ID||localStorage.getItem(ns+'role:'+meta.savePath));
  const r=roles.find(r=>r.ID===id)||[...roles].sort((a,b)=>b.XP-a.XP||b.Level-a.Level)[0];
  if(current?.ID!==r.ID){cart=[];inventory=null;$('amount').value='';space='3';$('bagSearch').value=''}
  current=r;localStorage.setItem(ns+'role:'+meta.savePath,String(r.ID));
  $('role').replaceChildren(...roles.map(v=>new Option(v.Name+'  ·  Lv. '+v.Level+'  #'+v.ID,v.ID)));
  $('role').value=r.ID;$('status').textContent='已连接';$('root').hidden=false;$('fatal').hidden=true;
  renderRole();renderLog();await loadInspect()
 }catch(e){if(version===refreshID){$('status').textContent='连接异常';$('fatal').textContent=e.message+'　请双击 GM 工具重新打开。';$('fatal').hidden=false;$('root').hidden=true}}
}
$('role').onchange=async()=>{
 const id=Number($('role').value);$('role').value=current.ID;
 if(cart.length&&!await confirmAction('切换角色','切换后将清空尚未发放的物品清单。','切换角色','不会改动存档。'))return;
 await refresh(id)
};
$('refresh').onclick=()=>refresh();
let inspectID=0;
async function loadInspect(){
 const gen=++inspectID;
 if(!['bag','task'].includes(view)||!current)return;
 const place=view==='bag'?'bagRows':'questRows';
 $(place).replaceChildren(el('div','读取存档中…','empty'));
 try{
  const data=await api('inspect?role='+current.ID);
  if(gen!==inspectID||data.role!==current.ID)return;
  inventory=data;renderBag();
  $('taskCount').textContent='进行中 '+data.quests.length+'　已完成 '+data.completed;
  table('questRows',['编号','任务概况','剩余目标数'],data.quests.map(q=>[q.id,q.name||'任务 #'+q.id,q.remaining]),'当前没有进行中的任务。')
 }catch(e){if(gen===inspectID)$(place).textContent=e.message}
}
function renderBag(){
 if(!inventory)return;
 for(const b of $('spaces').children)b.classList.toggle('on',b.dataset.space===space);
 const q=$('bagSearch').value.trim().toLowerCase();
 const items=inventory.items.filter(i=>(space==='all'||String(i.space)===space)&&(!q||String(i.template).includes(q)||i.name.toLowerCase().includes(q)));
 $('bagCount').textContent='当前显示 '+items.length+' / '+inventory.items.length+' 条';
 table('bagRows',['位置','编号','物品名称','数量','耐久','成长数据'],items.map(i=>[ (spaces[i.space]||'空间 '+i.space)+' · '+i.slot,i.template,i.name||'#'+i.template,fmt(i.quantity||1),i.durability||'—',[growthText(i.reinforcement,i.amplify_type,i.amplify_value),i.forge?'锻造 +'+i.forge:'',i.card?'卡片 #'+i.card:''].filter(Boolean).join(' / ')||'—']),'这个分类里没有匹配的物品。')
}
for(const b of $('spaces').children)b.onclick=()=>{space=b.dataset.space;renderBag()};
$('bagSearch').oninput=renderBag;

const rarities=['普通','高级','稀有','神器','史诗','勇者','传说','神话','太初','特殊','其他'];
rarities.forEach((r,i)=>$('rarity').append(new Option(r+' · '+i,i)));
const equipmentModes=['weapon','armor','jewelry','special','title'];
function showFabric(){
 const visible=$('mode').value==='armor'||meta.itemParts.some(p=>p.Key===$('part').value&&p.Mode==='armor');
 $('fabric').hidden=!visible;
 if(!visible)$('fabric').value=''
}
function refreshParts(){
 const mode=$('mode').value;
 const parts=meta.itemParts.filter(p=>!mode||p.Mode===mode||(mode==='equipment'&&equipmentModes.includes(p.Mode)));
 const title={weapon:'全部武器类型',armor:'全部防具部位',avatar:'全部装扮部位',pet:'宠物及装备',jewelry:'全部首饰',special:'全部特殊装备'};
 const node=$('part');
 node.replaceChildren(new Option(title[mode]||'全部细分类型',''));
 node.hidden=parts.length<2;
 let group;
 for(const part of parts){
  if(!group||group.label!==part.Group){
   group=el('optgroup');group.label=part.Group;node.append(group)
  }
  group.append(new Option(part.Label,part.Key))
 }
 showFabric()
}
function initFilters(){
 meta.jobTags.forEach((tag,i)=>$('job').append(new Option(jobs[i]||tag,tag)));
 for(const key of ['cloth','leather','larmor','harmor','plate','etc'])$('fabric').append(new Option(meta.armorFabrics[key],key));
 refreshParts()
}
const byMail=()=>meta.cnMail&&$('delivery').value==='mail';
$('delivery').onchange=()=>{
 if(byMail()&&(cart.length>1||cart.some(x=>!x.item.CNMail||(!x.item.Stackable&&x.count!==1)))){
  $('delivery').value='bag';say('邮箱可投递一件普通装备或一组可堆叠道具，请先调整清单。',true);return
 }
 renderCart();$('list').replaceChildren();search(true)
};
function itemButton(item){
 const row=el('div',null,'item'),desc=el('div');
 row.append(glyph(el('i'),item.Stackable?'gift':item.Kind.includes('avatar')?'user':'sword'),desc);
 const name=el('b',item.Name||'未命名物品 #'+item.ID);name.title=item.Source;
 desc.append(name,el('small',['#'+item.ID,item.Detail||kind(item.Kind),item.Level>0?'Lv. '+item.Level:'',rarities[item.Rarity]||''].filter(Boolean).join(' · ')));
 if(item.MailReason||(byMail()&&!item.CNMail))row.append(el('span',item.MailReason||'仅支持发至背包','reason'));
 else{
  const add=btn('加入',()=>{if(cart.length>=(meta.direct&&!byMail()?16:1)){say('发放清单已满',true);return}
    if(!cart.some(x=>x.item.ID===item.ID))cart.push({item,count:1,plus:0,amp:0});renderCart();
    $('chosen').scrollTop=$('chosen').scrollHeight;
    if(matchMedia('(max-width:755px)').matches)say('已加入下方发放清单')});
  add.dataset.item=item.ID;row.append(add)
 }
 return row
}
function markAdded(){
 $('list').querySelectorAll('button').forEach(b=>{
  b.disabled=cart.some(x=>x.item.ID===Number(b.dataset.item));b.textContent=b.disabled?'已加入':'加入'
 })
}
async function search(reset){
 const version=++queryID;
 if(reset){
  if(!$('itemLevel').reportValidity())return;
  filters={q:$('query').value.trim(),mode:$('mode').value,part:$('part').value,fabric:$('fabric').value,job:$('job').value,level:$('itemLevel').value,rarity:$('rarity').value,mailable:$('eligible').checked?'1':'0',delivery:byMail()?'mail':'bag'};
  pages=[0]
 }
 $('page').textContent='查询中…';$('prev').disabled=$('next').disabled=true;
 try{
  const result=await api('items?'+new URLSearchParams({...filters,after:pages.at(-1)}));
  if(version!==queryID)return;
  const rows=result.items.map(itemButton);if(!rows.length)rows.push(el('div','未找到物品，请调整关键词或筛选条件。','empty'));
  $('list').replaceChildren(...rows);$('list').scrollTop=0;
  next=result.next;$('next').disabled=!result.more;$('prev').disabled=pages.length===1;
  $('page').textContent='第 '+pages.length+' 页 · '+result.items.length+' 条';markAdded()
 }catch(e){if(version===queryID){$('list').replaceChildren(el('div',e.message,'empty'));$('page').textContent='查询失败';$('prev').disabled=pages.length===1}}
}
$('next').onclick=()=>{pages.push(next);search(false)};$('prev').onclick=()=>{if(pages.length>1)pages.pop();search(false)};
$('search').onsubmit=e=>{e.preventDefault();search(true)};
$('mode').onchange=()=>{refreshParts();search(true)};
$('part').onchange=()=>{showFabric();search(true)};
for(const id of ['fabric','job','itemLevel','rarity','eligible'])$(id).onchange=()=>search(true);
$('reset').onclick=()=>{for(const id of ['query','mode','fabric','job','itemLevel','rarity'])$(id).value='';refreshParts();$('eligible').checked=meta.permanent||!meta.direct;search(true)};
$('clear').onclick=()=>{cart=[];renderCart()};
function renderCart(){
 const target=$('chosen');target.replaceChildren();
 if(!cart.length)target.append(el('div','从物品列表中加入道具','empty'));
 for(const entry of cart){
  const v=entry.item,row=el('div',null,'chosen'),info=el('div'),name=el('div',null,'line'),fields=el('div',null,'grantFields');
  name.append(el('b',v.Name||'#'+v.ID),btn('移除',()=>{cart=cart.filter(x=>x!==entry);renderCart()},'textbtn'));
  function field(label,key,min,max){
   const wrap=el('label'),title=el('span',label),input=el('input');
   input.type='number';input.min=min;input.max=max;input.step=1;
   input.value=Number.isInteger(entry[key])?entry[key]:'';input.required=true;input.name=key;
   input.oninput=()=>entry[key]=input.valueAsNumber;wrap.append(title,input);fields.append(wrap);
   return {input,title}
  }
  const limit=byMail()&&!v.Stackable?1:v.MaxCount;
  const count=field('数量','count',1,limit);
  if(limit===1)count.input.readOnly=true;
  if(v.CanGrow){
   fields.classList.add('gear');
   const growth=field('','plus',0,31);
   const copy=()=>growth.title.textContent=(entry.amp?'增幅':'强化')+'等级 0–31';
   copy();
   const line=el('label',null,'growthType'),select=el('select');
   select.name='amp';select.append(new Option('普通强化','0'));
   if(v.CanAmplify)for(const type of [3,4,1,2])select.append(new Option('增幅 · '+ampNames[type],String(type)));
   select.value=String(entry.amp);select.onchange=()=>{entry.amp=Number(select.value);copy()};
   select.disabled=!v.CanAmplify;
   line.append(el('span','成长方式'),select);fields.append(line);
   const quick=el('div',null,'quickGrowth');
   for(const n of [0,10,12,15,31]){
    const set=btn('+'+n,()=>{entry.plus=n;growth.input.value=n;update()});
    set.setAttribute('aria-label','设为 +'+n);quick.append(set)
   }
   function update(){
    for(const b of quick.children)b.setAttribute('aria-pressed',String(Number(b.textContent)===entry.plus))
   }
   growth.input.addEventListener('input',update);
   update();fields.append(quick);
   if(!v.CanAmplify)fields.append(el('small','当前目录没有可用的增幅数据。','missingGrowth'))
  }
  info.append(name,el('small','#'+v.ID+' · '+(v.Detail||kind(v.Kind))+' · 上限 '+fmt(limit)),fields);row.append(info);target.append(row)
 }
 $('deliver').disabled=cart.length===0;
 $('deliver').textContent=(meta.direct&&!byMail()?'发至背包':'发送邮件')+(cart.length?'（'+cart.length+'）':'');
 $('giveHint').textContent=byMail()?'每封可寄一件装备或一组道具。装备保留强化或增幅设置。':meta.direct?(cart.some(x=>petKind(x.item.Kind))?'宠物及宠物装备直接进宠物栏，重新选择角色后查看。任一物品放不下，整批取消。':'最多 16 种。任一物品放不下，整批取消。'):'当前为旧版邮件投递，每封可附带一种道具。';
 markAdded()
}
const pendingKey=ns+'pending';
async function commit(path,data,description){
 if(busy||!current)return;
 const r=current;
 const body={Role:r.ID,...data};
 if(!await confirmAction('确认修改存档',(meta.target?meta.target+'\n':'')+r.Name+'　Lv. '+r.Level+'　角色 #'+r.ID+'\n\n'+description,'确认执行'))return;
 if(current.ID!==r.ID||busy)return;
 busy=true;
 const hash=JSON.stringify([meta.source,meta.savePath,path,body]);
 let pending=JSON.parse(sessionStorage.getItem(pendingKey)||'{}');
 if(pending.hash!==hash)pending={hash,key:Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('')};
 sessionStorage.setItem(pendingKey,JSON.stringify(pending));
 $('root').inert=true;$('role').disabled=true;$('refresh').disabled=true;
 try{
  const v=await api(path,{...body,Key:pending.key});
  sessionStorage.removeItem(pendingKey);
  if(path==='grant'||path==='mail'){cart=[];renderCart()}
  if(path==='recharge')$('amount').value='';
  say((path==='grant'?'已发放 '+v.items.length+' 种物品。':path==='recharge'?'发放成功，余额 '+fmt(v.after)+'。':path==='mail'?'邮件已发出。':'角色已更新。')+'重新进入角色后可见。');
  await refresh()
 }catch(e){say('操作未确认。'+e.message+'。请刷新记录核对，重试相同内容会复用流水号。',true)}
 finally{busy=false;$('root').inert=false;$('role').disabled=false;$('refresh').disabled=false}
}
$('pay').onclick=()=>{
 const n=$('amount').valueAsNumber;
 if(!Number.isInteger(n)||n<1||n>2147483647)return say('请输入有效的正整数。',true);
 const before=currency==='gold'?current.Gold:current.Cera;
 if(before+n>2147483647)return say('发放后余额超过上限 2,147,483,647。',true);
 commit('recharge',{Currency:currency,Amount:n},(currency==='gold'?'角色金币':current.WalletMode+' · 点券')+' +'+fmt(n)+'\n余额　'+fmt(before)+' → '+fmt(before+n))
};
$('maxLevel').onclick=()=>$('targetLevel').value=115;
$('levelUp').onclick=()=>{
 const level=$('targetLevel').valueAsNumber;
 if(!Number.isInteger(level)||level<=current.Level||level>115)return say('目标等级须高于当前等级且不超过 115。',true);
 commit('progress',{Action:'level',Value:level},'提升等级　'+current.Level+' → '+level+'\n将同步累计经验和技能点，保留任务进度。')
};
$('restore').onclick=()=>commit('progress',{Action:'fatigue',Value:0},'恢复疲劳值　'+(current.Fatigue-current.FatigueUsed)+' → '+current.Fatigue);
$('deliver').onclick=()=>{
 for(const n of $('chosen').querySelectorAll('input'))if(!n.reportValidity())return;
 if(cart.length===0)return;
 const note=cart.map(x=>[(x.item.Name||'未命名物品')+' #'+x.item.ID+' × '+fmt(x.count),growthText(x.plus,x.amp)].filter(Boolean).join('　')).join('\n');
 const items=cart.map(x=>({Item:x.item.ID,Count:x.count,Reinforcement:x.plus,AmplifyType:x.amp}));
 if(meta.direct&&!byMail())commit('grant',{Items:items},'直接发至背包\n'+note);
 else commit('mail',{...items[0],Body:$('body').value,Gold:0},'发往角色邮箱\n'+note)
};
$('backup').onclick=async()=>{
 if(busy)return;
 $('backup').disabled=true;
 try{const data=await api('backup',{});$('confirm').classList.add('info');
 await confirmAction('备份已保存',data.file,'知道了','如需恢复，请先关闭 GM、游戏及服务端。')}
 catch(e){say(e.message,true)}finally{$('backup').disabled=false}
};
$('stop').onclick=async()=>{
 if(busy||!await confirmAction('关闭 GM 工具','只关闭管理台，游戏和服务端继续运行。','关闭工具','下次双击 GM 工具即可重新打开。'))return;
 try{await api('stop',{});sessionStorage.removeItem(ns+'token');document.body.replaceChildren(el('main','GM 工具已关闭，可以关闭本页。'))}
 catch(e){say(e.message,true)}
};
(async()=>{
 try{
  meta=await api('meta');
  initFilters();
  meta.target=[meta.build,meta.saveName].filter(Boolean).join(' · ');
  if(meta.savePath){
   $('targetSave').textContent='当前存档　'+meta.target+'　｜　'+meta.savePath;
   $('targetSave').hidden=false;
   document.title=meta.target+' · 史诗之路 GM';
  }
  $('backup').hidden=!meta.backup;$('stop').hidden=!meta.shutdown;
  $('eligible').checked=meta.permanent||!meta.direct;
  $('counts').textContent='物品库共 '+fmt(meta.counts.items)+' 条';
  $('legacy').hidden=meta.direct;
  $('deliveryField').hidden=!meta.cnMail;$('delivery').value='bag';
  await refresh()
 }catch(e){$('status').textContent='未连接';$('fatal').textContent=e.message+'　请双击「史诗之路GM.exe」打开已授权的管理台。';$('fatal').hidden=false}
})();
