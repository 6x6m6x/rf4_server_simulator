package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// LevelXPConfig 是一行的升级经验配置：从 level 升到 level+1 所需累计增量。
type LevelXPConfig struct {
	Level     int64  `json:"level"`
	ReqXP     int64  `json:"req_xp"`
	UpdatedBy string `json:"updated_by,omitempty"`
}

// LevelXPConfigs 返回全部配置行（按 level 升序）。空表返回空切片。
func (d *DB) LevelXPConfigs(ctx context.Context) ([]LevelXPConfig, error) {
	rows, err := d.SQL.QueryContext(ctx,
		`SELECT level, req_xp, updated_by FROM level_xp_config ORDER BY level`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LevelXPConfig, 0)
	for rows.Next() {
		var c LevelXPConfig
		if err := rows.Scan(&c.Level, &c.ReqXP, &c.UpdatedBy); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LevelXPConfigFor 读单行；不存在返回 ok=false。
func (d *DB) LevelXPConfigFor(ctx context.Context, level int64) (LevelXPConfig, bool, error) {
	var c LevelXPConfig
	err := d.SQL.QueryRowContext(ctx,
		`SELECT level, req_xp, updated_by FROM level_xp_config WHERE level=?`, level).
		Scan(&c.Level, &c.ReqXP, &c.UpdatedBy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return c, false, nil
		}
		return c, false, err
	}
	return c, true, nil
}

// SaveLevelXPConfig UPSERT 单行阈值。
func (d *DB) SaveLevelXPConfig(ctx context.Context, level, reqXP int64, by string) error {
	_, err := d.SQL.ExecContext(ctx, `
		INSERT INTO level_xp_config(level, req_xp, updated_ts, updated_by)
		VALUES(?,?,?,?)
		ON CONFLICT(level) DO UPDATE SET
		  req_xp=excluded.req_xp, updated_ts=excluded.updated_ts,
		  updated_by=excluded.updated_by`,
		level, reqXP, time.Now().Unix(), by)
	return err
}

// DeleteLevelXPConfig 删除一行覆盖，恢复内置默认。
func (d *DB) DeleteLevelXPConfig(ctx context.Context, level int64) error {
	_, err := d.SQL.ExecContext(ctx, `DELETE FROM level_xp_config WHERE level=?`, level)
	return err
}
