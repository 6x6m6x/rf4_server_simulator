package admin

import (
	"net/http"
	"strings"
	"time"

	"rf4server/internal/gameserver"
	"rf4server/internal/store"
)

// consumableEffectRow 后台返回的一行：内置默认 + 当前覆盖。
type consumableEffectRow struct {
	ItemID             string  `json:"item_id"`
	NameZH             string  `json:"name_zh"`
	Category           string  `json:"category"`
	DefaultXPPeak      float64 `json:"default_xp_peak"`
	DefaultDurationSec int64   `json:"default_duration_sec"`
	DefaultRestoreKind string  `json:"default_restore_kind"`
	// 当前生效值（有覆盖时来自配置，否则等于默认）。
	XPPeak        float64 `json:"xp_peak"`
	DurationSec   int64   `json:"duration_sec"`
	RestoreKind   string  `json:"restore_kind"`
	RestoreAmount float64 `json:"restore_amount"`
	BiteBonus     float64 `json:"bite_bonus"`
	TrophyBonus   float64 `json:"trophy_bonus"`
	BlueBonus     float64 `json:"blue_bonus"`
	Enabled       bool    `json:"enabled"`
	Overridden    bool    `json:"overridden"`
	UpdatedBy     string  `json:"updated_by"`
	UpdatedAt     int64   `json:"updated_at"`
}

// handleConsumableEffectList GET /api/consumable/effects —— 全部可食用物品 + 当前效果。
func (s *Server) handleConsumableEffectList(w http.ResponseWriter, r *http.Request) {
	catalog := gameserver.ConsumableCatalog(r.Context(), s.db)
	saved, err := s.db.ConsumableEffectConfigs(r.Context())
	if err != nil {
		httpError(w, 500, err.Error())
		return
	}
	byID := make(map[string]store.ConsumableEffectConfig, len(saved))
	for _, c := range saved {
		byID[c.ItemID] = c
	}
	rows := make([]consumableEffectRow, 0, len(catalog)+len(saved))
	seen := make(map[string]bool, len(catalog))
	for _, it := range catalog {
		seen[it.ItemID] = true
		row := consumableEffectRow{
			ItemID: it.ItemID, NameZH: it.NameZH, Category: it.Category,
			DefaultXPPeak: it.DefaultXPPeak, DefaultDurationSec: it.DefaultDurationSec,
			DefaultRestoreKind: it.DefaultRestoreKind,
			XPPeak:             it.DefaultXPPeak, DurationSec: it.DefaultDurationSec,
			RestoreKind: it.DefaultRestoreKind, Enabled: true,
		}
		if c, ok := byID[it.ItemID]; ok {
			row.Overridden = true
			row.XPPeak, row.DurationSec = c.XPPeak, c.DurationSec
			row.RestoreKind, row.RestoreAmount = c.RestoreKind, c.RestoreAmount
			row.BiteBonus, row.TrophyBonus, row.BlueBonus = c.BiteBonus, c.TrophyBonus, c.BlueBonus
			row.Enabled, row.UpdatedBy, row.UpdatedAt = c.Enabled, c.UpdatedBy, c.UpdatedAt
			if c.NameZH != "" {
				row.NameZH = c.NameZH
			}
			if c.Category != "" {
				row.Category = c.Category
			}
		}
		rows = append(rows, row)
	}
	// 配置里存在、但静态库没枚举到的物品（自定义引入）也要列出来。
	for _, c := range saved {
		if seen[c.ItemID] {
			continue
		}
		rows = append(rows, consumableEffectRow{
			ItemID: c.ItemID, NameZH: c.NameZH, Category: c.Category,
			XPPeak: c.XPPeak, DurationSec: c.DurationSec,
			RestoreKind: c.RestoreKind, RestoreAmount: c.RestoreAmount,
			BiteBonus: c.BiteBonus, TrophyBonus: c.TrophyBonus, BlueBonus: c.BlueBonus,
			Enabled: c.Enabled, Overridden: true, UpdatedBy: c.UpdatedBy, UpdatedAt: c.UpdatedAt,
		})
	}
	settings, err := s.db.ConsumableEffectSettingsGet(r.Context())
	if err != nil {
		settings = store.ConsumableEffectSettings{XPStackable: true, CustomStackable: true}
	}
	writeJSON(w, map[string]any{"items": rows, "settings": settings})
}

// handleConsumableEffectSettingsSave PUT /api/consumable/settings —— 保存叠加规则。
// 关闭后经验加成/自定义 buff 一次只生效最强的一瓶；恢复效果不受影响。
func (s *Server) handleConsumableEffectSettingsSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		XPStackable     bool `json:"xp_stackable"`
		CustomStackable bool `json:"custom_stackable"`
	}
	if err := readJSON(r, &req); err != nil {
		httpError(w, 400, "参数错误")
		return
	}
	st := store.ConsumableEffectSettings{XPStackable: req.XPStackable, CustomStackable: req.CustomStackable}
	if err := s.db.ConsumableEffectSettingsSet(r.Context(), st); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	_ = s.db.QueuePush(r.Context(), mustJSON(map[string]any{"op": "reload_consumable_effects"}))
	_ = s.db.AuditLogWrite(r.Context(), adminOf(r), "consumable_effect_settings",
		"stacking", "xp="+boolStr(req.XPStackable)+" custom="+boolStr(req.CustomStackable))
	writeJSON(w, map[string]any{"ok": true, "queued": true})
}

func boolStr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// handleConsumableEffectSave PUT /api/consumable/effects —— 保存单个物品的效果。
func (s *Server) handleConsumableEffectSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ItemID        string  `json:"item_id"`
		NameZH        string  `json:"name_zh"`
		Category      string  `json:"category"`
		XPPeak        float64 `json:"xp_peak"`
		DurationSec   int64   `json:"duration_sec"`
		RestoreKind   string  `json:"restore_kind"`
		RestoreAmount float64 `json:"restore_amount"`
		BiteBonus     float64 `json:"bite_bonus"`
		TrophyBonus   float64 `json:"trophy_bonus"`
		BlueBonus     float64 `json:"blue_bonus"`
		Enabled       bool    `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		httpError(w, 400, "参数错误")
		return
	}
	itemID := strings.TrimSpace(req.ItemID)
	if itemID == "" {
		httpError(w, 400, "缺少 item_id")
		return
	}
	if req.XPPeak < 0 || req.XPPeak > 5 {
		httpError(w, 400, "经验加成需在 0~5（0.25 = +25%）")
		return
	}
	if req.DurationSec < 0 || req.DurationSec > 86400*7 {
		httpError(w, 400, "时长需在 0~7 天")
		return
	}
	if req.RestoreAmount < 0 || req.RestoreAmount > 1000 {
		httpError(w, 400, "恢复量需在 0~1000")
		return
	}
	if req.BiteBonus < 0 || req.BiteBonus > 1 {
		httpError(w, 400, "鱼口加成需在 0~1（0.2 = +20%）")
		return
	}
	if req.TrophyBonus < 0 || req.TrophyBonus > 1 {
		httpError(w, 400, "奖杯鱼概率加成需在 0~1")
		return
	}
	if req.BlueBonus < 0 || req.BlueBonus > 1 {
		httpError(w, 400, "蓝冠鱼概率加成需在 0~1")
		return
	}
	// 恢复分类必须与 consumableRestoreTarget 支持的一致：
	// food→饱食、coffee→精力、tea→舒适、cocoa→饱食+精力、medicine→健康。
	if k := strings.TrimSpace(req.RestoreKind); k != "" && k != "food" && k != "coffee" &&
		k != "tea" && k != "cocoa" && k != "medicine" {
		httpError(w, 400, "恢复类型无效（food/coffee/tea/cocoa/medicine）")
		return
	}
	c := store.ConsumableEffectConfig{
		ItemID: itemID, NameZH: strings.TrimSpace(req.NameZH), Category: strings.TrimSpace(req.Category),
		XPPeak: req.XPPeak, DurationSec: req.DurationSec,
		RestoreKind: strings.TrimSpace(req.RestoreKind), RestoreAmount: req.RestoreAmount,
		BiteBonus: req.BiteBonus, TrophyBonus: req.TrophyBonus, BlueBonus: req.BlueBonus,
		Enabled: req.Enabled, UpdatedBy: adminOf(r), UpdatedAt: time.Now().Unix(),
	}
	if err := s.db.ConsumableEffectConfigSet(r.Context(), c); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	_ = s.db.QueuePush(r.Context(), mustJSON(map[string]any{"op": "reload_consumable_effects"}))
	_ = s.db.AuditLogWrite(r.Context(), adminOf(r), "consumable_effect_save", itemID,
		strings.TrimSpace(req.RestoreKind))
	writeJSON(w, map[string]any{"ok": true, "queued": true})
}

// handleConsumableEffectReset DELETE /api/consumable/effects?item_id=X —— 删除覆盖，回退内置默认。
func (s *Server) handleConsumableEffectReset(w http.ResponseWriter, r *http.Request) {
	itemID := strings.TrimSpace(r.URL.Query().Get("item_id"))
	if itemID == "" {
		httpError(w, 400, "缺少 item_id")
		return
	}
	if err := s.db.ConsumableEffectConfigDelete(r.Context(), itemID); err != nil {
		httpError(w, 500, err.Error())
		return
	}
	_ = s.db.QueuePush(r.Context(), mustJSON(map[string]any{"op": "reload_consumable_effects"}))
	_ = s.db.AuditLogWrite(r.Context(), adminOf(r), "consumable_effect_reset", itemID, "")
	writeJSON(w, map[string]any{"ok": true, "queued": true})
}
