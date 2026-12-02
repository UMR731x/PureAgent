package androidapp

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"pureagent/internal/studio"
	"pureagent/internal/update"
	"pureagent/web"
)

func Run() error {
	mygo.App.SetName("PureAgent")
	directory, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	app, err := studio.New(filepath.Join(directory, "data"))
	if err != nil {
		return err
	}
	defer app.Close()
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	updater := update.NewAPK(ctx, "v"+mygo.App.Version(), filepath.Join(cache, "updates"),
		update.Lifecycle{WaitForJobs: app.WaitForUpdate, ResumeJobs: app.ResumeAfterUpdate}, mygo.Shell.OpenPath)
	pickedDirectory := filepath.Join(cache, "picked")
	mygo.BindAs("Android", &Actions{app: app, pickedDirectory: pickedDirectory})
	resources := http.NewServeMux()
	resources.Handle("GET /android/picked/", http.StripPrefix("/android/picked/", http.FileServer(http.Dir(pickedDirectory))))
	resources.Handle("/", app.Handler(web.Files, updater.Handler(), origin))
	if err := mygo.Protocol.Handle("mygo", withMobileFiles(resources)); err != nil {
		return err
	}
	defer mygo.Protocol.Unhandle("mygo")
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{Title: "PureAgent", URL: "mygo://localhost/"})
		window.Page().OnWillNavigate(func(event *mygo.NavigateEvent) {
			location, err := url.Parse(event.URL)
			if err == nil && (location.Scheme == "http" || location.Scheme == "https") && location.Host != "mygo.localhost" {
				event.PreventDefault()
				if err := mygo.Shell.OpenExternal(event.URL); err != nil {
					mygo.Dialog.Error("无法打开链接", err.Error())
				}
			}
		})
		window.Page().OnDidFailLoad(func(err *mygo.LoadError) { mygo.Dialog.Error("无法打开工作台", err.Error()) })
	})
	return mygo.App.Run()
}

// Actions exposes Android's document picker and clipboard to the app's own page.
type Actions struct {
	app             *studio.App
	pickedDirectory string
}

type PickedImage struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (actions *Actions) PickImages() ([]PickedImage, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择参考图", Multiple: true,
		Filters: []mygo.FileFilter{{Name: "图像", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "tif", "tiff", "gif", "heic", "heif"}}},
	})
	if err != nil {
		return nil, err
	}
	files := make([]PickedImage, 0, len(paths))
	for _, path := range paths {
		// MyGo's Android picker copies selected documents into cache/picked.
		// Stream these copies through the existing resource channel, keeping
		// binary images out of the JSON binding response.
		relative, _ := filepath.Rel(actions.pickedDirectory, path)
		location := url.URL{Path: "/android/picked/" + filepath.ToSlash(relative)}
		files = append(files, PickedImage{Name: filepath.Base(path), URL: location.String()})
	}
	return files, nil
}

func (actions *Actions) SaveImage(sessionID, assetID string) (bool, error) {
	asset, path, err := actions.app.AssetFile(sessionID, assetID)
	if err != nil {
		return false, err
	}
	saved, err := mygo.Dialog.SaveCopy(path, asset.Name)
	return saved != "", err
}

func (*Actions) WriteImage(png []byte) error { return mygo.Clipboard.WriteImage(png) }

func (*Actions) WriteText(text string) { mygo.Clipboard.WriteText(text) }
