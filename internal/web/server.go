// Package web is the window's page and the API behind it. Inside the app the
// requests never touch the network: WebView2 hands them straight to Go.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strconv"

	"github.com/Augiro/slem/internal/app"
	"github.com/Augiro/slem/internal/config"
	"github.com/Augiro/slem/internal/media"
	"github.com/Augiro/slem/internal/proc"
)

//go:embed static
var static embed.FS

// Host is what only the surrounding window can do.
type Host interface {
	PickFiles(extensions []string) ([]string, error)
	PickFolder(title string) (string, error)
	OpenURL(url string) error
}

// Info is fixed for the life of the program.
type Info struct {
	Version string `json:"version"`
	DataDir string `json:"dataDir"`
}

type request struct {
	Name     string          `json:"name"`
	Names    []string        `json:"names"`
	From     string          `json:"from"`
	To       string          `json:"to"`
	Key      string          `json:"key"`
	URL      string          `json:"url"`
	Title    string          `json:"title"`
	Volume   int             `json:"volume"`
	Start    float64         `json:"start"`
	End      float64         `json:"end"`
	Settings config.Settings `json:"settings"`
}

// Handler serves the page and API.
func Handler(a *app.App, host Host, info Info) http.Handler {
	files, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) { reply(w, a.State(), nil) })
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, _ *http.Request) { reply(w, info, nil) })
	mux.HandleFunc("GET /api/waveform", func(w http.ResponseWriter, r *http.Request) {
		points, _ := strconv.Atoi(r.URL.Query().Get("points"))
		wf, err := a.Waveform(r.URL.Query().Get("name"), points)
		reply(w, wf, err)
	})

	actions := map[string]func(request) (any, error){
		"start":   func(request) (any, error) { return nil, a.Start() },
		"stop":    func(request) (any, error) { a.Stop(); return nil, nil },
		"load":    func(q request) (any, error) { return nil, a.Load(q.Name) },
		"refresh": func(request) (any, error) { return nil, a.Refresh() },
		"import": func(request) (any, error) {
			paths, err := host.PickFiles(media.Extensions)
			if err != nil {
				return nil, err
			}
			return nil, a.Import(paths)
		},
		"importSlam": func(request) (any, error) {
			dir, err := host.PickFolder("Select your SLAM folder")
			if err != nil || dir == "" {
				return nil, err
			}
			return nil, a.ImportSLAM(dir)
		},
		"pickFolder": func(q request) (any, error) {
			dir, err := host.PickFolder(q.Title)
			return map[string]string{"path": dir}, err
		},
		"youtube":       func(q request) (any, error) { return nil, a.ImportYouTube(q.URL) },
		"youtubeUpdate": func(request) (any, error) { return nil, a.UpdateYouTube() },
		"delete":        func(q request) (any, error) { return nil, a.Delete(q.Names) },
		"rename":        func(q request) (any, error) { return nil, a.Rename(q.From, q.To) },
		"volume":        func(q request) (any, error) { return nil, a.SetVolume(q.Names, q.Volume) },
		"hotkey":        func(q request) (any, error) { return nil, a.SetHotkey(q.Names, q.Key) },
		"trim":          func(q request) (any, error) { return nil, a.SetTrim(q.Name, q.Start, q.End) },
		"preview":       func(q request) (any, error) { return nil, a.Preview(q.Name, q.Start, q.End) },
		"stopPreview":   func(request) (any, error) { a.StopPreview(); return nil, nil },
		"settings":      func(q request) (any, error) { return nil, a.SaveSettings(q.Settings) },
		"installCable":  func(request) (any, error) { return nil, a.InstallCable() },
		"testCable":     func(request) (any, error) { return nil, a.TestCable() },
		"reveal": func(q request) (any, error) {
			path, isDir, err := a.FilePath(q.Name)
			if err != nil {
				return nil, err
			}
			return nil, proc.Reveal(path, isDir)
		},
		"openData":    func(request) (any, error) { return nil, proc.Reveal(info.DataDir, true) },
		"openVBCable": func(request) (any, error) { return nil, host.OpenURL("https://vb-audio.com/Cable/") },
	}

	mux.HandleFunc("POST /api/{action}", func(w http.ResponseWriter, r *http.Request) {
		// A custom header cannot be sent across origins without permission,
		// which matters for the browser based development server.
		if r.Header.Get("X-Slem") != "1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		act, ok := actions[r.PathValue("action")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		var q request
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&q); err != nil && !errors.Is(err, io.EOF) {
			reply(w, nil, errors.New("bad request"))
			return
		}
		v, err := act(q)
		reply(w, v, err)
	})
	return mux
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	}
	if v == nil {
		v = struct{}{}
	}
	_ = json.NewEncoder(w).Encode(v)
}
