package version

var (
	version   = "V1.0"
	buildDate = "1970-01-01T00:00:00Z" // build date in ISO8601 format, output of $(date -u +'%Y-%m-%dT%H:%M:%SZ')
	auther    = "gcg"
	commit    = "xxxxxxxx"
)

type Info struct {
	Version   string `json:"version"`
	BuildDate string `json:"buildDate"`
	Auther    string `json:"auther"`
	Commit    string `json:"commit"`
}

// String returns info as a human-friendly version string.
func (info Info) String() string {
	return info.Version
}

func Get() Info {
	return Info{
		Version:   version,
		BuildDate: buildDate,
		Auther:    auther,
		Commit:    commit,
	}
}
