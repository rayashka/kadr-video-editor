package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"kadr-video-editor/internal/media"
	"kadr-video-editor/taskrunner"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Server struct{ root string }

func New(root string) http.Handler {
	s := &Server{root: root}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.health)
	mux.HandleFunc("/api/upload", s.upload)
	mux.HandleFunc("/api/process", s.process)
	mux.HandleFunc("/api/tasks/run", s.runTasks)
	mux.Handle("/uploads/", noDirListing(http.StripPrefix("/uploads/", http.FileServer(http.Dir(filepath.Join(root, "uploads"))))))
	mux.Handle("/outputs/", noDirListing(http.StripPrefix("/outputs/", http.FileServer(http.Dir(filepath.Join(root, "outputs"))))))
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(root, "web"))))
	return withCORS(mux)
}

// noDirListing запрещает просмотр списка файлов каталога:
// отдаётся только прямой запрос к файлу (например /uploads/<id>.mp4).
func noDirListing(next http.Handler) http.Handler {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
	return h
}
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	_, err := exec.LookPath("ffmpeg")
	writeJSON(w, map[string]any{"ok": true, "ffmpeg": err == nil})
}

var safeID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 550<<20)
	// 32 МиБ в памяти, всё, что больше, Go сам сбрасывает во временный файл —
	// иначе крупные видео буферизовались бы целиком в RAM.
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "Не удалось прочитать файл (максимум 500 МБ)", 400)
		return
	}
	f, h, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Файл не передан", 400)
		return
	}
	defer f.Close()
	ext := strings.ToLower(filepath.Ext(h.Filename))
	allowed := map[string]bool{".mp4": true, ".mov": true, ".mkv": true, ".webm": true, ".avi": true, ".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".ogg": true, ".flac": true, ".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
	if !allowed[ext] {
		http.Error(w, "Формат файла не поддерживается", 415)
		return
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		http.Error(w, "Не удалось создать ID", 500)
		return
	}
	id := fmt.Sprintf("%x", b)
	name := id + ext
	out, err := os.Create(filepath.Join(s.root, "uploads", name))
	if err != nil {
		http.Error(w, "Не удалось сохранить файл", 500)
		return
	}
	n, copyErr := io.Copy(out, f)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(filepath.Join(s.root, "uploads", name))
		http.Error(w, "Ошибка сохранения файла", 500)
		return
	}
	writeJSON(w, map[string]any{"id": id, "name": h.Filename, "storedName": name, "size": n, "url": "/uploads/" + name, "kind": kind(ext)})
}
func kind(ext string) string {
	switch ext {
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac":
		return "audio"
	case ".jpg", ".jpeg", ".png", ".webp":
		return "image"
	default:
		return "video"
	}
}

type processRequest struct {
	InputID string `json:"inputId"`
	AudioID string `json:"audioId"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Format  string `json:"format"`
	Ratio   string `json:"ratio"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Mute    bool   `json:"mute"`
}

func (s *Server) process(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", 405)
		return
	}
	var req processRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Некорректные параметры", 400)
		return
	}
	if !safeID.MatchString(req.InputID) {
		http.Error(w, "Некорректный ID исходного файла", 400)
		return
	}
	matches, _ := filepath.Glob(filepath.Join(s.root, "uploads", req.InputID+".*"))
	if len(matches) == 0 {
		http.Error(w, "Исходный файл не найден", 404)
		return
	}
	input := matches[0]
	var audio string
	if req.AudioID != "" {
		if !safeID.MatchString(req.AudioID) {
			http.Error(w, "Некорректный ID аудио", 400)
			return
		}
		a, _ := filepath.Glob(filepath.Join(s.root, "uploads", req.AudioID+".*"))
		if len(a) == 0 {
			http.Error(w, "Аудиофайл не найден", 404)
			return
		}
		if kind(filepath.Ext(a[0])) != "audio" {
			http.Error(w, "Выбранный файл не является аудио", 400)
			return
		}
		audio = a[0]
	}
	if req.End > 0 && req.End <= req.Start {
		http.Error(w, "Конец фрагмента должен быть больше начала", 400)
		return
	}
	if req.Start < 0 || req.End < 0 || req.Start > 86400 || req.End > 86400 {
		http.Error(w, "Некорректное время обрезки", 400)
		return
	}
	ext := strings.ToLower(filepath.Ext(input))
	isAudio := kind(ext) == "audio"
	if isAudio && audio != "" {
		http.Error(w, "Нельзя добавлять отдельную аудиодорожку при обработке аудиофайла", 400)
		return
	}
	if req.Mute && audio != "" {
		http.Error(w, "Нельзя одновременно заменить аудио и отключить звук", 400)
		return
	}
	if isAudio {
		req.Format = strings.TrimPrefix(req.Format, ".")
		if req.Format != "mp3" && req.Format != "wav" && req.Format != "m4a" {
			http.Error(w, "Для аудио выберите MP3, WAV или M4A", 400)
			return
		}
	} else {
		if req.Format != "mp4" && req.Format != "webm" && req.Format != "mov" {
			http.Error(w, "Выберите MP4, WebM или MOV", 400)
			return
		}
	}
	if !isAudio && kind(ext) == "image" && req.End == 0 {
		req.End = req.Start + 5
	}
	width, height, err := dimensions(req)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		http.Error(w, "Не удалось создать имя выходного файла", 500)
		return
	}
	outputID := fmt.Sprintf("%x", randomBytes)
	outName := outputID + "." + req.Format
	outPath := filepath.Join(s.root, "outputs", outName)
	tasks := []taskrunner.Task{{ID: "validate", Run: func(ctx context.Context) error { return media.CheckFFmpeg() }}, {ID: "render", DependsOn: []string{"validate"}, Run: func(ctx context.Context) error {
		return media.Render(ctx, media.Options{Input: input, Audio: audio, Output: outPath, Start: req.Start, End: req.End, Width: width, Height: height, Format: req.Format, Mute: req.Mute})
	}}}
	runner := taskrunner.Runner{Config: taskrunner.Config{MaxParallel: 2, MaxRetries: 1, RetryDelay: 500 * time.Millisecond}}
	results, runErr := runner.Run(r.Context(), tasks)
	if runErr != nil {
		http.Error(w, runErr.Error(), 500)
		return
	}
	res := results["render"]
	if res.Status != taskrunner.Success {
		msg := res.Error
		if msg == "" {
			msg = string(res.Status)
		}
		http.Error(w, "Обработка не выполнена: "+msg, 500)
		return
	}
	writeJSON(w, map[string]any{"success": true, "file": "/outputs/" + outName, "name": outName, "attempts": res.Attempts, "message": "Видео успешно обработано"})
}

type taskDemoRequest struct {
	MaxParallel int `json:"maxParallel"`
	MaxRetries  int `json:"maxRetries"`
	Tasks       []struct {
		ID         string   `json:"id"`
		DependsOn  []string `json:"dependsOn"`
		DurationMS int      `json:"durationMs"`
		FailTimes  int      `json:"failTimes"`
	} `json:"tasks"`
}

// runTasks executes a user-configured dependency graph for the parallel-task demonstration.
func (s *Server) runTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req taskDemoRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "Некорректный JSON", http.StatusBadRequest)
		return
	}
	if req.MaxParallel < 1 || req.MaxParallel > 16 || req.MaxRetries < 0 || req.MaxRetries > 5 || len(req.Tasks) == 0 || len(req.Tasks) > 30 {
		http.Error(w, "Допустимо: 1–16 параллельных задач, 0–5 повторов и 1–30 задач", http.StatusBadRequest)
		return
	}
	tasks := make([]taskrunner.Task, 0, len(req.Tasks))
	for _, item := range req.Tasks {
		if item.DurationMS < 0 || item.DurationMS > 10000 || item.FailTimes < 0 || item.FailTimes > req.MaxRetries+1 {
			http.Error(w, "Некорректная длительность или число ошибок", http.StatusBadRequest)
			return
		}
		remaining := item.FailTimes
		var mu sync.Mutex
		duration := time.Duration(item.DurationMS) * time.Millisecond
		tasks = append(tasks, taskrunner.Task{ID: item.ID, DependsOn: item.DependsOn, Run: func(ctx context.Context) error {
			if duration > 0 {
				timer := time.NewTimer(duration)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-timer.C:
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if remaining > 0 {
				remaining--
				return fmt.Errorf("демонстрационная ошибка; осталось сбоев: %d", remaining)
			}
			return nil
		}})
	}
	started := time.Now()
	results, err := (taskrunner.Runner{Config: taskrunner.Config{MaxParallel: req.MaxParallel, MaxRetries: req.MaxRetries, RetryDelay: 250 * time.Millisecond}}).Run(r.Context(), tasks)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ordered := make([]taskrunner.Result, 0, len(req.Tasks))
	for _, item := range req.Tasks {
		ordered = append(ordered, results[item.ID])
	}
	writeJSON(w, map[string]any{"results": ordered, "elapsedMs": time.Since(started).Milliseconds(), "maxParallel": req.MaxParallel})
}

func dimensions(req processRequest) (int, int, error) {
	switch req.Ratio {
	case "16:9":
		return 1280, 720, nil
	case "9:16":
		return 720, 1280, nil
	case "1:1":
		return 1080, 1080, nil
	case "5:4":
		return 1280, 1024, nil
	case "custom":
		if req.Width < 64 || req.Height < 64 || req.Width > 3840 || req.Height > 2160 {
			return 0, 0, fmt.Errorf("Размеры должны быть от 64 до 3840×2160")
		}
		return req.Width, req.Height, nil
	case "original":
		return 0, 0, nil
	default:
		return 0, 0, fmt.Errorf("формат кадра не поддерживается")
	}
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
