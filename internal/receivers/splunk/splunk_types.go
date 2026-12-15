package splunk

import "encoding/xml"

// The SplunkPodServer search which deploy on same Openshift Server
type SplunkPodServer struct {
	Name          string // The splunk name, default: splunk-s1-standalone
	Namespace     string // The namespace where splunk is deployed in, default: splunk-aosqe
	AuthType      string // http(insecure http),tls_mutual,tls_serveronly. Note: when authType==http, you can still access splunk via https://${splunk_route}
	Version       string // The splunk version: 8.2 or 9.0, default: 9.0
	HecToken      string // hec_token
	AdminUser     string // admin user
	AdminPassword string // admin Password
	ServiceName   string // http service name
	ServiceURL    string // http service URL
	HecRoute      string // hec route
	WebRoute      string // web route
	SplunkdRoute  string // splunkd route
	CaFile        string // The ca File
	KeyFile       string // The Key File
	CertFile      string // The cert File
	Passphrase    string // The passphase
}

// The secret used in CLF to splunk server
type ToSplunkSecret struct {
	Name       string // The secret name
	Namespace  string // The namespace where secret will be created
	HecToken   string // The Splunk hec_token
	CaFile     string // The collector ca_file
	KeyFile    string // The collector Key File
	CertFile   string // The collector cert File
	Passphrase string // The passphase for the collect key
}

// The splunk response  for a search request.  It includes batch id which can be used to fetch log records
type SplunkSearchResp struct {
	XMLName xml.Name `xml:"response"`
	Sid     string   `xml:"sid"`
}

// The log Record in splunk server which is sent out by collector
type SplunkLogRecord struct {
	Bkt           string   `json:"_bkt"`
	Cd            string   `json:"_cd"`
	IndexTime     string   `json:"_indextime"`
	Raw           string   `json:"_raw"`
	Serial        string   `json:"_serial"`
	Si            []string `json:"_si"`
	TagSourceType string   `json:"_sourcetype"`
	SubSecond     string   `json:"_subsecond"`
	Time          string   `json:"_time"`
	Host          string   `json:"host"`
	Index         string   `json:"index"`
	LineCount     string   `json:"lincount"`
	LogType       string   `json:"log_type"`
	Source        string   `json:"source"`
	SourceType    string   `json:"souretype"`
	SplunkServer  string   `json:"splunk_sever"`
}

// The splunk search result
type SplunkSearchResult struct {
	Preview    bool              `json:"preview"`
	InitOffset float64           `json:"init_offset"`
	Fields     []any             `json:"fields"`
	Messages   []any             `json:"messages"`
	Results    []SplunkLogRecord `json:"results"`
}
