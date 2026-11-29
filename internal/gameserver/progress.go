package gameserver

import (
	"context"
	"sync"

	"rf4server/internal/store"
)

// 等级曲线，最高 58 级。
// defaultLevelXPReq[n] 是从 n+1 升到 n+2 所需经验；xp 是累计值，
// 等级由 levelForXp 重算。写点处另行保证等级不下降。
var defaultLevelXPReq = []int64{
	300, 400, 500, 800, 1000, 1500, 3000, 5000, 7500, 11000,
	18000, 31000, 45000, 55000, 80000, 90000, 100000, 150000, 200000, 400000,
	600000, 800000, 900000, 1000000, 1300000, 1500000, 1900000, 2200000, 2500000, 3000000,
	4100000, 5000000, 6000000, 7000000, 9000000, 11000000, 13000000, 15000000, 19000000, 22000000,
	45000000, 58500000, 67500000, 75000000, 90000000, 112000000, 135000000, 180000000, 240000000, 300000000,
	380000000, 480000000, 600000000, 740000000, 890000000, 1060000000, 1250000000,
}

// maxLevel 是等级上限；由曲线表长度派生（表长+1），默认 58。
const maxLevel = int64(58)

// 曲线运行时覆盖：管理后台保存后热更新。未加载/加载失败时回退 defaultLevelXPReq。
var (
	levelXPMu     sync.RWMutex
	levelXPReqCur = defaultLevelXPReq
)

// currentLevelXPReq 返回当前生效的曲线（并发安全，返回切片副本的只读引用）。
func currentLevelXPReq() []int64 {
	levelXPMu.RLock()
	req := levelXPReqCur
	levelXPMu.RUnlock()
	if len(req) == 0 {
		return defaultLevelXPReq
	}
	return req
}

// SetLevelXPReq 替换生效曲线；空表回退默认。长度决定等级上限。
func SetLevelXPReq(req []int64) {
	levelXPMu.Lock()
	if len(req) == 0 {
		levelXPReqCur = defaultLevelXPReq
	} else {
		cp := make([]int64, len(req))
		copy(cp, req)
		levelXPReqCur = cp
	}
	levelXPMu.Unlock()
}

// currentMaxLevel 返回当前曲线的等级上限（表长+1，至少 2）。
func currentMaxLevel() int64 {
	n := int64(len(currentLevelXPReq())) + 1
	if n < 2 {
		return 2
	}
	return n
}

// LoadLevelXPConfig 从玩家库读取覆盖配置并热更新到运行时曲线。
// 表为空或读取失败时回退内置默认；缺行用默认值补齐（表内行按 level 覆盖）。
func (s *Server) LoadLevelXPConfig(ctx context.Context) {
	if s == nil || s.DB == nil {
		return
	}
	rows, err := s.DB.LevelXPConfigs(ctx)
	if err != nil {
		if s.log != nil {
			s.log.Warn("升级经验配置读取失败，沿用内置曲线", "err", err)
		}
		return
	}
	req := make([]int64, len(defaultLevelXPReq))
	copy(req, defaultLevelXPReq)
	for _, row := range rows {
		if row.Level < 1 || row.ReqXP < 0 {
			continue
		}
		idx := int(row.Level - 1)
		if idx < len(req) {
			req[idx] = row.ReqXP
		} else if idx == len(req) {
			// 配置表多出一行 → 扩展一个等级上限。
			req = append(req, row.ReqXP)
		}
	}
	SetLevelXPReq(req)
	if s.log != nil {
		s.log.Info("升级经验配置已加载", "levels", len(req))
	}
}

// LevelXPConfigRows 供管理 API 展示：当前生效曲线 + 逐行覆盖状态。
// db 可为 nil（此时返回纯运行时曲线）。
func LevelXPConfigRows(ctx context.Context, db *store.DB) []store.LevelXPConfig {
	def := currentLevelXPReq()
	rows := make([]store.LevelXPConfig, len(def))
	for i, v := range def {
		rows[i] = store.LevelXPConfig{Level: int64(i + 1), ReqXP: v}
	}
	if db != nil {
		if saved, err := db.LevelXPConfigs(ctx); err == nil {
			for _, r := range saved {
				idx := int(r.Level - 1)
				if idx >= 0 && idx < len(rows) {
					rows[idx] = r
				}
			}
		}
	}
	return rows
}

// baseXp 返回升到指定等级所需的累计经验；超过上限时返回全表累计值。
func baseXp(level int64) int64 {
	if level <= 1 {
		return 0
	}
	req := currentLevelXPReq()
	var sum int64
	for i := int64(0); i <= level-2 && int(i) < len(req); i++ {
		sum += req[i]
	}
	return sum
}

// levelForXp 由累计经验反推等级，结果最高为当前曲线上限。
func levelForXp(xp int64) int64 {
	req := currentLevelXPReq()
	level := int64(1)
	var acc int64
	for i := 0; i < len(req); i++ {
		if xp < acc+req[i] {
			return level
		}
		acc += req[i]
		level++
	}
	return level
}

// nextLevelReq(L) 升下一级所需（越界取末值）。
func nextLevelReq(level int64) int64 {
	req := currentLevelXPReq()
	if len(req) == 0 {
		return 0
	}
	idx := level - 1
	if idx < 0 {
		return req[0]
	}
	if int(idx) >= len(req) {
		return req[len(req)-1]
	}
	return req[idx]
}

// skillPointsForLevel 从 L-1 升到 L 新增技能点。
func skillPointsForLevel(level int64) int64 {
	switch {
	case level < 20:
		return 1
	case level < 30:
		return 2
	case level < 40:
		return 3
	case level < 50:
		return 4
	default:
		return 5
	}
}

// skillPointsTotal(L) = Σ(L=2..L)。
func skillPointsTotal(level int64) int64 {
	var sum int64
	for l := int64(2); l <= level; l++ {
		sum += skillPointsForLevel(l)
	}
	return sum
}
