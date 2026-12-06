package model

// SingboxInbound is one inbound rendered into the sing-box config.json the
// panel supervises; FrontDomain is the SNI the nginx 443 front routes here.
// SingboxInboundTag identifies one sing-box inbound attached to a client.
type SingboxInboundTag struct {
	Tag      string `json:"tag"`
	Protocol string `json:"protocol"`
}

type SingboxInbound struct {
	Id          int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Tag         string `json:"tag" form:"tag" gorm:"uniqueIndex" validate:"required" example:"sb-anytls-20443"`
	TlsId       *int   `json:"tlsId" form:"tlsId" gorm:"column:tls_id;index"`
	Protocol    string `json:"protocol" form:"protocol" gorm:"index" validate:"required" example:"anytls"`
	Listen      string `json:"listen" form:"listen" example:"127.0.0.1"`
	Port        int    `json:"port" form:"port" gorm:"index" validate:"omitempty,gte=0,lte=65535" example:"20443"`
	FrontDomain string `json:"frontDomain" form:"frontDomain" gorm:"column:front_domain;index" example:"hy.example.com"`
	FrontPort   int    `json:"frontPort" form:"frontPort" gorm:"column:front_port;default:0" example:"443"`
	Enable      bool   `json:"enable" form:"enable" gorm:"default:true" example:"true"`

	Security                 string `json:"security" form:"security" validate:"omitempty,oneof=none tls reality" example:"tls"`
	Network                  string `json:"network" form:"network" gorm:"default:tcp" example:"tcp"`
	Path                     string `json:"path" form:"path" example:"/ws"`
	HostHeader               string `json:"hostHeader" form:"hostHeader" gorm:"column:host_header"`
	GrpcServiceName          string `json:"grpcServiceName" form:"grpcServiceName" gorm:"column:grpc_service_name"`
	WsMaxEarlyData           int    `json:"wsMaxEarlyData" form:"wsMaxEarlyData" gorm:"column:ws_max_early_data"`
	WsEarlyDataHeader        string `json:"wsEarlyDataHeader" form:"wsEarlyDataHeader" gorm:"column:ws_early_data_header"`
	Multiplex                bool   `json:"multiplex" form:"multiplex" gorm:"default:false"`
	MultiplexProtocol        string `json:"multiplexProtocol" form:"multiplexProtocol" gorm:"column:multiplex_protocol"`
	MultiplexMaxStreams      int    `json:"multiplexMaxStreams" form:"multiplexMaxStreams" gorm:"column:multiplex_max_streams"`
	Sniff                    bool   `json:"sniff" form:"sniff" gorm:"default:false"`
	SniffOverrideDestination bool   `json:"sniffOverrideDestination" form:"sniffOverrideDestination" gorm:"column:sniff_override_destination;default:false"`
	DomainStrategy           string `json:"domainStrategy" form:"domainStrategy" gorm:"column:domain_strategy"`
	Detour                   string `json:"detour" form:"detour"`
	Masquerade               string `json:"masquerade" form:"masquerade"`
	IdleCheckInterval        string `json:"idleCheckInterval" form:"idleCheckInterval" gorm:"column:idle_check_interval"`
	IdleTimeout              string `json:"idleTimeout" form:"idleTimeout" gorm:"column:idle_timeout"`
	MinIdleSession           int    `json:"minIdleSession" form:"minIdleSession" gorm:"column:min_idle_session"`
	Heartbeat                string `json:"heartbeat" form:"heartbeat"`
	PaddingMode              string `json:"paddingMode" form:"paddingMode" gorm:"column:padding_mode"`
	PaddingScheme            string `json:"paddingScheme" form:"paddingScheme" gorm:"column:padding_scheme;type:text"`
	Sni                      string `json:"sni" form:"sni" example:"hy.example.com"`
	Alpn                     string `json:"alpn" form:"alpn" example:"h2,http/1.1"`
	CertFile                 string `json:"certFile" form:"certFile" gorm:"column:cert_file"`
	KeyFile                  string `json:"keyFile" form:"keyFile" gorm:"column:key_file"`

	RealityDest       string `json:"realityDest" form:"realityDest" gorm:"column:reality_dest" example:"www.bing.com:443"`
	RealityPrivateKey string `json:"realityPrivateKey" form:"realityPrivateKey" gorm:"column:reality_private_key"`
	RealityShortIds   string `json:"realityShortIds" form:"realityShortIds" gorm:"column:reality_short_ids"`

	Method            string `json:"method" form:"method" example:"2022-blake3-aes-128-gcm"`
	Password          string `json:"password" form:"password"`
	UpMbps            int    `json:"upMbps" form:"upMbps" gorm:"column:up_mbps" example:"0"`
	DownMbps          int    `json:"downMbps" form:"downMbps" gorm:"column:down_mbps" example:"0"`
	ObfsType          string `json:"obfsType" form:"obfsType" gorm:"column:obfs_type"`
	ObfsPassword      string `json:"obfsPassword" form:"obfsPassword" gorm:"column:obfs_password"`
	CongestionControl string `json:"congestionControl" form:"congestionControl" gorm:"column:congestion_control"`
	ZeroRtt           bool   `json:"zeroRtt" form:"zeroRtt" gorm:"column:zero_rtt"`
	HandshakeServer   string `json:"handshakeServer" form:"handshakeServer" gorm:"column:handshake_server"`
	HandshakePort     int    `json:"handshakePort" form:"handshakePort" gorm:"column:handshake_port"`
	Version           string `json:"version" form:"version" gorm:"default:1" example:"3"`
	WildcardSni       bool   `json:"wildcardSni" form:"wildcardSni" gorm:"column:wildcard_sni"`
	StrictMode        bool   `json:"strictMode" form:"strictMode" gorm:"column:strict_mode"`

	TunAddress       string `json:"tunAddress" form:"tunAddress" gorm:"column:tun_address"`
	TunMtu           int    `json:"tunMtu" form:"tunMtu" gorm:"column:tun_mtu"`
	TunStack         string `json:"tunStack" form:"tunStack" gorm:"column:tun_stack"`
	CloudflaredToken string `json:"cloudflaredToken" form:"cloudflaredToken" gorm:"column:cloudflared_token"`
	DirectNetwork    string `json:"directNetwork" form:"directNetwork" gorm:"column:direct_network"`

	// Settings carries protocol extras the typed columns above do not cover.
	Settings string `json:"settings" form:"settings"`

	CreatedAt int64 `json:"createdAt" gorm:"autoCreateTime:milli" example:"1700000000"`
	UpdatedAt int64 `json:"updatedAt" gorm:"autoUpdateTime:milli" example:"1700000000"`
}

// SingboxClient is one credential row of a sing-box inbound; Name is the
// email the core reports stats under.
type SingboxClient struct {
	Id        int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	InboundId int    `json:"inboundId" form:"inboundId" gorm:"index;index:idx_singbox_client_name,priority:1" example:"1"`
	Name      string `json:"name" form:"name" gorm:"index:idx_singbox_client_name,priority:2" validate:"required" example:"user1"`
	SubId     string `json:"subId" form:"subId" gorm:"column:sub_id;index" example:"i7tvdpeffi0hvvf1"`
	UUID      string `json:"uuid" form:"uuid" gorm:"column:uuid" example:"6f4a…"`
	Password  string `json:"password" form:"password"`
	Flow      string `json:"flow" form:"flow"`
	Enable    bool   `json:"enable" form:"enable" gorm:"default:true" example:"true"`

	ExpiryTime int64 `json:"expiryTime" form:"expiryTime"`
	Up         int64 `json:"up" form:"up"`
	Down       int64 `json:"down" form:"down"`

	CreatedAt int64 `json:"createdAt" gorm:"autoCreateTime:milli" example:"1700000000"`
	UpdatedAt int64 `json:"updatedAt" gorm:"autoUpdateTime:milli" example:"1700000000"`
}
