# Melos - Reproductor de música (Go + Fyne)

Reproductor de música de escritorio minimalista construido con [Fyne](https://fyne.io/) y [beep](https://github.com/gopxl/beep).

## Funciones

- **Interfaz dividida sin bordes**: cola de reproducción filtrable a la izquierda y panel *Now Playing* con carátulas redondeadas y sombra suave a la derecha.
- **Tema claro y oscuro automático**: detecta automáticamente el tema del sistema (Claro / Oscuro) y permite alternar manualmente entre **Sistema / Claro / Oscuro** con la tecla `T`, clic derecho en el panel del reproductor o desde el menú de `Open Files...` (con preferencia guardada).
- **Cola de reproducción completa**: abrir archivos individuales o carpetas completas (recordando la última carpeta usada), arrastrar y soltar archivos/carpetas, o pasar rutas por línea de comandos.
- **Búsqueda en vivo**: filtra instantáneamente por título, artista o álbum.
- **Modos de reproducción**: repetir (*Off / All / One*), aleatorio (*Shuffle*) y avance automático al finalizar cada pista.
- **Metadatos y carátulas integradas con caché** (sin dependencias externas adicionales): lectura de tags y portadas embebidas en **MP3 (ID3v1/v2)**, **FLAC**, **OGG Vorbis** y **WAV**, además de carátulas locales (`cover.jpg`, `folder.png`, etc.).
- **Barra de progreso interactiva**: clic o arrastre suave para adelantar/retroceder, con indicador de ecualizador animado en la pista activa.
- **Control de volumen**: rueda del ratón sobre el panel del reproductor o teclas `↑` / `↓` y `M` para silenciar.
- **Panel lateral colapsable y pantalla completa**: oculta/muestra la cola (`×`) o alterna pantalla completa (`⤢`).
- **Atajos de teclado**:
  - `Espacio`: Reproducir / Pausar
  - `←` / `→`: Retroceder / Adelantar 5 segundos
  - `P` / `N`: Pista anterior / siguiente
  - `↑` / `↓`: Subir / Bajar volumen
  - `M`: Silenciar / Activar sonido
  - `R`: Cambiar modo de repetición
  - `S`: Activar / Desactivar aleatorio
  - `T`: Cambiar tema (Sistema / Claro / Oscuro)
  - `F` / `F11`: Pantalla completa
  - Clic derecho sobre una pista o sobre el reproductor: menú contextual rápido

## Requisitos

- Go 1.27+
- Dependencias nativas de Fyne (`cgo`):
  - **Windows:** compilador GCC (por ejemplo [MSYS2](https://www.msys2.org/) + `mingw-w64`) en el `PATH`
  - **Linux (Debian/Ubuntu):** `sudo apt-get install gcc libgl1-mesa-dev xorg-dev libasound2-dev`
  - **macOS:** Xcode Command Line Tools (`xcode-select --install`)

## Ejecutar

```bash
go run .
# También puedes pasar archivos o carpetas directamente:
go run . ~/Music/MiAlbum
```

## Compilar

```bash
go build -o melos .
```

## Estructura

- `main.go` — punto de entrada de la aplicación.
- `internal/audio/player.go` — motor de audio con `beep/v2` (decodificación, remuestreo, seek, volumen y evento de fin de pista).
- `internal/audio/metadata.go` — lector puro en Go de metadatos y carátulas embebidas/locales.
- `internal/playlist/queue.go` — gestión de cola, escaneo de carpetas, búsqueda, repetición y orden aleatorio.
- `internal/ui/` — tema claro personalizado, iconos vectoriales SVG, procesamiento de portadas, widgets personalizados y ventana principal.
