package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPKUpdateWaitsForJobsAndUsesSystemInstaller(t *testing.T) {
	for _, installerFails := range []bool{false, true} {
		t.Run(fmt.Sprint("installerFails=", installerFails), func(t *testing.T) {
			apk := []byte("Android package fixture")
			digest := sha256.Sum256(apk)
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/apk" {
					w.Write(apk)
					return
				}
				json.NewEncoder(w).Encode(release{Tag: "v0.8.1", Assets: []releaseAsset{
					{Name: "PureAgent-windows-amd64.exe", URL: server.URL + "/wrong-platform"},
					{Name: "PureAgent-android.apk", URL: server.URL + "/apk", Digest: "sha256:" + hex.EncodeToString(digest[:])},
				}})
			}))
			defer server.Close()
			directory := t.TempDir()
			personal := filepath.Join(directory, "session.json")
			if err := os.WriteFile(personal, []byte("existing session"), 0600); err != nil {
				t.Fatal(err)
			}
			waiting, finishJobs := make(chan struct{}), make(chan struct{})
			installed, resumed := false, false
			updater := NewAPK(context.Background(), "v0.8.0", filepath.Join(directory, "cache"), Lifecycle{
				WaitForJobs: func() { close(waiting); <-finishJobs },
				ResumeJobs:  func() { resumed = true },
			}, func(path string) error {
				installed = true
				content, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(content, apk) || filepath.Ext(path) != ".apk" {
					return fmt.Errorf("installer did not receive the original APK: %v", err)
				}
				if installerFails {
					return fmt.Errorf("system installer unavailable")
				}
				return nil
			})
			updater.client.Transport = releaseTransport{endpoint: server.URL + "/release"}
			result := make(chan error, 1)
			go func() { result <- updater.run() }()
			select {
			case <-waiting:
			case err := <-result:
				t.Fatalf("update ended before waiting for generation: %v", err)
			}
			if installed {
				t.Fatal("installer opened while generation was running")
			}
			close(finishJobs)
			err := <-result
			if (err != nil) != installerFails || !installed || !resumed {
				t.Fatalf("installation did not resume generation correctly: %v, installed=%v, resumed=%v", err, installed, resumed)
			}
			content, err := os.ReadFile(personal)
			if err != nil || string(content) != "existing session" {
				t.Fatal("APK update changed application data")
			}
		})
	}
}

func TestAPKUpdateDoesNotInstallDesktopRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(release{Tag: "v0.8.1", Assets: []releaseAsset{{Name: "PureAgent-windows-amd64.exe", URL: "/windows"}}})
	}))
	defer server.Close()
	updater := NewAPK(context.Background(), "v0.8.0", t.TempDir(), Lifecycle{}, func(string) error {
		t.Fatal("Android attempted to install a desktop executable")
		return nil
	})
	updater.client.Transport = releaseTransport{endpoint: server.URL}
	if err := updater.run(); err == nil || !strings.Contains(err.Error(), "Android 安装包") {
		t.Fatalf("missing APK was not explained: %v", err)
	}
}
