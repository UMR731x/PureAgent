package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// APKUpdater stages an Android package. Android's installer owns replacement,
// signature checks and the user's installation consent; app data stays in place.
type APKUpdater struct {
	mu        sync.Mutex
	state     State
	busy      bool
	ctx       context.Context
	client    *http.Client
	directory string
	lifecycle Lifecycle
	install   func(string) error
}

func NewAPK(ctx context.Context, version, directory string, lifecycle Lifecycle, install func(string) error) *APKUpdater {
	return &APKUpdater{
		state: State{Current: version, Phase: "idle"}, ctx: ctx, client: &http.Client{},
		directory: directory, lifecycle: lifecycle, install: install,
	}
}

func (u *APKUpdater) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		defer u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(u.state)
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		defer u.mu.Unlock()
		if !u.busy {
			u.busy = true
			u.state.Phase, u.state.Message = "checking", "正在检查 GitHub Release…"
			go func() {
				err := u.run()
				u.mu.Lock()
				defer u.mu.Unlock()
				u.busy = false
				if err != nil {
					u.state.Phase, u.state.Message = "error", err.Error()
				}
			}()
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(u.state)
	})
	return mux
}

func (u *APKUpdater) setPhase(phase, message string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Phase, u.state.Message = phase, message
}

func (u *APKUpdater) run() error {
	latest, err := fetchRelease(u.ctx, u.client)
	if err != nil {
		return err
	}
	u.mu.Lock()
	u.state.Latest, u.state.ReleaseURL = latest.Tag, latest.URL
	current := u.state.Current
	u.mu.Unlock()
	newer, err := newerVersion(latest.Tag, current)
	if err != nil {
		return err
	}
	if !newer {
		u.setPhase("latest", "已是最新版本")
		return nil
	}
	var apk releaseAsset
	for _, asset := range latest.Assets {
		if asset.Name == "PureAgent-android.apk" {
			apk = asset
			break
		}
	}
	if apk.URL == "" {
		return fmt.Errorf("此版本尚未提供 Android 安装包")
	}
	u.setPhase("downloading", fmt.Sprintf("正在下载 %s…", latest.Tag))
	if err := os.MkdirAll(u.directory, 0700); err != nil {
		return err
	}
	// Only the updater's previous staged package is replaced, never app data.
	path := filepath.Join(u.directory, "PureAgent.apk")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := download(u.ctx, u.client, apk, path, 0600); err != nil {
		os.Remove(path)
		return err
	}
	u.setPhase("waiting", "等待正在生成的任务完成，随后打开系统安装界面…")
	u.lifecycle.WaitForJobs()
	defer u.lifecycle.ResumeJobs()
	if err := u.install(path); err != nil {
		return fmt.Errorf("无法打开 Android 安装器：%w", err)
	}
	u.setPhase("ready", "安装包已下载，请在 Android 系统安装界面确认；覆盖安装会保留原有数据。")
	return nil
}
