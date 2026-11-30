-- 消耗品效果叠加规则（单行配置，id 固定 1）。
--
-- 默认两项都为 1（可叠加）= 既有行为完全不变：
--   经验加成：多瓶在效期内各自计 rate 后相加（drink_bonus_effect 逐瓶）。
--   自定义 buff：同 kind 后喝的刷新 value 与到期时间。
--
-- 置 0 时「一次只生效最强的一瓶」：
--   经验加成：只取当前 rate 最高的一瓶，其余不参与合计。
--   自定义 buff：同 kind 只保留数值最高的一条。
-- 恢复效果是即时结算、不进入叠加判定，不受本开关影响。
CREATE TABLE IF NOT EXISTS consumable_effect_settings (
    id               INTEGER PRIMARY KEY CHECK(id = 1),
    xp_stackable     INTEGER NOT NULL DEFAULT 1 CHECK(xp_stackable IN (0,1)),
    custom_stackable INTEGER NOT NULL DEFAULT 1 CHECK(custom_stackable IN (0,1))
);
INSERT OR IGNORE INTO consumable_effect_settings(id, xp_stackable, custom_stackable) VALUES(1, 1, 1);
