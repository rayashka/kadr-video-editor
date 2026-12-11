package media

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type Options struct {
	Input, Audio, Output string
	Start, End           int
	Width, Height        int
	Format               string
	Mute                 bool
}

func CheckFFmpeg() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("FFmpeg не найден. Установите FFmpeg и добавьте его в PATH")
	}
	return nil
}

func Render(ctx context.Context, o Options) error {
	if err := CheckFFmpeg(); err != nil {
		return err
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	image := isImage(o.Input)
	// У статичного изображения нет временной шкалы, поэтому -ss применяем
	// только к видео и аудио; длительность фрагмента при этом сохраняется.
	if !image && o.Start > 0 {
		args = append(args, "-ss", strconv.Itoa(o.Start))
	}
	if image {
		args = append(args, "-loop", "1", "-framerate", "30")
	}
	args = append(args, "-i", o.Input)
	if o.Audio != "" {
		args = append(args, "-i", o.Audio)
	}
	if o.End > 0 {
		duration := o.End - o.Start
		if duration <= 0 {
			return fmt.Errorf("длительность должна быть положительной")
		}
		args = append(args, "-t", strconv.Itoa(duration))
	}
	audioOnly := isAudio(o.Input)
	if audioOnly {
		args = append(args, "-vn")
		switch o.Format {
		case "mp3":
			args = append(args, "-codec:a", "libmp3lame", "-q:a", "2")
		case "wav":
			args = append(args, "-codec:a", "pcm_s16le")
		case "m4a":
			args = append(args, "-codec:a", "aac", "-b:a", "192k")
		}
	} else {
		if o.Width > 0 && o.Height > 0 {
			filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", o.Width, o.Height, o.Width, o.Height)
			args = append(args, "-vf", filter)
		}
		// Кодек и его параметры выбираются в одном месте, чтобы опции
		// не дублировались и не перезаписывали друг друга.
		if o.Format == "webm" {
			args = append(args, "-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0")
		} else { // mp4 и mov
			args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p")
		}
		if o.Audio != "" {
			// Replacement tracks can be very quiet (the bundled clock sample is
			// around -47 LUFS). Normalize them before padding to make the output
			// audible while limiting peaks and keeping the requested duration.
			args = append(args, "-map", "0:v:0", "-map", "1:a:0", "-af", "loudnorm=I=-16:TP=-1.5:LRA=11,apad", "-shortest")
			if o.Format == "webm" {
				args = append(args, "-c:a", "libopus", "-ar", "48000")
			} else {
				args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "48000")
			}
		} else if o.Mute {
			args = append(args, "-an")
		} else {
			// Re-encode original video audio to a browser-friendly sample rate too.
			args = append(args, "-map", "0:v:0", "-map", "0:a:0?", "-shortest")
			if o.Format == "webm" {
				args = append(args, "-c:a", "libopus", "-ar", "48000")
			} else {
				args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "48000")
			}
		}
		if o.Format == "mp4" || o.Format == "mov" {
			args = append(args, "-movflags", "+faststart")
		}
	}
	args = append(args, o.Output)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("FFmpeg: %s", msg)
	}
	return nil
}

func isImage(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	}
	return false
}

func isAudio(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac":
		return true
	}
	return false
}
