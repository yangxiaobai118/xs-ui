package database

import (
	"context"
	"database/sql"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ReadSQLiteInboundsAndSettings reads the fields needed to preflight a restore
// from a staged SQLite file without opening the live database.
func ReadSQLiteInboundsAndSettings(dbPath string) ([]*model.Inbound, []model.Setting, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), `SELECT id, remark, tag, enable, listen, port, protocol, settings, stream_settings, node_id FROM inbounds ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var inbounds []*model.Inbound
	for rows.Next() {
		var inbound model.Inbound
		var nodeID sql.NullInt64
		if err := rows.Scan(&inbound.Id, &inbound.Remark, &inbound.Tag, &inbound.Enable, &inbound.Listen, &inbound.Port, &inbound.Protocol, &inbound.Settings, &inbound.StreamSettings, &nodeID); err != nil {
			return nil, nil, err
		}
		if nodeID.Valid {
			value := int(nodeID.Int64)
			inbound.NodeID = &value
		}
		inbounds = append(inbounds, &inbound)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	settingRows, err := db.QueryContext(context.Background(), `SELECT key, value FROM settings`)
	if err != nil {
		return nil, nil, err
	}
	defer settingRows.Close()
	var settings []model.Setting
	for settingRows.Next() {
		var setting model.Setting
		if err := settingRows.Scan(&setting.Key, &setting.Value); err != nil {
			return nil, nil, err
		}
		settings = append(settings, setting)
	}
	if err := settingRows.Err(); err != nil {
		return nil, nil, err
	}
	return inbounds, settings, nil
}
