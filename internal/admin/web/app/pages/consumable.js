// 消耗品效果：编辑酒类/饮料/食品/药品的经验加成、恢复效果，以及自定义鱼口/奖杯加成。
// 与「升级经验」「水域与鱼种」同款 master-detail：左侧物品列表 + 右侧表单 + 底部保存栏。
// 未配置的物品走服务端内置默认（页面显示默认值），保存后才覆盖。
import {
  h, api, toast, errText, pageHead, badge, btn, empty, loading, confirmDialog,
  navigate, Form, savebar, setLeaveGuard, render, callout, segmented, searchBox,
} from '../core.js';

const CATEGORY_LABEL = {
  beer: '啤酒', wine: '葡萄酒', spirit: '烈酒', mead: '蜜酒',
  coffee: '咖啡', tea: '茶', cocoa: '可可', food: '食品', medicine: '药品',
};
// 分组 tab：把具体分类归到便于运营理解的几类。
const GROUPS = [
  ['all', '全部'],
  ['alcohol', '酒类'],
  ['drink', '饮料'],
  ['food', '食品'],
  ['custom', '自定义效果'],
];
const GROUP_OF = {
  beer: 'alcohol', wine: 'alcohol', spirit: 'alcohol', mead: 'alcohol',
  coffee: 'drink', tea: 'drink', cocoa: 'drink',
  food: 'food', medicine: 'food',
};
const RESTORE_OPTIONS = [
  ['', '不启用'],
  ['food', '饱食度'],
  ['coffee', '精力（咖啡）'],
  ['tea', '舒适度（茶）'],
  ['cocoa', '饱食 + 少量精力（可可）'],
  ['medicine', '健康（药品）'],
];

const pct = (v) => Math.round(Number(v || 0) * 100);
const pctIn = (v) => Number(v || 0) / 100;

// 叠加规则卡片：两个开关 + 保存按钮。
// 关闭后经验加成 / 自定义 buff 一次只生效最强的一瓶；恢复效果不参与叠加，不受影响。
function stackingCard(settings) {
  const mk = (labelText, helpText, checked) => {
    const input = h('input', { type: 'checkbox' });
    input.checked = checked;
    return {
      input,
      el: h('div', { style: { padding: '10px 0' } },
        h('label', { class: 'toggle', style: { display: 'inline-flex', alignItems: 'center', gap: '8px' } },
          input, h('span', { class: 'track' })),
        h('div', { class: 'title', style: { marginTop: '6px' }, text: labelText }),
        h('div', { class: 'small text-2', text: helpText })),
    };
  };
  const xp = mk('经验加成可叠加',
    '关闭后：多瓶酒同时在效期内，只取加成最高的一瓶生效（一次一瓶）。', settings.xp_stackable);
  const custom = mk('自定义效果可叠加',
    '关闭后：鱼口 / 奖杯 / 蓝冠加成只保留数值最高的一条（一次一瓶）。', settings.custom_stackable);
  const saveBtn = btn('保存叠加规则', async () => {
    saveBtn.disabled = true;
    try {
      await api('/api/consumable/settings', {
        method: 'PUT',
        body: JSON.stringify({ xp_stackable: xp.input.checked, custom_stackable: custom.input.checked }),
      });
      toast('叠加规则已保存，约 2 秒生效');
    } catch (e) { toast(errText(e), 'bad'); } finally { saveBtn.disabled = false; }
  }, 'sm');
  return h('div', { class: 'card card-pad' },
    h('div', { class: 'row', style: { alignItems: 'flex-start' } },
      h('div', { class: 'grow' },
        h('h4', { style: { margin: '0 0 4px' }, text: '叠加规则' }),
        h('div', { class: 'small text-2', text: '控制多瓶消耗品同时在效期内时的结算方式。恢复效果是即时结算，不受这里影响。' }),
        h('div', { class: 'grid-2' }, xp.el, custom.el)),
      saveBtn));
}

export default async function consumable(params) {
  const data = await api('/api/consumable/effects');
  const rows = data.items || [];
  const settings = data.settings || { xp_stackable: true, custom_stackable: true };
  if (!rows.length) {
    return h('div', { class: 'page' }, pageHead('消耗品效果', '编辑酒类/饮料/食品的效果。'),
      h('div', { class: 'card' }, empty('没有可编辑的消耗品', '静态库中未找到可食用物品，请先确认资料库已导入。')));
  }

  const tab = (params[0] && GROUPS.some(([k]) => k === params[0])) ? params[0] : 'all';
  const filtered = rows.filter((r) => {
    if (tab === 'all') return true;
    if (tab === 'custom') return r.bite_bonus > 0 || r.trophy_bonus > 0;
    return GROUP_OF[r.category] === tab;
  });
  const active = filtered.find((r) => r.item_id === params[1]) || filtered[0];

  const groupTabs = segmented(GROUPS.map(([k, label]) => [k, label]), tab, (k) => {
    navigate('consumable', k);
  });

  // 左侧列表：支持按中文名 / item_id 即时搜索（纯前端过滤，不发请求）。
  const sideList = h('div', { class: 'list' });
  let keyword = '';
  // 名称里可能含 NBSP/全角空格（如 "Ruby\u00a0Diamond酒"），搜索前统一成半角空格，
  // 否则用户按普通空格输入 "Ruby Diamond" 会匹配不到。
  const norm = (t) => String(t || '').replace(/[\u00a0\u3000\u2007\u202f]/g, ' ').toLowerCase();
  const drawSide = () => {
    const kw = norm(keyword.trim());
    const list = kw
      ? filtered.filter((r) => norm(r.name_zh).includes(kw) || r.item_id.toLowerCase().includes(kw))
      : filtered;
    sideList.replaceChildren(...(list.length ? list.map((r) => {
      const on = active && r.item_id === active.item_id;
      const hasCustom = r.bite_bonus > 0 || r.trophy_bonus > 0 || r.blue_bonus > 0;
      return h('div', {
        class: 'list-item clickable' + (on ? ' on' : ''),
        onclick: () => navigate('consumable', tab, r.item_id),
      },
        h('div', { class: 'grow' },
          h('div', { class: 'title', text: r.name_zh || r.item_id }),
          h('div', { class: 'sub mono', text: r.item_id })),
        hasCustom ? badge('自定义', 'accent') : null,
        badge(r.overridden ? '已改' : '默认', r.overridden ? 'warn' : ''));
    }) : [h('div', { class: 'muted small', style: { padding: '12px' }, text: kw ? '没有匹配的物品' : '该分类暂无物品' })]));
  };
  const side = h('div', { class: 'card master' },
    h('div', { style: { padding: '8px 8px 0' } }, searchBox('搜索名称或 item_id', (v) => { keyword = v; drawSide(); })),
    sideList);
  drawSide();

  const main = h('div', {});
  const root = h('div', { class: 'page' },
    pageHead('消耗品效果', '编辑酒类/饮料/食品的经验加成与恢复效果；也可给任意物品绑定鱼口 / 奖杯率加成。',
      btn('刷新', () => render(), 'ghost sm', { icon: 'refresh' })),
    callout('info', h('span', {},
      '未配置的物品使用服务端内置默认（右侧照表可见）；保存后约 2 秒推送到服务端生效。',
      h('b', {}, ' 经验/鱼口/奖杯'), ' 按百分比填写，', h('b', {}, '时长'), ' 按分钟填写。')),
    stackingCard(settings),
    h('div', { class: 'row', style: { marginBottom: '12px', marginTop: '12px' } }, groupTabs),
    h('div', { class: 'master-detail', style: { gridTemplateColumns: '280px minmax(0,1fr)' } }, side, main));

  if (!active) {
    main.replaceChildren(h('div', { class: 'card' }, empty('该分类暂无物品', '切换到其它分类看看。')));
    return root;
  }
  main.replaceChildren(h('div', { class: 'card card-pad' }, effectView(active, rows)));
  return root;
}

function effectView(cur, rows) {
  const form = new Form();
  const isAlcohol = GROUP_OF[cur.category] === 'alcohol';

  savebar(form, {
    onSave: async () => {
      const body = {
        item_id: cur.item_id,
        name_zh: cur.name_zh || '',
        category: cur.category || '',
        enabled: form.value('enabled') === '1',
        xp_peak: pctIn(Number(form.value('xp_peak_pct'))),
        duration_sec: Math.round(Number(form.value('duration_min')) * 60),
        restore_kind: form.value('restore_kind') || '',
        restore_amount: pctIn(Number(form.value('restore_amount_pct'))),
        bite_bonus: pctIn(Number(form.value('bite_pct'))),
        trophy_bonus: pctIn(Number(form.value('trophy_pct'))),
        blue_bonus: pctIn(Number(form.value('blue_pct'))),
      };
      if (body.xp_peak < 0 || body.xp_peak > 5) { toast('经验加成需在 0~500%', 'bad'); return; }
      if (!Number.isFinite(body.duration_sec) || body.duration_sec < 0) { toast('时长无效', 'bad'); return; }
      if (body.bite_bonus < 0 || body.bite_bonus > 1) { toast('鱼口加成需在 0~100%', 'bad'); return; }
      if (body.trophy_bonus < 0 || body.trophy_bonus > 1) { toast('奖杯鱼概率加成需在 0~100%', 'bad'); return; }
      if (body.blue_bonus < 0 || body.blue_bonus > 1) { toast('蓝冠鱼概率加成需在 0~100%', 'bad'); return; }
      try {
        await api('/api/consumable/effects', { method: 'PUT', body: JSON.stringify(body) });
        toast('已保存，服务端即将生效');
        setTimeout(render, 200);
      } catch (e) { toast(errText(e), 'bad'); }
    },
  });
  setLeaveGuard(() => form.isDirty());

  // ---- 恢复默认 ----
  async function resetDefault() {
    if (!(await confirmDialog({
      title: '恢复内置默认', danger: true, confirm: '恢复',
      desc: `删除「${cur.name_zh || cur.item_id}」的后台覆盖，回到服务端内置默认效果？`,
    }))) return;
    try {
      await api('/api/consumable/effects?item_id=' + encodeURIComponent(cur.item_id), { method: 'DELETE' });
      toast('已恢复默认');
      setTimeout(render, 200);
    } catch (e) { toast(errText(e), 'bad'); }
  }

  // ---- 头部 ----
  const head = h('div', { class: 'row', style: { marginBottom: '14px', alignItems: 'center' } },
    h('div', { class: 'grow' },
      h('h3', { style: { margin: '0 0 4px' }, text: cur.name_zh || cur.item_id }),
      h('div', { class: 'sub mono', text: cur.item_id })),
    badge(CATEGORY_LABEL[cur.category] || cur.category || '未分类', isAlcohol ? 'accent' : ''),
    cur.overridden ? badge('已覆盖', 'warn') : badge('内置默认', ''),
    cur.overridden ? btn('恢复默认', resetDefault, 'ghost sm') : null);

  // ---- 表单 ----
  const enabled = form.row({
    key: 'enabled', label: '启用该配置', kind: 'bool',
    help: '关闭后该物品回退服务端内置默认（不是禁用物品本身）。',
  }, cur.enabled ? '1' : '0');

  const xpField = form.row({
    key: 'xp_peak_pct', label: '经验加成峰值', kind: 'float', min: 0, max: 500, unit: '%',
    help: '饮用后获得经验加成的峰值。0.25 = +25%。前 75% 时长为峰值，最后 25% 线性衰减。',
  }, String(pct(cur.xp_peak)));

  const durField = form.row({
    key: 'duration_min', label: '效果时长', kind: 'float', min: 0, max: 10080, unit: '分钟',
    help: '经验加成与自定义效果的持续时间。酒类通常 5~12 游戏小时。',
  }, String(Math.round(Number(cur.duration_sec || 0) / 60)));

  const restoreKind = form.row({
    key: 'restore_kind', label: '恢复分类', kind: 'select', options: RESTORE_OPTIONS,
    help: '决定食用后恢复哪条状态。留空表示不启用恢复效果。'
      + '酒类也能配（喝酒同时回状态，经验加成照常生效）。',
  }, cur.restore_kind || '');

  const restoreAmount = form.row({
    key: 'restore_amount_pct', label: '恢复量', kind: 'float', min: 0, max: 100, unit: '%',
    help: '按满值的百分比填写：30 = 恢复 30% 的状态条。留 0 表示沿用服务端全局标定值。',
  }, String(pct(cur.restore_amount)));

  const biteField = form.row({
    key: 'bite_pct', label: '鱼口加成', kind: 'float', min: 0, max: 100, unit: '%',
    help: '自定义效果：食用后咬钩概率提高该百分比（临时 buff）。0 = 不启用。',
  }, String(pct(cur.bite_bonus)));

  const trophyField = form.row({
    key: 'trophy_pct', label: '奖杯鱼概率加成', kind: 'float', min: 0, max: 100, unit: '%',
    help: '按概率把原本未达奖杯体重的鱼提到奖杯档。填 10 = 低档鱼有 10% 被提为奖杯鱼；'
      + '若原本奖杯率 10%，加成后约 20%。提上来的鱼从优质/普通档扣除，四档总和守恒。',
  }, String(pct(cur.trophy_bonus)));

  const blueField = form.row({
    key: 'blue_pct', label: '蓝冠鱼概率加成', kind: 'float', min: 0, max: 100, unit: '%',
    help: '同奖杯思路，把未达蓝冠体重的鱼按概率提到蓝冠档。填 10 = 低档鱼有 10% 被提为蓝冠鱼，'
      + '同样从较低档位扣除、总和守恒。蓝冠优先于奖杯判定。',
  }, String(pct(cur.blue_bonus)));

  // ---- 内置默认对照 ----
  const hasDefault = cur.default_xp_peak > 0 || cur.default_restore_kind;
  const info = h('div', { class: 'table-wrap', style: { marginTop: '6px' } },
    h('table', { class: 'table' },
      h('thead', {}, h('tr', {}, h('th', { text: '项目' }), h('th', { text: '服务端内置默认' }))),
      h('tbody', {},
        h('tr', {}, h('td', { text: '分类' }), h('td', { text: CATEGORY_LABEL[cur.category] || cur.category || '—' })),
        h('tr', {}, h('td', { text: '经验加成' }), h('td', { class: 'mono', text: cur.default_xp_peak > 0 ? pct(cur.default_xp_peak) + '%' : '—' })),
        h('tr', {}, h('td', { text: '默认时长' }), h('td', { class: 'mono', text: cur.default_duration_sec > 0 ? Math.round(cur.default_duration_sec / 60) + ' 分钟' : '—' })),
        h('tr', {}, h('td', { text: '恢复分类' }), h('td', { text: cur.default_restore_kind ? (CATEGORY_LABEL[cur.default_restore_kind] || cur.default_restore_kind) : '—' })),
        h('tr', {}, h('td', { text: '配置状态' }), h('td', {}, cur.overridden ? badge('后台已覆盖', 'warn') : badge('跟随内置默认', ''))),
        cur.overridden && cur.updated_by ? h('tr', {}, h('td', { text: '最后修改' }), h('td', { class: 'small text-2', text: `${cur.updated_by} · ${new Date(cur.updated_at * 1000).toLocaleString('zh-CN')}` })) : null,
      )));

  return h('div', { class: 'stack' },
    head,
    h('div', { class: 'grid-2' }, enabled),
    h('div', { class: 'section-title', style: { marginTop: '6px' } }, h('h4', { style: { margin: 0 }, text: '经验加成（酒类）' })),
    h('div', { class: 'grid-2' }, xpField, durField),
    h('div', { class: 'section-title', style: { marginTop: '6px' } }, h('h4', { style: { margin: 0 }, text: '状态恢复（饮料 / 食品 / 药品）' })),
    h('div', { class: 'grid-2' }, restoreKind, restoreAmount),
    h('div', { class: 'section-title', style: { marginTop: '6px' } }, h('h4', { style: { margin: 0 }, text: '自定义效果（鱼口 / 奖杯鱼 / 蓝冠鱼）' })),
    h('div', { class: 'grid-2' }, biteField, trophyField),
    h('div', { class: 'grid-2' }, blueField),
    hasDefault ? h('div', { style: { marginTop: '10px' } },
      h('div', { class: 'small text-2', style: { marginBottom: '6px' }, text: '内置默认对照（仅参考，不会被自动覆盖）' }), info) : null,
  );
}
