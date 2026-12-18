# Melos - Reproductor de música simple (Go + Fyne)

Proyecto base de un reproductor de música de escritorio con interfaz gráfica usando [Fyne](https://fyne.io/) y [beep](https://github.com/gopxl/beep) para la reproducción de audio.

## Funciones

- Abrir un archivo de audio local
- Reproducir / Pausar
- Detener (reinicia al inicio)
- Formatos soportados: **MP3, WAV, FLAC, OGG (Vorbis)**

## Requisitos

- Go 1.21+ (recomendado usar una versión reciente)
- Dependencias nativas de Fyne (requiere compilador C por `cgo`):
  - **Windows:** instalar un compilador GCC (por ejemplo [MSYS2](https://www.msys2.org/) + `mingw-w64`) y asegurarte de que `gcc` esté en el `PATH`
  - **Linux (Debian/Ubuntu):** `sudo apt-get install gcc libgl1-mesa-dev xorg-dev libasound2-dev`
  - **macOS:** Xcode Command Line Tools (`xcode-select --install`)

Más detalles: https://docs.fyne.io/started/

## Ejecutar

Desde el directorio del proyecto:

```bash
go mod tidy
go run .
```

## Compilar

```bash
go build -o melos .
# Windows:
# .\melos.exe
# Linux/macOS:
# ./melos
```

## Estructura

- `main.go` — ventana Fyne y lógica del reproductor (abrir, reproducir/pausar, detener).
- `go.mod` / `go.sum` — módulo y dependencias.

## Notas

- El audio se reproduce usando el dispositivo de salida por defecto del sistema (vía `beep/speaker`).
- Este es un proyecto base pensado para ampliarse (playlist, barra de progreso, volumen, etc.).
