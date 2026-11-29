-- 咖啡厅巨物补贴黑名单：按 fish_key 排除巨物补贴。
-- 命中的巨物仍正常进入长期位候选池，但不再给予重量级补贴（subsidy=0）。
-- 与按水域的悬赏黑名单（cafe_bounty_blacklist，排除进池）互不影响：
-- 这里是「进池但不补贴」，那里是「不进池」。
CREATE TABLE IF NOT EXISTS cafe_giant_subsidy_blacklist (
    fish_key TEXT PRIMARY KEY,
    name_zh  TEXT NOT NULL DEFAULT ''
);
