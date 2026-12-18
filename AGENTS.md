# AGENTS.md

## Qué es este proyecto

**Melos** es un reproductor de música de escritorio simple. Permite abrir un archivo de audio local, reproducirlo, pausarlo y detenerlo (reiniciando al inicio).

Este repositorio contiene una aplicación de escritorio escrita en Go; no es una aplicación web ni un proyecto de frontend.

## Lenguaje y stack

- **Lenguaje:** Go (módulo `melos`, ver `go.mod`).
- **GUI:** [Fyne](https://fyne.io/) (`fyne.io/fyne/v2`).
- **Audio/decodificación:** [beep/v2](https://github.com/gopxl/beep) (`github.com/gopxl/beep/v2`) con decodificadores para MP3, WAV, FLAC y OGG (Vorbis).
- **Plataforma:** aplicación de escritorio multiplataforma (Windows/Linux/macOS) con dependencias nativas de Fyne (`cgo`).

## Estructura del proyecto

- `main.go`: punto de entrada; crea la app Fyne y delega en `internal/ui`.
- `internal/audio/player.go`: motor de audio con `beep/v2` (decodificación, remuestreo, seek, volumen y evento de fin de pista).
- `internal/audio/metadata.go`: lector en Go puro de metadatos y carátulas embebidas/locales (MP3, FLAC, OGG, WAV).
- `internal/playlist/queue.go`: cola de reproducción, escaneo de carpetas, búsqueda, repetición y aleatorio.
- `internal/ui/`: ventana borde a borde y layouts (`app.go`, `widgets.go`), temas y colores dinámicos de portada (`theme.go`, `colors.go`), idiomas en vivo (`i18n.go`), modal de configuración (`settings.go`), iconos SVG (`icons.go`), portadas (`artwork.go`), blur/transparencia de ventana por plataforma (`window_blur_*.go`, `window_bridge.go`) y redimensionado de la ventana sin bordes desde los 4 bordes y 4 esquinas (controles superpuestos en `widgets.go` y controlador en `window_bridge.go`).
- `go.mod` / `go.sum`: definición del módulo y dependencias Go.
- `README.md`: instrucciones de uso, funciones y requisitos.
- `docs/`: material de referencia (capturas y una implementación de referencia). No es código fuente de la aplicación en ejecución.

Mantén esta separación por paquetes (`audio`, `playlist`, `ui`) en lugar de volver a concentrar todo en `main.go`.

## Cómo ejecutar y compilar

Desde la raíz del proyecto:

```bash
go mod tidy
go run .
```

Compilación:

```bash
go build -o melos .
```

En Windows el ejecutable resultante será `melos.exe`.

## Reglas para cambios

- **No agregar código que no pertenezca al proyecto.** En particular, **no agregar JavaScript, TypeScript, HTML/CSS, Node.js, ni tooling de frontend web**.
- Mantener el proyecto como una aplicación de escritorio en **Go + Fyne + beep**.
- No introducir frameworks, lenguajes ni dependencias ajenas al stack actual sin una razón clara y solicitada.
- Hacer cambios pequeños y coherentes con el estilo existente (código Go simple, legible y directo).
- Preservar el comportamiento actual salvo que el cambio lo requiera: cola de reproducción, repetir/shuffle, búsqueda, metadatos y portadas, seek, volumen, temas, colores dinámicos, idiomas y blur/transparencia, además de los formatos `.mp3`, `.wav`, `.flac`, `.ogg`.
- Antes de añadir archivos o mover código, verificar si encaja en la estructura actual del proyecto.
- No modificar ni eliminar archivos en `docs/` como si fueran parte del código fuente, a menos que se solicite.
