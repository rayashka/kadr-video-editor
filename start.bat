@echo off
chcp 65001 >nul
cd /d "%~dp0"
where ffmpeg >nul 2>nul
if errorlevel 1 (
  echo ОШИБКА: FFmpeg не найден. Установите FFmpeg и добавьте папку bin в PATH.
  pause
  exit /b 1
)
where go >nul 2>nul
if errorlevel 1 (
  echo ОШИБКА: Go не найден. Установите Go 1.22 или новее.
  pause
  exit /b 1
)
echo Запуск КАДР ВИДЕО на http://localhost:8080
go run ./cmd/server
pause
