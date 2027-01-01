# Melos - Reproductor de música (Go + Fyne)

Reproductor de música de escritorio minimalista construido con [Fyne](https://fyne.io/) y [beep](https://github.com/gopxl/beep).

## Funciones

- **Ventana limpia sin barra de título y redimensionable**: interfaz de borde a borde donde `×` cierra la aplicación, `⤢` alterna pantalla completa, puedes arrastrar cualquier zona libre de la barra superior o del fondo del reproductor para mover la ventana, y redimensionarla libremente desde cualquiera de sus 4 bordes o 4 esquinas sin barra de título del sistema. El tamaño ajustado se guarda y se restaura automáticamente en el siguiente inicio.
- **Columna dividida ajustable**: arrastra la línea separadora central para cambiar el ancho entre la cola y el panel de reproducción (doble clic para restablecer, posición guardada automáticamente).
- **Colores dinámicos de la portada**: extrae automáticamente el color dominante de la carátula de cada canción para adaptar el acento (barra de progreso, ecualizador, controles activos) y tintar sutilmente los fondos tanto en **tema claro** como en **tema oscuro**.
- **Tema claro y oscuro automático**: detecta el tema del sistema y permite alternar entre **Sistema / Claro / Oscuro** y activar/desactivar los colores de portada (`T`, `C`, clic derecho o menú de `Open Files...`).
- **Blur y transparencia de ventana**: desde el modal de configuración (`⚙`) puedes activar el desenfoque esmerilado por píxel (*Acrylic / DWM Blur* en Windows 10/11 manteniendo textos, iconos y portadas 100% nítidos; *KWin/Picom Blur* en Linux X11 y transparencia nativa en macOS) y ajustar en vivo la transparencia (`0% – 50%`).
- **Soporte multiidioma en vivo**: interfaz disponible en **Inglés (English)**, **Español** y **Portugués (Português)** con detección automática del idioma del sistema y selector instantáneo dentro de Configuración (`⚙`).
- **Cola de reproducción completa**: abrir archivos individuales o carpetas completas (recordando la última carpeta usada), arrastrar y soltar archivos/carpetas, o pasar rutas por línea de comandos.
- **YouTube / YouTube Music**: añade canciones o playlists pegando su enlace desde el menú contextual o `Open Files...`; la reproducción por streaming progresivo usa WebM/Opus y M4A/AAC con caché temporal de sesión.
- **Formatos de audio**: `.mp3`, `.wav`, `.flac`, `.ogg`, `.m4a` (AAC-LC y Opus) y streams WebM/Opus.
- **Búsqueda en vivo**: filtra instantáneamente por título, artista o álbum.
- **Modos de reproducción**: repetir (*Off / All / One*), aleatorio (*Shuffle*) y avance automático al finalizar cada pista.
- **Metadatos y carátulas integradas con caché** (sin dependencias externas adicionales): lectura de tags y portadas embebidas en **MP3 (ID3v1/v2)**, **FLAC**, **OGG Vorbis**, **WAV** y **M4A (MP4/iTunes)**, además de carátulas locales (`cover.jpg`, `folder.png`, etc.).
- **Barra de progreso interactiva**: clic o arrastre suave para adelantar/retroceder, con indicador de ecualizador animado a 60 FPS reactivo al audio en la pista activa.
- **Control de volumen**: rueda del ratón sobre el panel del reproductor o teclas `↑` / `↓` y `M` para silenciar.
- **Atajos de teclado**:
  - `Espacio`: Reproducir / Pausar
  - `←` / `→`: Retroceder / Adelantar 5 segundos
  - `P` / `N`: Pista anterior / siguiente
  - `↑` / `↓`: Subir / Bajar volumen
  - `M`: Silenciar / Activar sonido
  - `R`: Cambiar modo de repetición
  - `S`: Activar / Desactivar aleatorio
  - `T`: Cambiar tema (Sistema / Claro / Oscuro)
  - `C`: Activar / Desactivar colores de portada
  - `B`: Activar / Desactivar blur y transparencia de ventana
  - `L`: Mostrar / Ocultar lista de reproducción
  - `,`: Abrir configuración (`⚙`)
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

En Windows (sin ventana de terminal y con el icono embebido en el `.exe` mediante `resource_windows_amd64.syso`):

```powershell
go build -ldflags="-H=windowsgui -s -w" -o melos.exe .
```

Si cambias el icono o los metadatos de Windows (`assets/logo/melos_icon.ico` / `assets/logo/melos.rc`), regenera el recurso antes de compilar:

```powershell
windres -i assets\logo\melos.rc -I assets\logo -o resource_windows_amd64.syso -F pe-x86-64 -O coff
```

## Instalar con Scoop (Windows)

Si usas [Scoop](https://scoop.sh/), puedes añadir este repositorio como bucket e instalar la aplicación fácilmente:

```powershell
# 1. Añadir el bucket
scoop bucket add melos https://github.com/AlfonsoFichas-bit/melos.git

# 2. Instalar
scoop install melos
```

O si prefieres instalarla directamente sin agregar el bucket:

```powershell
scoop install https://raw.githubusercontent.com/AlfonsoFichas-bit/melos/master/bucket/melos.json
```

Para actualizar la aplicación a futuras versiones:

```powershell
scoop update melos
```

## Instalar desde Snapcraft

[![Instalar desde Snap Store](https://snapcraft.io/es/dark/install.svg)](https://snapcraft.io/melos)

```bash
sudo snap install melos
```

## Instalar desde ZIP (Windows)

Descarga `melos_windows_amd64.zip` desde [GitHub Releases](https://github.com/AlfonsoFichas-bit/melos/releases), extrae el contenido y ejecuta `melos.exe`.

## Estructura

- `main.go` — punto de entrada de la aplicación.
- `internal/audio/player.go` — motor de audio con `beep/v2` (decodificación, remuestreo, seek, volumen y evento de fin de pista).
- `internal/audio/m4a_decoder.go` / `webm_opus.go` — decodificadores puros en Go de M4A (AAC-LC/Opus) y WebM/Opus para archivos locales y streaming.
- `internal/audio/metadata.go` — lector puro en Go de metadatos y carátulas embebidas/locales.
- `internal/playlist/queue.go` — gestión de cola, escaneo de carpetas, búsqueda, repetición y orden aleatorio.
- `internal/youtube/` — resolución de enlaces, metadatos, miniaturas y cache/streaming progresivo de YouTube / YouTube Music.
- `internal/ui/app.go` — ventana principal, layouts, atajos y coordinación general.
- `internal/ui/youtube_dialog.go` — modal para añadir canciones o playlists de YouTube / YouTube Music.
- `internal/ui/theme.go` / `colors.go` — temas claro/oscuro, paletas y colores dinámicos extraídos de la portada.
- `internal/ui/i18n.go` — traducciones en vivo (inglés, español y portugués).
- `internal/ui/settings.go` — modal de configuración (idioma, tema, colores, blur y transparencia).
- `internal/ui/artwork.go` / `icons.go` — procesamiento de portadas y recursos SVG.
- `internal/ui/widgets.go` — widgets y layouts personalizados.
- `internal/ui/window_blur_*.go` / `window_bridge.go` — desenfoque y transparencia de ventana por plataforma.
