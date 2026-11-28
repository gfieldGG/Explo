package playlist

import (
	"os"
	"testing"
)

func TestResolveDownloadLocation(t *testing.T) {
	tests := []struct {
		name       string
		file       map[string]string
		env        map[string]string
		wantDir    string
		wantSubDir bool
	}{
		{name: "defaults", wantDir: "/data/", wantSubDir: true},
		{
			name:    "environment over defaults",
			env:     map[string]string{"DOWNLOAD_DIR": "/env/", "USE_SUBDIRECTORY": "false"},
			wantDir: "/env/",
		},
		{
			name:       "file over environment",
			file:       map[string]string{"DOWNLOAD_DIR": "/file/", "USE_SUBDIRECTORY": "true"},
			env:        map[string]string{"DOWNLOAD_DIR": "/env/", "USE_SUBDIRECTORY": "false"},
			wantDir:    "/file/",
			wantSubDir: true,
		},
		{
			name:       "empty file value falls through",
			file:       map[string]string{"DOWNLOAD_DIR": ""},
			env:        map[string]string{"DOWNLOAD_DIR": "/env/"},
			wantDir:    "/env/",
			wantSubDir: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DOWNLOAD_DIR", "")
			t.Setenv("USE_SUBDIRECTORY", "")
			unsetenv(t, "DOWNLOAD_DIR", "USE_SUBDIRECTORY")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			dir, subDir, err := resolveDownloadLocation(tt.file)
			if err != nil {
				t.Fatalf("resolveDownloadLocation: %v", err)
			}
			if dir != tt.wantDir || subDir != tt.wantSubDir {
				t.Errorf("got (%q, %t), want (%q, %t)", dir, subDir, tt.wantDir, tt.wantSubDir)
			}
		})
	}
}

func TestResolveDownloadLocationInvalidBool(t *testing.T) {
	if _, _, err := resolveDownloadLocation(map[string]string{"USE_SUBDIRECTORY": "maybe"}); err == nil {
		t.Fatal("expected an error for an invalid USE_SUBDIRECTORY")
	}
}

// unsetenv removes keys from the environment; t.Setenv beforehand restores them after the test.
func unsetenv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
}
