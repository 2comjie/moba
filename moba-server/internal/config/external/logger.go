package external

type LoggerConf struct {
	Path   string `json:"path"`
	Stdout bool   `json:"stdout"`
	Level  string `json:"level"`
}
