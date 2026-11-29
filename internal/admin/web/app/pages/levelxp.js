// 升级经验：按等级设置每级所需经验（全局生效），与「水域与鱼种」同款 master-detail。
import {
  h, api, toast, errText, pageHead, badge, btn, empty, loading, confirmDialog,
  navigate, Form, savebar, setLeaveGuard, render, callout,
} from '../core.js';

const fmt = (n) => Number(n || 0).toLocaleString('zh-CN');

export default async function levelxp(params) {
  const data = await api('/api/levelxp/list');
  const rows = data.items || [];
  const maxLevel = data.max_level || (rows.length + 1);
  const level = Math.min(maxLevel - 1, Math.max(1, Number(params[0]) || 1));

  // 左侧 master：按等级段分组展示全部 57 级（1→2 … 57→58）。
  const side = h('div', { class: 'card master' }, h('div', { class: 'list' }, rows.map((r) => {
    const on = r.level === level;
    return h('div', { class: 'list-item clickable' + (on ? ' on' : ''), onclick: () => navigate('levelxp', r.level) },
      h('div', { class: 'grow' },
        h('div', { class: 'title', text: `Lv.${r.level} → ${r.level + 1}` }),
        h('div', { class: 'sub mono', text: fmt(r.req_xp) + ' XP' })),
      badge(r.updated_by ? '已改' : '默认', r.updated_by ? 'warn' : ''));
  })));
  const main = h('div', {}, h('div', { class: 'card card-pad' }, loading(6)));
  const root = h('div', { class: 'page' },
    pageHead('升级经验', '设置每一级升到下一级所需经验；全局生效，保存后约 2 秒内推送到服务端。'),
    h('div', { class: 'master-detail', style: { gridTemplateColumns: '240px minmax(0,1fr)' } }, side, main));
  if (!rows.length) { main.replaceChildren(h('div', { class: 'card' }, empty('没有等级配置数据'))); return root; }
  const cur = rows.find((r) => r.level === level) || rows[0];
  main.replaceChildren(h('div', { class: 'card card-pad' }, levelView(cur, rows, maxLevel, fmt)));
  return root;
}

function levelView(cur, rows, maxLevel, fmt) {
  const form = new Form();
  savebar(form, {
    onSave: async () => {
      const xp = Number(form.value('req_xp'));
      if (!Number.isFinite(xp) || xp < 0) { toast('经验必须为非负整数', 'bad'); return; }
      await api('/api/levelxp/config', {
        method: 'PUT',
        body: JSON.stringify({ level: cur.level, req_xp: Math.floor(xp) }),
      });
      toast(`Lv.${cur.level} → ${cur.level + 1} 已设为 ${fmt(Math.floor(xp))} XP`);
      setTimeout(render, 200);
    },
  });
  setLeaveGuard(() => form.isDirty());

  const prev = rows.find((r) => r.level === cur.level - 1);
  const next = rows.find((r) => r.level === cur.level + 1);
  const info = h('div', { class: 'table-wrap' }, h('table', { class: 'table' },
    h('thead', {}, h('tr', {}, h('th', { text: '项目' }), h('th', { text: '数值' }))),
    h('tbody', {},
      h('tr', {}, h('td', { text: '当前等级' }), h('td', {}, h('b', { text: `Lv.${cur.level} → ${cur.level + 1}` }))),
      h('tr', {}, h('td', { text: '累计到本级' }), h('td', { class: 'mono', text: fmt(rows.filter((r) => r.level < cur.level).reduce((a, r) => a + r.req_xp, 0)) + ' XP' })),
      h('tr', {}, h('td', { text: '上一级需求' }), h('td', { class: 'mono', text: prev ? fmt(prev.req_xp) + ' XP' : '—' })),
      h('tr', {}, h('td', { text: '下一级需求' }), h('td', { class: 'mono', text: next ? fmt(next.req_xp) + ' XP' : '—' })),
      h('tr', {}, h('td', { text: '全曲线累计' }), h('td', { class: 'mono', text: fmt(rows.reduce((a, r) => a + r.req_xp, 0)) + ' XP' })),
      h('tr', {}, h('td', { text: '等级上限' }), h('td', { text: `Lv.${maxLevel}` })),
    )));

  const field = form.row({
    key: 'req_xp', label: `Lv.${cur.level} → ${cur.level + 1} 所需经验`,
    help: '玩家累计经验达到该增量即可升到下一级；全局生效，已有玩家在下一次获得经验时按新曲线重算。',
    kind: 'int', min: 0, max: 100000000000, unit: 'XP', def: '0',
  }, cur.req_xp);

  const toolbar = h('div', { class: 'row' },
    h('span', { class: 'grow' }),
    cur.updated_by ? btn('恢复默认', async () => {
      if (!(await confirmDialog({ title: `恢复 Lv.${cur.level} 默认经验？`, desc: '删除该级覆盖，恢复内置曲线值。', confirm: '恢复默认', danger: true }))) return;
      try {
        await api('/api/levelxp/config?level=' + cur.level, { method: 'DELETE' });
        toast('已恢复默认'); render();
      } catch (e) { toast(errText(e), 'bad'); }
    }, 'ghost sm') : null);

  return h('div', { class: 'stack' },
    h('div', { class: 'row', style: { justifyContent: 'space-between' } },
      h('h2', { style: { fontSize: '17px' }, text: `Lv.${cur.level} → ${cur.level + 1}` }),
      badge(cur.updated_by ? '已修改' : '默认值', cur.updated_by ? 'warn' : '')),
    callout('info', '经验是累计值：等级由累计经验反推；修改某级阈值会影响所有玩家后续升级节奏。'),
    h('div', { class: 'card card-pad' }, h('div', { class: 'stack' }, field)),
    info, toolbar,
    h('p', { class: 'muted small', text: '上限由曲线行数决定，默认 58 级；保存后约 2 秒生效，无需重启。' }));
}
