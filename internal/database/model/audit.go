package model

// AuditLog records an operator action taken from the panel's operations page
// or a service control endpoint.
type AuditLog struct {
	Id     int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	At     int64  `json:"at" gorm:"autoCreateTime:milli;index"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}
