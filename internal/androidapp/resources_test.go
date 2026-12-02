package androidapp

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"pureagent/internal/studio"
	"pureagent/web"
)

func TestAndroidBridgeHeadersAndOriginalUpload(t *testing.T) {
	app, err := studio.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	handler := withMobileFiles(app.Handler(web.Files, nil, origin))
	create := httptest.NewRecorder()
	handler.ServeHTTP(create, httptest.NewRequest("POST", "http://localhost/api/sessions", nil))
	var session studio.Session
	if err := json.Unmarshal(create.Body.Bytes(), &session); err != nil || session.ID == "" {
		t.Fatalf("create session: %s, %v", create.Body.String(), err)
	}
	original, err := web.Files.ReadFile("icon.png")
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.SetBoundary("PureAgentAndroidBoundary"); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", "参考原图.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(original)
	form.Close()
	for _, source := range []string{origin, "https://unrelated.example"} {
		request := httptest.NewRequest("POST", "http://localhost/api/sessions/"+session.ID+"/assets", bytes.NewReader(body.Bytes()))
		request.Header = http.Header{"content-type": {form.FormDataContentType()}, "origin": {source}}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if source != origin {
			if response.Code != http.StatusForbidden {
				t.Fatalf("lowercase Origin bypassed source check: %d", response.Code)
			}
			continue
		}
		if response.Code != http.StatusCreated {
			t.Fatalf("multipart upload: %d %s", response.Code, response.Body.String())
		}
		var asset studio.Asset
		if err := json.Unmarshal(response.Body.Bytes(), &asset); err != nil {
			t.Fatal(err)
		}
		download := httptest.NewRecorder()
		handler.ServeHTTP(download, httptest.NewRequest("GET", "http://localhost/api/sessions/"+session.ID+"/assets/"+asset.ID, nil))
		if download.Code != http.StatusOK || !bytes.Equal(download.Body.Bytes(), original) || asset.Name != "参考原图.png" {
			t.Fatal("Android upload did not preserve the original file and name")
		}
	}
}
