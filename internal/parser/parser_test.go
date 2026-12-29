package parser

import "testing"

func TestParseImageNameTag(t *testing.T) {
	tests := []struct {
		input    string
		wantName string
		wantTag  string
	}{
		{"nginx:latest", "nginx", "latest"},
		{"localhost:5000/img:v1", "localhost:5000/img", "v1"},
		{"localhost:5000/img", "localhost:5000/img", "latest"},
		{"ubuntu", "ubuntu", "latest"},
		{"repo:5000/myimage:v2.0", "repo:5000/myimage", "v2.0"},
		{"myregistry.io/org/image:1.2.3", "myregistry.io/org/image", "1.2.3"},
		{"", "", "latest"},
		{":latest", "", "latest"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			name, tag := ParseImageNameTag(tt.input)
			if name != tt.wantName {
				t.Errorf("ParseImageNameTag(%q) name = %q, want %q", tt.input, name, tt.wantName)
			}
			if tag != tt.wantTag {
				t.Errorf("ParseImageNameTag(%q) tag = %q, want %q", tt.input, tag, tt.wantTag)
			}
		})
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"1.5GB", 1.5 * 1024 * 1024 * 1024},
		{"500MB", 500 * 1024 * 1024},
		{"1024KB", 1024 * 1024},
		{"512B", 512},
		{"", 0},
		{"invalid", 0},
		{"2GB", 2 * 1024 * 1024 * 1024},
		{"100mb", 100 * 1024 * 1024},
		{"3.14 KB", 3215},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ParseSize(tt.input)
			// Allow small floating point tolerance
			diff := got - tt.want
			if diff < 0 {
				diff = -diff
			}
			if diff > 2 {
				t.Errorf("ParseSize(%q) = %d, want %d (diff %d)", tt.input, got, tt.want, diff)
			}
		})
	}
}

func TestParseDockerImagesOutput(t *testing.T) {
	input := `nginx:latest   sha256:abc123   187.6MB   2024-01-15
redis:7.2      sha256:def456   138.2MB   2024-01-14
<none>         sha256:ghi789   50MB      2024-01-13
ubuntu         sha256:jkl012   77.8MB    2024-01-12

`

	images := ParseDockerImagesOutput(input)
	if len(images) != 3 {
		t.Fatalf("ParseDockerImagesOutput returned %d images, want 3", len(images))
	}

	// Check first image
	if images[0].Name != "nginx" {
		t.Errorf("images[0].Name = %q, want %q", images[0].Name, "nginx")
	}
	if images[0].Tag != "latest" {
		t.Errorf("images[0].Tag = %q, want %q", images[0].Tag, "latest")
	}

	// Check that <none> was skipped
	for _, img := range images {
		if img.Name == "<none>" {
			t.Error("ParseDockerImagesOutput should skip <none> entries")
		}
	}

	// Check third image (no tag → latest)
	if images[2].Name != "ubuntu" {
		t.Errorf("images[2].Name = %q, want %q", images[2].Name, "ubuntu")
	}
	if images[2].Tag != "latest" {
		t.Errorf("images[2].Tag = %q, want %q", images[2].Tag, "latest")
	}
}
