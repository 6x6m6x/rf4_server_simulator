package gameserver

import (
	"context"
	"database/sql"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"rf4server/internal/store"
)

// 消耗品效果配置的运行时缓存。
// 后台保存后热更新；未配置的物品回退 drink_rules.go 的内置硬编码，
// 因此空表 = 原有行为完全不变（升级后数值不会突变）。
var (
	consumableEffectMu  sync.RWMutex
	consumableEffectMap = map[string]store.ConsumableEffectConfig{}
	// 叠加规则：默认都可叠加 = 既有行为不变。
	consumableEffectSettings = store.ConsumableEffectSettings{XPStackable: true, CustomStackable: true}
)

// SetConsumableEffectSettings 替换叠加规则（并发安全）。
func SetConsumableEffectSettings(s store.ConsumableEffectSettings) {
	consumableEffectMu.Lock()
	consumableEffectSettings = s
	consumableEffectMu.Unlock()
}

// currentConsumableEffectSettings 读取当前叠加规则。
func currentConsumableEffectSettings() store.ConsumableEffectSettings {
	consumableEffectMu.RLock()
	s := consumableEffectSettings
	consumableEffectMu.RUnlock()
	return s
}

// SetConsumableEffects 替换生效配置（并发安全）。enabled=false 的行忽略。
func SetConsumableEffects(rows []store.ConsumableEffectConfig) {
	m := make(map[string]store.ConsumableEffectConfig, len(rows))
	for _, r := range rows {
		if r.ItemID == "" || !r.Enabled {
			continue
		}
		m[r.ItemID] = r
	}
	consumableEffectMu.Lock()
	consumableEffectMap = m
	consumableEffectMu.Unlock()
}

// consumableEffectForItem 返回某物品的后台覆盖配置；未配置返回 false。
func consumableEffectForItem(itemID string) (store.ConsumableEffectConfig, bool) {
	consumableEffectMu.RLock()
	c, ok := consumableEffectMap[itemID]
	consumableEffectMu.RUnlock()
	return c, ok
}

// LoadConsumableEffects 从玩家库读取覆盖配置并热更新。
func (s *Server) LoadConsumableEffects(ctx context.Context) {
	if s == nil || s.DB == nil {
		return
	}
	rows, err := s.DB.ConsumableEffectConfigs(ctx)
	if err != nil {
		if s.log != nil {
			s.log.Warn("消耗品效果配置读取失败，沿用内置默认", "err", err)
		}
		return
	}
	SetConsumableEffects(rows)
	if st, err := s.DB.ConsumableEffectSettingsGet(ctx); err == nil {
		SetConsumableEffectSettings(st)
	}
	if s.log != nil {
		s.log.Info("消耗品效果配置已加载", "items", len(rows))
	}
}

// consumableEffectRule 把配置换算成生效的饮酒规则。
// 未配置（或配置未启用经验加成）时回退内置 drinkRuleForItem 的结果。
func consumableEffectRule(itemID string) (drinkRule, bool) {
	base, isDrink := drinkRuleForItem(itemID)
	cfg, ok := consumableEffectForItem(itemID)
	if !ok {
		return base, isDrink
	}
	// 配置里有经验或恢复任一效果就认为该物品可用；类别空则沿用内置。
	if cfg.XPPeak <= 0 && cfg.RestoreKind == "" {
		return base, isDrink
	}
	category := cfg.Category
	if category == "" {
		category = base.Category
	}
	if cfg.XPPeak <= 0 {
		// 只配了恢复效果 → 按食品处理，不写经验加成。
		return drinkRule{}, false
	}
	dur := time.Duration(cfg.DurationSec) * time.Second
	if dur <= 0 {
		dur = base.Duration
	}
	if dur <= 0 {
		dur = 10 * time.Minute
	}
	return drinkRule{Category: category, Peak: cfg.XPPeak, Duration: dur}, true
}

// consumableEffectRestore 返回生效的恢复分类与按物品覆盖的恢复量。
// override<=0 表示沿用 tunables 的全局标定值。
func consumableEffectRestore(itemID string) (kind string, override float64, ok bool) {
	baseKind, isConsumable := consumableRestoreForItem(itemID)
	cfg, hasCfg := consumableEffectForItem(itemID)
	if !hasCfg {
		return baseKind, 0, isConsumable
	}
	if cfg.RestoreKind == "" {
		// 只配了经验/自定义效果，不改变恢复行为。
		return baseKind, 0, isConsumable
	}
	return cfg.RestoreKind, cfg.RestoreAmount, true
}

// applyConsumableBuffsTx 在吃喝事务内写入自定义临时效果（鱼口/奖杯）。
// 时长为 0 时不写入；已有同 kind 的效果取较大值并延长到较晚的到期时间。
func applyConsumableBuffsTx(ctx context.Context, tx *sql.Tx, uid int64, cfg store.ConsumableEffectConfig, now time.Time) error {
	if cfg.DurationSec <= 0 || (cfg.BiteBonus <= 0 && cfg.TrophyBonus <= 0 && cfg.BlueBonus <= 0) {
		return nil
	}
	// 到期时间与消耗品效果时长严格一致：效果结束，buff 同步失效。
	expires := now.Add(time.Duration(cfg.DurationSec) * time.Second).Unix()
	// 不可叠加时同 kind 只保留数值较高的一条（"一次只生效一瓶"）。
	write := func(kind string, v float64) error {
		if v <= 0 {
			return nil
		}
		if !currentConsumableEffectSettings().CustomStackable {
			if cur, ok := activeBuffValueTx(ctx, tx, uid, kind); ok && cur >= v {
				return nil
			}
		}
		return store.ConsumableEffectBuffSetTx(ctx, tx, uid, kind, v, expires)
	}
	if err := write("bite", cfg.BiteBonus); err != nil {
		return err
	}
	if err := write("trophy", cfg.TrophyBonus); err != nil {
		return err
	}
	if err := write("blue", cfg.BlueBonus); err != nil {
		return err
	}
	return nil
}

// activeBuffValueTx 事务内读某 kind 的当前未过期值。
func activeBuffValueTx(ctx context.Context, tx *sql.Tx, uid int64, kind string) (float64, bool) {
	var v float64
	err := tx.QueryRowContext(ctx, `SELECT value FROM consumable_effect_buff
		WHERE uid=? AND kind=? AND expires_at>?`, uid, kind, time.Now().Unix()).Scan(&v)
	if err != nil {
		return 0, false
	}
	return v, true
}

// activeConsumableBonus 读玩家当前的自定义加成（0 表示无）。
// 数据库异常时静默返回 0，不影响正常钓鱼。
func (s *Server) activeConsumableBonus(uid int64, kind string) float64 {
	if s == nil || s.DB == nil || uid <= 0 {
		return 0
	}
	buffs, err := s.DB.ConsumableEffectBuffs(s.dbCtx(), uid, time.Now())
	if err != nil {
		return 0
	}
	if v, ok := buffs[kind]; ok && v > 0 {
		return v
	}
	return 0
}

// ConsumableCatalogItem 一个可食用物品的内置默认效果（供后台展示与对比）。
type ConsumableCatalogItem struct {
	ItemID             string  `json:"item_id"`
	NameZH             string  `json:"name_zh"`
	Category           string  `json:"category"`
	DefaultXPPeak      float64 `json:"default_xp_peak"`
	DefaultDurationSec int64   `json:"default_duration_sec"`
	DefaultRestoreKind string  `json:"default_restore_kind"`
}

// ConsumableCatalog 遍历静态库全部消耗品（category=26），逐个探测内置效果。
// 只返回 drinkRuleForItem / consumableRestoreForItem 认识的物品，顺序按 item_id。
// 这样后台能列出全部可编辑项，且默认值永远与运行时逻辑同源，不会各写一份漂移。
func ConsumableCatalog(ctx context.Context, db *store.DB) []ConsumableCatalogItem {
	if db == nil {
		return nil
	}
	rows, err := db.SQL.QueryContext(ctx, `SELECT d.item_id, COALESCE(c.name_zh,c.name,'')
		FROM item_def d LEFT JOIN item_catalog c ON c.item_id=d.item_id
		WHERE d.category=26 AND d.item_id<>'' GROUP BY d.item_id ORDER BY d.item_id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []ConsumableCatalogItem{}
	seen := map[string]bool{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return out
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if rule, ok := drinkRuleForItem(id); ok {
			out = append(out, ConsumableCatalogItem{
				ItemID: id, NameZH: normalizeConsumableName(name), Category: rule.Category,
				DefaultXPPeak: rule.Peak, DefaultDurationSec: int64(rule.Duration / time.Second),
			})
			continue
		}
		if kind, ok := consumableRestoreForItem(id); ok {
			out = append(out, ConsumableCatalogItem{
				ItemID: id, NameZH: normalizeConsumableName(name), Category: kind, DefaultRestoreKind: kind,
			})
		}
	}
	return out
}

// applyConsumableGradeBoost 消耗品自定义效果：按概率把鱼提到奖杯 / 蓝冠档。
//
// 四档概率相互影响、总和守恒：只把「原本低于目标档」的鱼按概率提上来，
// 低档比例相应减少，不会凭空放大总概率。例：原奖杯率 10%、配置 +10%，
// 则约 10% 的低档鱼被提到奖杯档 → 总奖杯率约 20%，优质/普通档同步下降。
// 同理蓝冠。
//
// 提档时同步把体重抬到对应档位线，保证 grade 与 weight 一致
// （结算、记录、长度换算都按重量走，不能只改档位不改重量）。
func (s *Server) applyConsumableGradeBoost(ctx context.Context, uid int64, f *RolledFish, c fishRollContext) {
	if s == nil || f == nil || uid <= 0 {
		return
	}
	blue := s.activeConsumableBonus(uid, "blue")
	trophy := s.activeConsumableBonus(uid, "trophy")
	if blue <= 0 && trophy <= 0 {
		return
	}
	lines := s.cachedSettleStatics(ctx, c, f.Species)
	// 蓝冠优先：更高档先抽，命中即封顶 4 档；否则再抽奖杯档。
	if blue > 0 && f.Grade < 4 && rand.Float64() < blue {
		if sup := lines[2]; sup > 0 && f.WeightG < sup {
			s.setRolledFishWeight(ctx, f, c, sup)
		}
		f.Grade = 4
		return
	}
	if trophy > 0 && f.Grade < 3 && rand.Float64() < trophy {
		if tro := lines[1]; tro > 0 && f.WeightG < tro {
			s.setRolledFishWeight(ctx, f, c, tro)
		}
		f.Grade = 3
	}
}

// setRolledFishWeight 把鱼提到指定档位线并同步重算长度。
func (s *Server) setRolledFishWeight(ctx context.Context, f *RolledFish, c fishRollContext, weightG int64) {
	f.WeightG = weightG
	lk, lp := s.cachedSpeciesLengthKP(ctx, c, f.Species)
	length := speciesLengthM(f.Species, lk, lp, float64(weightG))
	f.LengthM = math.Round(length*100000) / 100000
}

// normalizeConsumableName 把物品名里的各种"非普通空格"统一成半角空格。
// 静态库不少酒名用 NBSP（\u00a0，如 "Ruby\u00a0Diamond酒"），中文输入法下
// 用户搜"Ruby Diamond"（普通空格）会匹配不到——显示与搜索都改用归一化后的名称。
func normalizeConsumableName(name string) string {
	return strings.NewReplacer("\u00a0", " ", "\u3000", " ", "\u2007", " ", "\u202f", " ").Replace(name)
}
