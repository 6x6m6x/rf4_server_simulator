-- 消耗品自定义效果增加「蓝冠鱼概率」类型（blue）。
-- 1) 配置表加 blue_bonus 列（00086 已发布，不能回改历史迁移）。
ALTER TABLE consumable_effect_config ADD COLUMN blue_bonus REAL NOT NULL DEFAULT 0;

-- 2) SQLite 不支持修改 CHECK 约束，按官方推荐重建 buff 表；数据照原样搬迁。
CREATE TABLE IF NOT EXISTS consumable_effect_buff_new (
    uid        INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK(kind IN ('bite','trophy','blue')),
    value      REAL NOT NULL,
    expires_at INTEGER NOT NULL,
    PRIMARY KEY(uid, kind)
);
INSERT OR REPLACE INTO consumable_effect_buff_new(uid,kind,value,expires_at)
    SELECT uid,kind,value,expires_at FROM consumable_effect_buff;
DROP TABLE consumable_effect_buff;
ALTER TABLE consumable_effect_buff_new RENAME TO consumable_effect_buff;
CREATE INDEX IF NOT EXISTS idx_consumable_effect_buff_exp ON consumable_effect_buff(expires_at);
