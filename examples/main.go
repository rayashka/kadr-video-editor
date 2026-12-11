package main

import (
	"context"
	"fmt"
	"kadr-video-editor/taskrunner"
	"time"
)

func main() {
	tasks := []taskrunner.Task{
		{ID: "download", Run: func(context.Context) error {
			fmt.Println("Скачиваем видео")
			time.Sleep(300 * time.Millisecond)
			return nil
		}},
		{ID: "audio", DependsOn: []string{"download"}, Run: func(context.Context) error { fmt.Println("Обрабатываем звук"); return nil }},
		{ID: "image", DependsOn: []string{"download"}, Run: func(context.Context) error {
			fmt.Println("Обрабатываем изображение")
			return nil
		}},
		{ID: "merge", DependsOn: []string{"audio", "image"}, Run: func(context.Context) error { fmt.Println("Объединяем результат"); return nil }},
	}
	results, err := (taskrunner.Runner{Config: taskrunner.Config{MaxParallel: 2, MaxRetries: 2, RetryDelay: time.Second}}).Run(context.Background(), tasks)
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Printf("%s: %s (попыток: %d)\n", r.ID, r.Status, r.Attempts)
	}
}
