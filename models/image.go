package models

// ImageInfo represents a Docker image's metadata.
type ImageInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Tag     string `json:"tag"`
	Size    int64  `json:"size"`
	Created string `json:"created"`
}

// FullName returns the image reference in "name:tag" format.
func (i ImageInfo) FullName() string {
	return i.Name + ":" + i.Tag
}
