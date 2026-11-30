package model

// SingboxTLS is a reusable sing-box TLS template. Server and Client hold the
// sing-box TLS options JSON used for inbounds and share links respectively.
type SingboxTLS struct {
	Id     int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Name   string `json:"name" form:"name"`
	Server string `json:"server" form:"server" gorm:"type:text"`
	Client string `json:"client" form:"client" gorm:"type:text"`
}
