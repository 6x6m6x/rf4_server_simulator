-- 消耗品效果配置：后台可编辑酒类/饮料/食品/药品的效果。
--
-- 设计原则：**空表 = 现有行为完全不变**。
-- 未配置的物品继续走 gameserver 内置硬编码（drink_rules.go 的类别档位与
-- officialDrinkBonuses 官方酒表、consumableRestoreForItem 的恢复分类），
-- 只有后台显式保存过的物品才用这里的值覆盖，避免升级后数值突变。
--
-- 字段：
--   category       分组（beer/wine/spirit/mead/coffee/tea/cocoa/food/medicine）
--   xp_peak        酒类经验加成峰值（0~5，如 0.25 = +25%），0 表示不启用
--   duration_sec   效果时长（秒），0 表示不启用
--   restore_kind   恢复目标（food/energy/comfort/health），空表示不启用
--   restore_amount 恢复量（饱食/精力按 0~1，舒适 0~1，健康 0~1）
--   bite_bonus     鱼口加成（0~1，如 0.2 = 鱼口权重 +20%），0 表示无
--   trophy_bonus   奖杯率加成（0~1，叠加到 TrophyLuck），0 表示无
--   enabled        总开关；置 0 时该物品回退内置默认
CREATE TABLE IF NOT EXISTS consumable_effect_config (
    item_id        TEXT PRIMARY KEY,
    name_zh        TEXT NOT NULL DEFAULT '',
    category       TEXT NOT NULL DEFAULT '',
    xp_peak        REAL NOT NULL DEFAULT 0 CHECK(xp_peak >= 0 AND xp_peak <= 5),
    duration_sec   INTEGER NOT NULL DEFAULT 0 CHECK(duration_sec >= 0),
    restore_kind   TEXT NOT NULL DEFAULT '',
    restore_amount REAL NOT NULL DEFAULT 0 CHECK(restore_amount >= 0),
    bite_bonus     REAL NOT NULL DEFAULT 0 CHECK(bite_bonus >= 0 AND bite_bonus <= 1),
    trophy_bonus   REAL NOT NULL DEFAULT 0 CHECK(trophy_bonus >= 0 AND trophy_bonus <= 1),
    enabled        INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
    updated_by     TEXT NOT NULL DEFAULT '',
    updated_at     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_consumable_effect_category ON consumable_effect_config(category);

-- 玩家身上由消耗品触发的临时效果（鱼口/奖杯）。
-- 与 drink_bonus_effect（逐瓶经验加成）并列：这里只管自定义加成，
-- 过期由读取时按 expires_at 懒清理，不依赖后台任务。
CREATE TABLE IF NOT EXISTS consumable_effect_buff (
    uid        INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK(kind IN ('bite','trophy')),
    value      REAL NOT NULL,
    expires_at INTEGER NOT NULL,
    PRIMARY KEY(uid, kind)
);
CREATE INDEX IF NOT EXISTS idx_consumable_effect_buff_exp ON consumable_effect_buff(expires_at);
