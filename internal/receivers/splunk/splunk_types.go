package splunk

import "encoding/xml"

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
