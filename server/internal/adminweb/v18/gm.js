'use strict';

// Same-origin Go admin API. The token is shared by the two views in this tab.
const $ = id => document.getElementById(id);
const all = selector => document.querySelectorAll(selector);
const ns = 'epic-gm:';
const token = location.hash.slice(1) || sessionStorage.getItem(ns + 'token') || '';
if (location.hash) {
  history.replaceState(null, '', location.pathname);
  sessionStorage.setItem(ns + 'token', token);
}
async function api(path, data) {
  const response = await fetch('/api/' + path, {
    method: data ? 'POST' : 'GET',
    headers: {Authorization: 'Bearer ' + token, ...(data && {'Content-Type':'application/json'})},
    body: data && JSON.stringify(data)
  });
  const raw = await response.text();
  let result;
  try { result = JSON.parse(raw); }
  catch { throw Error(raw.trim() || '本地 GM 服务没有响应'); }
  if (!response.ok) throw Error(result.error || '操作失败');
  return result;
}
function el(tag, text, cls) {
  const n = document.createElement(tag);
  if (text != null) n.textContent = text;
  if (cls) n.className = cls;
  return n;
}
function button(text, run, cls) {
  const b = el('button', text, cls);
  b.type = 'button';
  b.onclick = run;
  return b;
}
function messageRow(id, cols, text) {
  const row = el('tr'), cell = el('td', text, 'empty');
  cell.colSpan = cols;
  row.append(cell);
  $(id).replaceChildren(row);
}
let toastTimer;
function say(text, bad = false) {
  $('toast').textContent = text;
  $('toast').classList.toggle('bad', bad);
  $('toast').hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => $('toast').hidden = true, bad ? 9000 : 4500);
}
const fmt = n => Number(n || 0).toLocaleString('zh-CN');
const jobs = ['鬼剑士（男）','格斗家（女）','神枪手（男）','魔法师（女）','圣职者（男）','神枪手（女）','暗夜使者','格斗家（男）','魔法师（男）','黑暗武士','缔造者','鬼剑士（女）','守护者','魔枪士','圣职者（女）','枪剑士','弓箭手','协战师'];
const jobName = r => jobs[r.Profession] || '职业 ' + r.Profession;
const rarities = ['普通','高级','稀有','神器','史诗','勇者','传说','神话','太初','特殊','其他'];
const amps = ['普通强化','体力','精神','力量','智力'];
const kinds = {weapon:'武器',material:'材料','material expert job':'副职业材料',waste:'消耗品',quest:'任务道具',etc:'其他','usable cera package':'商城礼包','booster selection':'自选礼盒',booster:'礼盒','avatar emblem':'徽章','flag gem':'勋章宝石'};
const kind = k => kinds[(k || '').replace(/[\[\]]/g, '')] || (k || '').replace(/[\[\]]/g, '') || '其他';
const growth = (level, type, value) => type ? '增幅 +' + level + ' · ' + amps[type] + (value ? ' +' + value : '') : level ? '强化 +' + level : '';
let meta, roles = [], role, page = 'overview', cart = [], busy = false;
let inspectGen = 0, mailGen = 0, searchGen = 0, refreshGen = 0;
const saveKey = () => ns + 'role:' + meta.savePath;
const receiver = () => role.Name + '  ·  ' + jobName(role) + '  ·  Lv.' + role.Level + '  ·  #' + role.ID;
const mailMode = () => $('delivery').value === 'mail';
const canMail = () => !meta.direct || meta.cnMail;
function roleList() {
  const q = $('search').value.toLowerCase().trim(), host = $('characters');
  host.replaceChildren();
  const groups = new Map();
  for (const r of roles) {
    if (![r.Name, jobName(r), r.Account, r.ID].join(' ').toLowerCase().includes(q)) continue;
    if (!groups.has(r.Account)) groups.set(r.Account, []);
    groups.get(r.Account).push(r);
  }
  for (const [account, rows] of groups) {
    const group = el('li', null, 'account-group'), details = el('details'), summary = el('summary');
    details.open = true;
    const list = el('ul', null, 'account-characters');
    summary.append(el('strong', '账号 ' + (account || meta.saveName)), el('span', rows.length + ' 个角色', 'account-count'));
    for (const r of rows) {
      const li = el('li'), b = button(null, () => switchRole(r.ID));
      b.append(el('span', r.Name), el('small', jobName(r) + ' · Lv.' + r.Level));
      b.classList.toggle('active', r.ID === role.ID);
      b.setAttribute('aria-pressed', String(r.ID === role.ID));
      li.append(b); list.append(li);
    }
    details.append(summary, list); group.append(details); host.append(group);
  }
  if (!groups.size) host.append(el('li', '未找到角色', 'account-empty'));
}
function showRole() {
  $('tool-character').value = role.ID;
  localStorage.setItem(saveKey(), String(role.ID));
  roleList();
  $('selected').textContent = receiver();
  $('level-current').textContent = 'Lv.' + role.Level;
  $('level-hint').textContent = role.LevelHint || '可用 SP ' + fmt(role.SP) + ' / ' + fmt(role.TotalSP);
  $('level').min = role.Level + 1;
  $('level').value = role.Level < 115 ? role.Level + 1 : '';
  for (const n of $('level-form').elements) n.disabled = !meta.progress || !role.CanLevel || role.Level >= 115;
  for (const k of ['gold','cera']) {
    const balance = k === 'gold' ? role.Gold : role.Cera;
    $(k + '-current').textContent = fmt(balance);
    $(k).max = 2147483647 - balance;
    $(k).value = '';
    for (const n of $(k + '-form').elements) n.disabled = balance >= 2147483647;
  }
  $('cera-hint').textContent = role.WalletMode;
  const remaining = Math.max(0, role.Fatigue - role.FatigueUsed);
  $('fatigue-current').textContent = remaining + ' / ' + role.Fatigue;
  $('fatigue').max = role.Fatigue || 1;
  $('fatigue').value = remaining;
  $('restore').disabled = !meta.progress || !role.FatigueUsed;
  $('inventory-wallet').replaceChildren(...['金币 ' + fmt(role.Gold), '点券 ' + fmt(role.Cera), '剩余疲劳 ' + remaining].map(t => el('span', t)));
  renderView();
}
function renderView() {
  ++inspectGen; ++mailGen; ++searchGen;
  $('catalog').dataset.panel = page === 'stackables' ? 'stackables' : 'give';
  for (const n of all('[data-panel]')) n.hidden = n.dataset.panel !== page;
  for (const b of all('[data-page]')) {
    b.classList.toggle('active', b.dataset.page === page);
    b.setAttribute('aria-pressed', String(b.dataset.page === page));
  }
  $('detail').scrollTop = 0;
  if (page === 'inventory') readBag();
  if (page === 'mail') readMail();
  if (page === 'give' || page === 'stackables') searchItems();
}
function clearCart() {
  cart = [];
  $('body').value = $('body').defaultValue;
  markSelected();
}
function allowDiscard() {
  return !cart.length || window.confirm('切换后会清空尚未发放的清单，是否继续？');
}
function switchRole(id) {
  $('tool-character').value = role.ID;
  const next = roles.find(r => r.ID === id);
  if (busy || !next || next.ID === role.ID || !allowDiscard()) return;
  clearCart();
  clearNativePreview();
  role = next;
  $('inventory-query').value = $('mail-query').value = '';
  showRole();
}
async function refresh() {
  const gen = ++refreshGen;
  $('refresh').disabled = true;
  $('workspace').inert = $('tools').inert = $('tool-character').disabled = true;
  try {
    if (!meta) {
      meta = await api('meta');
      $('native-package').hidden = !meta.specialPackages;
      initCatalog();
      $('save').textContent = [meta.build, meta.saveName].filter(Boolean).join(' · ');
      $('save').title = meta.savePath;
      $('save-note').textContent = '修改前请返回角色选择界面。' + (meta.backup ? '服务端将在写入前备份存档。' : '');
      document.querySelector('[data-page="mail"]').hidden = !canMail();
    }
    const list = await api('roles');
    if (gen !== refreshGen) return;
    roles = list || [];
    $('status').textContent = '已连接';
    $('status').classList.remove('err');
    $('tool-character').replaceChildren(...roles.map(r => new Option(r.Name + ' · Lv.' + r.Level + ' #' + r.ID, r.ID)));
    $('fatal').textContent = roles.length ? '' : '存档中还没有角色，请先进入游戏创建角色后刷新。';
    $('content').hidden = !roles.length;
    const id = role?.ID || Number(localStorage.getItem(saveKey()));
    const next = roles.find(r => r.ID === id) || roles[0];
    if (role?.ID !== next?.ID) clearCart();
    role = next;
    if (role) showRole();
    else {
      $('characters').replaceChildren();
      $('selected').textContent = '暂无角色';
      $('tool-character').add(new Option('暂无角色', ''));
    }
  } catch (e) {
    $('status').textContent = '未连接';
    $('status').classList.add('err');
    $('content').hidden = true;
    $('fatal').textContent = e.message + '。请从本机启动器打开 GM 工具后重试。';
  } finally {
    if (gen === refreshGen) {
      $('workspace').inert = $('refresh').disabled = false;
      $('tools').inert = $('tool-character').disabled = $('content').hidden;
    }
  }
}
$('refresh').onclick = refresh;
$('search').oninput = roleList;
$('tool-character').onchange = () => switchRole(Number($('tool-character').value));
function navigate(next, mail = false) {
  if (!role || busy) return;
  const catalog = next === 'give' || next === 'stackables';
  if (mail && !mailMode() && !allowDiscard()) return;
  if (mail && !mailMode()) { clearCart(); $('delivery').value = 'mail'; }
  if (catalog && page !== next) resetFilters(next);
  page = next;
  renderView();
}
for (const b of all('[data-page]')) b.onclick = () => navigate(b.dataset.page);

// All writes are explicitly confirmed. Preserve a request key for a retry
// after an interrupted response without granting the same item twice.
async function commit(path, payload, summary) {
  if (busy || !role) return;
  const request = {Role:role.ID,...payload};
  $('summary').textContent = [$('save').textContent, receiver(), '', summary].join('\n');
  $('warning').textContent = $('save-note').textContent;
  const d = $('confirm');
  d.returnValue = '';
  d.showModal();
  const ok = await new Promise(resolve => d.onclose = () => resolve(d.returnValue === 'yes'));
  if (!ok || busy || role.ID !== request.Role) return;
  busy = true;
  const pendingKey = ns + 'pending';
  let message, bad = false;
  try {
    const hash = JSON.stringify([meta.source,meta.savePath,path,request]);
    let p = JSON.parse(sessionStorage.getItem(pendingKey) || '{}');
    if (p.hash !== hash) p = {hash, key: Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2,'0')).join('')};
    sessionStorage.setItem(pendingKey, JSON.stringify(p));
    if ($('cart').open) $('cart').close();
    document.body.inert = true;
    await api(path, {...request, Key:p.key});
    sessionStorage.removeItem(pendingKey);
    if (path === 'grant' || path === 'mail') clearCart();
    message = path === 'mail' ? '邮件已发送。' : path === 'grant' ? '物品已发放。' : '角色已更新。';
    message += '重新进入角色后可见。';
    await refresh();
  } catch (e) {
    bad = true;
    message = e.message + '。请核对后重试相同内容，GM 会复用上次流水号。';
  } finally {
    document.body.inert = false;
    busy = false;
    say(message, bad);
  }
}
for (const b of all('[data-dismiss]')) b.onclick = () => b.closest('dialog').close();
$('execute').onclick = () => $('confirm').close('yes');
for (const k of ['gold','cera']) $(k + '-form').onsubmit = e => {
  e.preventDefault();
  const n = $(k).valueAsNumber, before = k === 'gold' ? role.Gold : role.Cera;
  commit('recharge', {Currency:k, Amount:n}, (k === 'gold' ? '金币' : '点券') + ' +' + fmt(n) + '\n余额 ' + fmt(before) + ' → ' + fmt(before + n));
};
$('level-form').onsubmit = e => {
  e.preventDefault();
  commit('progress',{Action:'level', Value:$('level').valueAsNumber}, '提升等级   ' + role.Level + ' → ' + $('level').value);
};
$('restore').onclick = () => commit('progress',{Action:'fatigue', Value:0}, '恢复疲劳至 ' + role.Fatigue);

const spaces = {47:'辟邪玉 / 玉荣',12:'账号金库',all:'全部',0:'主背包',1:'装扮',2:'金库',3:'穿戴',7:'宠物栏'};
let bag = [], space = 'all', selectedItem, mail = [], mailFilter = 'all';
async function readBag() {
  const gen = ++inspectGen;
  bag = []; selectedItem = null;
  $('inventory-grid').replaceChildren();
  $('inventory-detail').hidden = true;
  $('inventory-groups').replaceChildren();
  $('inventory-summary').textContent = '读取中…';
  try {
    const data = await api('inspect?role=' + role.ID);
    if (gen !== inspectGen || data.role !== role.ID) return;
    bag = data.items || [];
    for (const v of bag) if (!(v.space in spaces)) spaces[v.space] = '空间 ' + v.space;
    renderBag();
  } catch (e) {
    if (gen === inspectGen) $('inventory-summary').textContent = e.message;
  }
}
function renderBag() {
  const q = $('inventory-query').value.toLowerCase().trim();
  const rows = bag.filter(v => (space === 'all' || String(v.space) === space) && (v.name + ' ' + v.template).toLowerCase().includes(q));
  $('inventory-summary').textContent = '当前显示 ' + rows.length + ' / ' + bag.length + ' 件';
  $('inventory-groups').replaceChildren(...['all', ...Object.keys(spaces).filter(k => k !== 'all')].map(k => {
    const b = button(spaces[k], () => { space = k; renderBag(); }, 'inventory-group');
    b.append(el('small', k === 'all' ? bag.length : bag.filter(v => String(v.space) === k).length));
    b.setAttribute('aria-pressed', String(k === space));
    return b;
  }));
  const host = $('inventory-grid'), detail = $('inventory-detail');
  host.replaceChildren();
  detail.hidden = !rows.length;
  if (!rows.length) { host.append(el('div','这个分区没有匹配的物品。','empty')); return; }
  if (!rows.includes(selectedItem)) selectedItem = rows[0];
  const show = (v, btn) => {
    selectedItem = v;
    host.querySelector('[aria-pressed=true]')?.setAttribute('aria-pressed','false');
    btn.setAttribute('aria-pressed','true');
    const data = el('dl');
    for (const [name, text] of [
      ['物品 ID', v.template], ['位置',spaces[v.space] + ' · ' + v.slot], ['数量',fmt(v.quantity || 1)],
      ['类型',kind(v.kind)], ['耐久',v.durability], ['成长',growth(v.reinforcement,v.amplify_type,v.amplify_value)],
      ['锻造',v.forge], ['附魔', v.card && '#' + v.card + ' · Lv.' + v.card_level], ['原生称号附魔',v.native_title_pool && '池 '+v.native_title_pool+' / 行 '+v.native_title_index], ['辟邪玉词条',v.native_odd_options?.map(o=>'类型 '+o.type+' / 数值 '+o.value).join('；')]
    ]) if (text) data.append(el('dt',name),el('dd',text));
    detail.replaceChildren(el('div','物品详情','inventory-detail-kicker'),el('h3',v.name || '#' + v.template),data);
  };
  for (const v of rows) {
    const b = button(null, () => show(v,b), 'inventory-tile');
    b.append(el('span', spaces[v.space] + ' · ' + v.slot, 'inventory-slot'),
      el('span', v.name || '#' + v.template, 'inventory-name'),
      el('span', growth(v.reinforcement,v.amplify_type) || (v.stackable ? '× ' + fmt(v.quantity) : kind(v.kind)), 'type'));
    host.append(b);
    if (selectedItem === v) show(v,b);
  }
}
$('inventory-refresh').onclick = readBag;
$('inventory-query').oninput = renderBag;
$('inventory-clear').onclick = () => { $('inventory-query').value = ''; renderBag(); };
for (const b of all('[data-layout]')) b.onclick = () => {
  $('inventory-grid').classList.toggle('is-list', b.dataset.layout === 'list');
  for (const n of all('[data-layout]')) n.setAttribute('aria-pressed', String(n === b));
};

async function readMail() {
  const gen = ++mailGen;
  mail = [];
  $('mail-owner').textContent = role.Name + ' 的邮件与领取记录';
  for (const k of ['total','pending','claimed']) $('mail-' + k + '-count').textContent = '—';
  messageRow('mail-records',5,'读取邮件中…');
  try {
    const rows = await api('mails?role=' + role.ID);
    if (gen !== mailGen) return;
    mail = rows || [];
    const claimed = mail.filter(v => v.claimed).length;
    $('mail-total-count').textContent = mail.length;
    $('mail-claimed-count').textContent = claimed;
    $('mail-pending-count').textContent = mail.length - claimed;
    renderMail();
  } catch (e) {
    if (gen === mailGen) messageRow('mail-records',5,e.message);
  }
}
function renderMail() {
  const q = $('mail-query').value.trim().toLowerCase(), host = $('mail-records');
  const rows = mail.filter(v => (mailFilter === 'all' || (v.claimed ? 'claimed':'pending') === mailFilter) &&
    [v.id,v.template,v.name,v.sender,v.body].join(' ').toLowerCase().includes(q));
  host.replaceChildren();
  if (!rows.length) return messageRow('mail-records',5,'暂无符合条件的邮件。');
  for (const v of rows) {
    const row = host.insertRow();
    row.insertCell().textContent = v.id;
    const attachment = row.insertCell();
    attachment.append(el('strong', v.template ? (v.name || '#' + v.template) + ' × ' + fmt(v.quantity) : '—'),
      el('small', [v.template ? '#' + v.template : '',growth(v.reinforcement,v.amplify_type),v.gold ? fmt(v.gold) + ' 金币' : ''].filter(Boolean).join(' · ')));
    row.insertCell().append(el('span',v.sender),el('small',v.body));
    row.insertCell().textContent = new Date(v.created * 1000).toLocaleString('zh-CN',{hour12:false});
    row.insertCell().append(el('span',v.claimed ? '已领取' : '待领取','mail-badge ' + (v.claimed ? 'claimed':'pending')));
  }
}
$('mail-refresh').onclick = readMail;
$('mail-query').oninput = renderMail;
for (const b of all('[data-filter]')) b.onclick = () => {
  mailFilter = b.dataset.filter;
  for (const n of all('[data-filter]')) n.setAttribute('aria-pressed', String(n === b));
  renderMail();
};
$('mail-compose').onclick = () => $('compose').showModal();
for (const [id, view] of [['compose-equip','give'],['compose-item','stackables']]) $(id).onclick = () => {
  $('compose').close(); navigate(view, true);
};

const categories = {
  give:{equipment:'全部装备',weapon:'武器',armor:'防具',jewelry:'首饰',special:'特殊装备',title:'称号',avatar:'装扮',pet:'宠物及装备'},
  stackables:{stackable:'全部物品',consumable:'消耗品',material:'材料',package:'礼包与礼盒'}
};
let mode, part = '', cursors = [0], next = 0;
function initCatalog() {
  meta.jobTags.forEach((tag,i) => $('item-job').add(new Option(jobs[i] || tag, tag)));
  rarities.forEach((label,i) => $('item-rarity').add(new Option(label, i)));
  for (const p of meta.itemParts) if (p.Mode !== 'weapon') kinds[p.Key] = p.Label;
  for (const [key,label] of Object.entries(meta.armorFabrics)) $('item-fabric').add(new Option(label,key));
  $('delivery').options[0].disabled = !meta.direct;
  $('delivery').options[1].disabled = !canMail();
  $('delivery').value = meta.direct ? 'bag' : 'mail';
}
function resetFilters(panel) {
  $('item-search').reset();
  mode = panel === 'give' ? 'equipment' : 'stackable';
  $('level-filter').hidden = $('item-job').hidden = panel !== 'give';
  $('eligible').checked = true;
  part = ''; cursors = [0];
  renderCategories(panel);
}
function renderCategories(panel) {
  const nav = $('item-category-nav');
  $('item-fabric').hidden = mode !== 'armor';
  if (mode !== 'armor') $('item-fabric').value = '';
  nav.replaceChildren();
  for (const [key,label] of Object.entries(categories[panel])) {
    const b = button(label, () => {
      mode = key; part = ''; renderCategories(panel); searchItems(true);
    }, 'cat' + (mode === key && !part ? ' active' : ''));
    nav.append(b);
    if (mode !== key) continue;
    let group;
    const parts = meta.itemParts.filter(p => p.Mode === mode);
    if (parts.length < 2) continue;
    for (const p of parts) {
      if (p.Group !== group && mode === 'weapon') {
        group = p.Group; nav.append(el('div',group,'group-title'));
      }
      const child = button(p.Label, () => {
        part = p.Key;
        for (const n of nav.querySelectorAll('.cat')) n.classList.toggle('active', n === child);
        searchItems(true);
      }, 'cat child' + (part === p.Key ? ' active' : ''));
      nav.append(child);
    }
  }
  if (panel === 'give' && mode !== 'equipment') nav.scrollTop = nav.querySelector('.active')?.offsetTop - nav.offsetTop || 0;
}
const limit = v => mailMode() && meta.cnMail && !v.Stackable ? 1 : v.MaxCount;
async function searchItems(reset = false) {
  const gen = ++searchGen;
  if (!$('item-search').reportValidity()) {
    messageRow('item-results',7,'请检查筛选条件。');
    $('item-next').disabled = $('item-prev').disabled = true;
    return;
  }
  if (reset) cursors = [0];
  const params = new URLSearchParams({
    mode, part, q:$('item-query').value.trim(), fabric:$('item-fabric').value,
    job:$('item-job').value, level:$('item-level').value, rarity:$('item-rarity').value,
    mailable:$('eligible').checked ? '1':'0', delivery:$('delivery').value, after:cursors.at(-1)
  });
  const host = $('item-results');
  messageRow('item-results',7,'查询中…');
  $('item-next').disabled = $('item-prev').disabled = true;
  $('item-total').textContent = '';
  $('item-page').textContent = '查询中…';
  try {
    const data = await api('items?' + params);
    if (gen !== searchGen) return;
    host.replaceChildren();
    for (const v of data.items) {
      const row = host.insertRow();
      const reason = v.MailReason || (mailMode() && meta.cnMail && !v.CNMail ? '仅支持背包' : '');
      row.insertCell().textContent = v.ID;
      const name = row.insertCell();
      name.textContent = v.Name || '未命名物品';
      name.className = 'rarity-' + v.Rarity;
      row.insertCell().textContent = v.Level > 0 ? v.Level : '—';
      row.insertCell().textContent = rarities[v.Rarity] || '—';
      row.insertCell().textContent = v.Detail || kind(v.Kind);
      row.insertCell().textContent = reason ? '—' : fmt(limit(v));
      const action = row.insertCell();
      if (reason) action.append(el('small',reason));
      else {
        const b = button('发放', () => addItem(v), 'mini');
        b.dataset.item = v.ID;
        action.append(b);
      }
    }
    if (!data.items.length) messageRow('item-results',7,'未找到匹配的物品，请调整筛选条件。');
    $('item-total').textContent = '本页 ' + data.items.length + ' 条';
    $('item-page').textContent = '第 ' + cursors.length + ' 页';
    $('item-next').disabled = !data.more;
    next = data.next;
    markSelected();
  } catch (e) {
    if (gen !== searchGen) return;
    messageRow('item-results',7,e.message);
    $('item-page').textContent = '查询失败';
  }
  $('item-prev').disabled = cursors.length === 1;
  host.closest('.inventory-table-wrap').scrollTop = 0;
}
$('item-next').onclick = () => { cursors.push(next); searchItems(); };
$('item-prev').onclick = () => { cursors.pop(); searchItems(); };
$('item-search').onsubmit = e => { e.preventDefault(); searchItems(true); };
$('item-filter-reset').onclick = () => { resetFilters(page); searchItems(); };
for (const id of ['item-job','item-level','item-rarity','item-fabric','eligible']) $(id).onchange = () => searchItems(true);
$('delivery').onchange = () => {
  if (!allowDiscard()) { $('delivery').value = mailMode() ? 'bag' : 'mail'; return; }
  clearCart();
  searchItems(true);
};

function markSelected() {
  $('cart-open').hidden = !cart.length;
  $('cart-open').textContent = '发放清单（' + cart.length + '）';
  for (const b of all('[data-item]')) b.textContent = cart.some(g => g.v.ID === Number(b.dataset.item)) ? '已选' : '发放';
}
function addItem(v) {
  if (!cart.some(g => g.v.ID === v.ID)) {
    if (mailMode() && cart.length) {
      if (!window.confirm('每封邮件只能添加一种附件，是否替换已选附件？')) return;
      cart = [];
    }
    if (cart.length >= 16) return say('最多可向背包发放 16 种物品。',true);
    cart.push({v, Count:1, Reinforcement:0, AmplifyType:0});
  }
  openCart();
  $('chosen').lastElementChild.scrollIntoView({block:'nearest'});
}
function openCart() {
  markSelected();
  const dialog = $('cart'), host = $('chosen'), mail = mailMode();
  if (!cart.length) { dialog.close(); return; }
  $('mail-dialog-title').textContent = mail ? '撰写邮件' : '发放至背包';
  $('mail-target').textContent = '接收角色　' + receiver();
  $('message-field').hidden = !mail;
  $('body').required = mail;
  $('add-more').hidden = mail || cart.length >= 16;
  $('mail-state').textContent = mail ? '每封邮件可附一件装备或一组道具。' : '每批最多 16 种物品。背包空间不足时整批取消。';
  $('equipment-send').textContent = mail ? '发送邮件' : '发放至背包';
  host.replaceChildren();
  for (const gift of cart) {
    const {v} = gift;
    const box = el('div',null,'gift'), title = el('header'), fields = el('div',null,'cart-fields');
    title.append(el('strong',v.Name || '#' + v.ID,'rarity-' + v.Rarity),button('移除',() => {
      cart = cart.filter(g => g !== gift); openCart();
    },'mini'));
    const field = (label,key,min,max) => {
      const n = el('input'), wrap = el('label',label);
      n.type = 'number'; n.name = key; n.required = true;
      n.min = min; n.max = max; n.value = gift[key];
      n.readOnly = min === max;
      n.oninput = () => gift[key] = n.valueAsNumber;
      wrap.append(n); fields.append(wrap);
    };
    field('数量','Count',1,limit(v));
    if (v.CanGrow) {
      field('强化 / 增幅等级 0–31','Reinforcement',0,31);
      const wrap = el('label','增幅属性'), input = el('select');
      input.name = 'AmplifyType';
      input.add(new Option('无（强化）',0));
      if (v.CanAmplify) for (const id of [3,4,1,2]) input.add(new Option('异次元' + amps[id],id));
      input.disabled = !v.CanAmplify;
      input.value = gift.AmplifyType;
      input.onchange = () => gift.AmplifyType = Number(input.value);
      wrap.append(input); fields.append(wrap);
    }
    box.append(title,el('small','#' + v.ID + ' · ' + (v.Detail || kind(v.Kind)) + ' · 上限 ' + fmt(limit(v))),fields);
    host.append(box);
  }
  if (!dialog.open) dialog.showModal();
}
$('cart-open').onclick = openCart;
$('add-more').onclick = () => {
  $('cart').close();
  if (page !== 'give' && page !== 'stackables') navigate('give');
};
$('mail-form').onsubmit = e => {
  e.preventDefault();
  if (!cart.length) return;
  const items = cart.map(({v,Count,Reinforcement,AmplifyType}) => ({Item:v.ID,Count,Reinforcement,AmplifyType}));
  const note = cart.map(g => [g.v.Name || '未命名物品','#' + g.v.ID,'× ' + fmt(g.Count),growth(g.Reinforcement,g.AmplifyType)].filter(Boolean).join('　')).join('\n');
  if (mailMode()) {
    const body = $('body').value.trim();
    if (!body) { $('body').focus(); $('body').value = ''; $('body').reportValidity(); return; }
    commit('mail',{...items[0],Body:body,Gold:0},'发送至角色邮箱\n' + note + '\n\n' + body);
  } else {
    commit('grant',{Items:items},'发放至背包\n' + note);
  }
};

let nativePlan = null;
function clearNativePreview() {
  nativePlan = null;
  $('native-send').disabled = true;
  $('native-result').textContent = '';
}
$('native-scope').onchange = $('native-kind').onchange = clearNativePreview;
$('native-preview').onclick = async () => {
  if (busy || !role || !meta?.specialPackages) return;
  clearNativePreview();
  const request = {Kind:$('native-kind').value, All:$('native-scope').value === 'all'};
  if (!request.All) request.Roles = [role.ID];
  $('native-preview').disabled = true;
  try {
    const preview = await api('native-preview',request);
    if (request.Kind !== $('native-kind').value || request.All !== ($('native-scope').value === 'all') || !request.All && request.Roles[0] !== role?.ID) return;
    const rows = preview.Plan.Roles;
    const labels = rows.map(r => r.Name + ' (#' + r.Role + ')  ' + (request.Kind === 'slots' ?
      '槽位标记 ' + r.SlotBefore + ' → ' + r.SlotAfter :
      r.Items.map(g => g.Kind === '[title name]' ? '技能 #' + g.Skill + ' +2 原生称号' :
        g.OddType === 6 ? '24% 技攻玉' : g.OddType === 15 ? '固定奶玉' : '百分比奶玉').join(' / ')));
    nativePlan = {request,preview};
    $('native-result').textContent = '共 ' + rows.length + ' 个角色、' + preview.Items + ' 件邮件附件\n' + labels.join('\n');
    $('native-send').disabled = false;
  } catch(e) {say(e.message,true)}
  finally {$('native-preview').disabled = false;}
};
$('native-send').onclick = async () => {
  if (!nativePlan || busy || !role) return;
  const current = nativePlan;
  $('summary').textContent = [$('save').textContent,$('native-result').textContent].join('\n');
  $('warning').textContent = $('save-note').textContent + ' 本操作仅针对上列已预览角色。';
  const d=$('confirm'); d.returnValue='';d.showModal();
  const ok=await new Promise(resolve=>d.onclose=()=>resolve(d.returnValue==='yes'));
  if (!ok || nativePlan!==current || busy) return;
  busy=true;document.body.inert=true;
  const request={...current.request,Digest:current.preview.Digest};
  const pendingKey=ns+'native-pending';
  try {
    const hash=JSON.stringify([meta.source,meta.savePath,request]);
    let saved=JSON.parse(sessionStorage.getItem(pendingKey)||'{}');
    if(saved.hash!==hash) saved={hash,key:Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('')};
    sessionStorage.setItem(pendingKey,JSON.stringify(saved));
    const result=await api('native-send',{...request,Key:saved.key});
    sessionStorage.removeItem(pendingKey);clearNativePreview();
    say('已处理 '+result.roles+' 个角色，'+result.items+' 封原生邮件；重新进入角色后检查。');
    await refresh();
  } catch(e){say(e.message,true)}
  finally{document.body.inert=false;busy=false;}
};
refresh();
