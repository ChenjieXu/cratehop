package models

// Manifest reports normalized references in first-seen order. An issue
// invalidates the entire batch. Entries with issues are never executed.
type Manifest struct {
	Images     []ImageInfo     `json:"images"`
	Duplicates int             `json:"duplicates"`
	Issues     []ManifestIssue `json:"issues"`
}

// Only return positions and stable codes. The input may contain a pasted secret.
type ManifestIssue struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

// Plan is the compact JSON format shared by the CLI and offline browser.
type Plan struct {
	Images     []string        `json:"images"`
	Duplicates int             `json:"duplicates"`
	Issues     []ManifestIssue `json:"issues"`
}

func (m Manifest) Plan() Plan {
	names := make([]string, len(m.Images))
	for i, image := range m.Images {
		names[i] = image.FullName()
	}
	return Plan{Images: names, Duplicates: m.Duplicates, Issues: m.Issues}
}
