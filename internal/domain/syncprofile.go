package domain

type Side string

const (
	SideSource Side = "bambu"
	SideTarget Side = "orca"
)

type Exclusion struct {
	Model  string `yaml:"model"`
	Reason string `yaml:"reason"`
}

type SettingGroup struct {
	Settings []string `yaml:"settings"`
	Reason   string   `yaml:"reason"`
}

type RemovedItem struct {
	Setting string `yaml:"setting"`
	Item    string `yaml:"item"`
	Reason  string `yaml:"reason"`
}

type RemovedPreset struct {
	Name        string `yaml:"name"`
	Replacement string `yaml:"replacement"`
	Reason      string `yaml:"reason"`
}

type Resolution struct {
	Names   string `yaml:"names"`
	Setting string `yaml:"setting"`
	Take    Side   `yaml:"take"`
	Reason  string `yaml:"reason"`
}

// SyncProfile is the configuration of a vendor whose source already has the OrcaSlicer format.
type SyncProfile struct {
	Vendor       string            `yaml:"vendor"`
	BaseCommit   string            `yaml:"base_commit"`
	Exclusions   []Exclusion       `yaml:"excluded_models"`
	Renamed      map[string]string `yaml:"renamed_settings"`
	Unsupported  []SettingGroup    `yaml:"unsupported_settings"`
	RemovedItems []RemovedItem     `yaml:"removed_items"`
	Removed      []RemovedPreset   `yaml:"removed_presets"`
	Resolutions  []Resolution      `yaml:"resolutions"`
	Placeholders []string          `yaml:"placeholders"`
}
