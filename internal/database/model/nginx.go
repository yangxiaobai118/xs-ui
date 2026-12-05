package model

// NginxFront is the single 443-entry row: nginx reads the SNI, the map picks
// the panel, the subscription server or an inbound backend.
type NginxFront struct {
	Id              int    `json:"id" form:"id" gorm:"primaryKey" example:"1"`
	Enable          bool   `json:"enable" form:"enable" example:"true"`
	Mode            string `json:"mode" form:"mode" gorm:"default:stream" example:"stream"`
	HTTPPort        int    `json:"httpPort" form:"httpPort" gorm:"column:http_port;default:80" example:"80"`
	HTTPSPort       int    `json:"httpsPort" form:"httpsPort" gorm:"column:https_port;default:443" example:"443"`
	InternalTLSPort int    `json:"internalTlsPort" form:"internalTlsPort" gorm:"column:internal_tls_port;default:8443" example:"8443"`
	PanelDomain     string `json:"panelDomain" form:"panelDomain" gorm:"column:panel_domain" example:"panel.example.com"`
	SubDomain       string `json:"subDomain" form:"subDomain" gorm:"column:sub_domain" example:"sub.example.com"`
	SubPath         string `json:"subPath" form:"subPath" gorm:"column:sub_path;default:/sub/" example:"/sub/"`
	CertFile        string `json:"certFile" form:"certFile" gorm:"column:cert_file"`
	KeyFile         string `json:"keyFile" form:"keyFile" gorm:"column:key_file"`
	FallbackRoot    string `json:"fallbackRoot" form:"fallbackRoot" gorm:"column:fallback_root" example:"/usr/local/xs-ui/fallback"`
	FallbackUpstr   string `json:"fallbackUpstream" form:"fallbackUpstream" gorm:"column:fallback_upstream" example:"https://www.bing.com"`
	ExtraSites      string `json:"extraSites" form:"extraSites" gorm:"column:extra_sites;type:text"`
	HSTS            bool   `json:"hsts" form:"hsts" example:"true"`
	HTTP2           bool   `json:"http2" form:"http2" gorm:"default:true" example:"true"`
	Gzip            bool   `json:"gzip" form:"gzip" gorm:"default:true" example:"true"`
	OCSP            bool   `json:"ocsp" form:"ocsp" gorm:"default:false" example:"false"`
	UDPPort         int    `json:"udpPort" form:"udpPort" gorm:"column:udp_port;default:0" example:"443"`
	UDPTarget       string `json:"udpTarget" form:"udpTarget" gorm:"column:udp_target" example:"127.0.0.1:22153"`
	UDPForwards     string `json:"udpForwards" form:"udpForwards" gorm:"column:udp_forwards;type:text"`
	UpdatedAt       int64  `json:"updatedAt" gorm:"autoUpdateTime:milli"`
}

// NginxRoute maps one SNI to a backend; Front rows are rebuilt from the
// sing-box and xray inbounds that declare a front domain.
type NginxRoute struct {
	Id        int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Domain    string `json:"domain" form:"domain" gorm:"uniqueIndex" validate:"required" example:"hy.example.com"`
	Backend   string `json:"backend" form:"backend" example:"127.0.0.1:20443"`
	Kind      string `json:"kind" form:"kind" gorm:"default:custom" example:"inbound"`
	Root      string `json:"root" form:"root" gorm:"column:root"`
	CertFile  string `json:"certFile" form:"certFile" gorm:"column:cert_file"`
	KeyFile   string `json:"keyFile" form:"keyFile" gorm:"column:key_file"`
	Locations string `json:"locations" form:"locations" gorm:"column:locations"`
	Note      string `json:"note" form:"note"`
	Enable    bool   `json:"enable" form:"enable" gorm:"default:true" example:"true"`
	CreatedAt int64  `json:"createdAt" gorm:"autoCreateTime:milli" example:"1700000000"`
	UpdatedAt int64  `json:"updatedAt" gorm:"autoUpdateTime:milli" example:"1700000000"`
}
