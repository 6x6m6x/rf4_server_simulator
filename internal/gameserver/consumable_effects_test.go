package gameserver

import (
	"testing"
	"time"

	"rf4server/internal/store"
)

// 空表时必须完全回退内置硬编码，保证升级后行为不变。
func TestConsumableEffectFallbackToBuiltin(t *testing.T) {
	SetConsumableEffects(nil)
	defer SetConsumableEffects(nil)

	rule, ok := consumableEffectRule("ang_bottle") // 内置 beer: 5% / 5min
	if !ok {
		t.Fatal("ang_bottle 应识别为酒类")
	}
	if rule.Category != "beer" || rule.Peak != .05 || rule.Duration != 5*time.Minute {
		t.Fatalf("空表应回退内置 beer 规则，实际 %+v", rule)
	}

	kind, override, ok := consumableEffectRestore("big_coffee")
	if !ok || kind != "coffee" || override != 0 {
		t.Fatalf("空表应回退内置 coffee 恢复，实际 kind=%q override=%v ok=%v", kind, override, ok)
	}
}

// 配置覆盖：经验峰值/时长/恢复量按配置生效。
func TestConsumableEffectOverride(t *testing.T) {
	SetConsumableEffects([]store.ConsumableEffectConfig{
		{ItemID: "ang_bottle", Category: "beer", XPPeak: .5, DurationSec: 600, Enabled: true},
		{ItemID: "big_coffee", Category: "coffee", RestoreKind: "coffee", RestoreAmount: .8, Enabled: true},
		{ItemID: "apples", Category: "food", RestoreKind: "food", RestoreAmount: .25, Enabled: true},
	})
	defer SetConsumableEffects(nil)

	rule, ok := consumableEffectRule("ang_bottle")
	if !ok || rule.Peak != .5 || rule.Duration != 10*time.Minute {
		t.Fatalf("配置覆盖应生效，实际 %+v", rule)
	}

	kind, override, ok := consumableEffectRestore("big_coffee")
	if !ok || kind != "coffee" || override != .8 {
		t.Fatalf("恢复覆盖应生效，实际 kind=%q override=%v ok=%v", kind, override, ok)
	}

	// 未配置的物品仍回退内置。
	rule2, ok2 := consumableEffectRule("rd_ice_vine")
	if !ok2 || rule2.Peak != .25 {
		t.Fatalf("未配置物品应回退官方酒表 25%%，实际 %+v", rule2)
	}
}

// enabled=false 的行必须被忽略（回退内置）。
func TestConsumableEffectDisabledIgnored(t *testing.T) {
	SetConsumableEffects([]store.ConsumableEffectConfig{
		{ItemID: "ang_bottle", Category: "beer", XPPeak: .9, DurationSec: 600, Enabled: false},
	})
	defer SetConsumableEffects(nil)

	rule, _ := consumableEffectRule("ang_bottle")
	if rule.Peak != .05 {
		t.Fatalf("disabled 配置不应生效，实际 %+v", rule)
	}
}

// 只配了自定义效果（鱼口/奖杯）时，不应改变经验与恢复行为。
func TestConsumableEffectCustomOnlyKeepsBuiltin(t *testing.T) {
	SetConsumableEffects([]store.ConsumableEffectConfig{
		{ItemID: "apples", Category: "food", BiteBonus: .3, TrophyBonus: .1, DurationSec: 600, Enabled: true},
	})
	defer SetConsumableEffects(nil)

	kind, override, ok := consumableEffectRestore("apples")
	if !ok || kind != "food" || override != 0 {
		t.Fatalf("只配自定义效果时应保持内置恢复，实际 kind=%q override=%v", kind, override)
	}
	if _, isDrink := consumableEffectRule("apples"); isDrink {
		t.Fatal("apples 不应被识别为酒类")
	}
}

// 蓝冠/奖杯加成只写进配置缓存，不影响经验与恢复判定。
func TestConsumableEffectTrophyBlueOnly(t *testing.T) {
	SetConsumableEffects([]store.ConsumableEffectConfig{
		{ItemID: "ang_bottle", Category: "beer", XPPeak: .2, DurationSec: 300,
			TrophyBonus: .1, BlueBonus: .05, Enabled: true},
	})
	defer SetConsumableEffects(nil)

	cfg, ok := consumableEffectForItem("ang_bottle")
	if !ok {
		t.Fatal("配置应命中")
	}
	if cfg.TrophyBonus != .1 || cfg.BlueBonus != .05 {
		t.Fatalf("奖杯/蓝冠字段应原样保存，实际 %+v", cfg)
	}
	rule, isDrink := consumableEffectRule("ang_bottle")
	if !isDrink || rule.Peak != .2 || rule.Duration != 5*time.Minute {
		t.Fatalf("经验效果应仍按配置生效，实际 %+v", rule)
	}
}

// 物品名里的 NBSP/全角空格必须归一化成半角空格，否则普通空格搜索匹配不到。
func TestNormalizeConsumableName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Ruby\u00a0Diamond酒", "Ruby Diamond酒"},
		{"Kuban\u00a0Blanche酒", "Kuban Blanche酒"},
		{"全角\u3000空格", "全角 空格"},
		{"普通 空格", "普通 空格"},
		{"", ""},
	}
	for _, c := range cases {
		if got := normalizeConsumableName(c.in); got != c.want {
			t.Errorf("normalizeConsumableName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
