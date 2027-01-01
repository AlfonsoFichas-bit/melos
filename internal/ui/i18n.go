package ui

import (
	"os"
	"strings"
)

// Language identifies a supported UI localization in Melos.
type Language string

const (
	LangEN Language = "en"
	LangES Language = "es"
	LangPT Language = "pt"
)

// Translations holds all user-facing strings for a language.
type Translations struct {
	// Language display name
	LanguageName string

	// Main Window & Playlist
	SearchPlaceholder string
	OpenFiles         string
	ClearQueue        string
	IdleSubtitle      string
	EmptyQueueHint    string
	NoMatchingTracks  string
	UnknownArtist     string

	// Context & Popup Menus
	AddAudioFile         string
	AddFolder            string
	AddYouTubeURL        string
	Appearance           string
	ThemeSystem          string
	ThemeLight           string
	ThemeDark            string
	MatchCoverColorsMenu string
	WindowBlurMenu       string
	SettingsMenu         string
	HidePlaylist         string
	ShowPlaylist         string
	EnterFullscreen      string
	ExitFullscreen       string
	QuitMelos            string
	PlayTrack            string
	RemoveFromQueue      string

	// Settings Modal
	SettingsTitle         string
	Close                 string
	GeneralSection        string
	LanguageLabel         string
	ThemeLabel            string
	MatchCoverColorsCheck string
	WindowBlurCheck       string
	TransparencyLabel     string
	PlaybackSection       string
	VolumeLabel           string
	MuteAudioCheck        string
	RepeatLabel           string
	RepeatOff             string
	RepeatAll             string
	RepeatOne             string
	ShuffleCheck          string
	LayoutSection         string
	ShowPlaylistCheck     string
	ResetColumnWidthBtn   string

	// Toast Notifications
	ToastMuted            string
	ToastVolumeFmt        string
	ToastThemeLight       string
	ToastThemeDark        string
	ToastThemeSystem      string
	ToastCoverColorsOn    string
	ToastCoverColorsOff   string
	ToastWindowBlurOnFmt  string
	ToastWindowBlurOff    string
	ToastRepeatOff        string
	ToastRepeatAll        string
	ToastRepeatOne        string
	ToastShuffleOn        string
	ToastShuffleOff       string
	ToastNoSupportedFiles string
	ToastColumnWidthReset string

	// YouTube / YouTube Music Modal & Playback
	YouTubeModalTitle        string
	YouTubeURLHint           string
	YouTubeURLPlaceholder    string
	Add                      string
	Cancel                   string
	YouTubeInvalidURL        string
	YouTubeResolving         string
	ToastYouTubeConnecting   string
	ToastYouTubeAddedOne     string
	ToastYouTubeAddedManyFmt string
	ToastYouTubeErrorFmt     string
}

var catalogEN = Translations{
	LanguageName: "English",

	SearchPlaceholder: "Search titles in playlist",
	OpenFiles:         "Open Files...",
	ClearQueue:        "Clear Queue",
	IdleSubtitle:      "Open audio files to start listening",
	EmptyQueueHint:    "Drop audio files here or click Open Files...",
	NoMatchingTracks:  "No matching tracks in playlist",
	UnknownArtist:     "Unknown Artist",

	AddAudioFile:         "Add Audio File...",
	AddFolder:            "Add Folder...",
	AddYouTubeURL:        "Add from YouTube / YT Music...",
	Appearance:           "Appearance",
	ThemeSystem:          "System",
	ThemeLight:           "Light",
	ThemeDark:            "Dark",
	MatchCoverColorsMenu: "Match Cover Colors",
	WindowBlurMenu:       "Window Blur & Transparency",
	SettingsMenu:         "Settings...",
	HidePlaylist:         "Hide Playlist",
	ShowPlaylist:         "Show Playlist",
	EnterFullscreen:      "Enter Fullscreen",
	ExitFullscreen:       "Exit Fullscreen",
	QuitMelos:            "Quit Melos",
	PlayTrack:            "Play Track",
	RemoveFromQueue:      "Remove from Queue",

	SettingsTitle:         "Settings",
	Close:                 "Close",
	GeneralSection:        "Appearance & Language",
	LanguageLabel:         "Language:",
	ThemeLabel:            "Theme:",
	MatchCoverColorsCheck: "Match album cover colors",
	WindowBlurCheck:       "Window blur & transparency",
	TransparencyLabel:     "Transparency:",
	PlaybackSection:       "Playback",
	VolumeLabel:           "Volume:",
	MuteAudioCheck:        "Mute audio",
	RepeatLabel:           "Repeat:",
	RepeatOff:             "Off",
	RepeatAll:             "All",
	RepeatOne:             "One",
	ShuffleCheck:          "Shuffle playlist",
	LayoutSection:         "Layout",
	ShowPlaylistCheck:     "Show playlist sidebar",
	ResetColumnWidthBtn:   "Reset Column Width",

	ToastMuted:            "Muted",
	ToastVolumeFmt:        "Volume %d%%",
	ToastThemeLight:       "Theme: Light",
	ToastThemeDark:        "Theme: Dark",
	ToastThemeSystem:      "Theme: System",
	ToastCoverColorsOn:    "Cover Colors: On",
	ToastCoverColorsOff:   "Cover Colors: Off",
	ToastWindowBlurOnFmt:  "Window Blur: On (%d%%)",
	ToastWindowBlurOff:    "Window Blur: Off",
	ToastRepeatOff:        "Repeat: Off",
	ToastRepeatAll:        "Repeat: All",
	ToastRepeatOne:        "Repeat: One",
	ToastShuffleOn:        "Shuffle: On",
	ToastShuffleOff:       "Shuffle: Off",
	ToastNoSupportedFiles: "No supported audio files found",
	ToastColumnWidthReset: "Column width reset",

	YouTubeModalTitle:        "Add from YouTube / YT Music",
	YouTubeURLHint:           "Paste a YouTube or YouTube Music song or playlist URL:",
	YouTubeURLPlaceholder:    "https://music.youtube.com/watch?v=... or playlist URL",
	Add:                      "Add",
	Cancel:                   "Cancel",
	YouTubeInvalidURL:        "Please enter a valid YouTube or YouTube Music URL.",
	YouTubeResolving:         "Loading link from YouTube...",
	ToastYouTubeConnecting:   "Connecting to YouTube...",
	ToastYouTubeAddedOne:     "Added 1 track from YouTube",
	ToastYouTubeAddedManyFmt: "Added %d tracks from YouTube",
	ToastYouTubeErrorFmt:     "YouTube error: %s",
}

var catalogES = Translations{
	LanguageName: "Español",

	SearchPlaceholder: "Buscar canciones en la lista",
	OpenFiles:         "Abrir archivos...",
	ClearQueue:        "Vaciar cola",
	IdleSubtitle:      "Abre archivos de audio para empezar a escuchar",
	EmptyQueueHint:    "Arrastra archivos de audio aquí o haz clic en Abrir archivos...",
	NoMatchingTracks:  "No hay canciones que coincidan en la lista",
	UnknownArtist:     "Artista desconocido",

	AddAudioFile:         "Añadir archivo de audio...",
	AddFolder:            "Añadir carpeta...",
	AddYouTubeURL:        "Añadir desde YouTube / YT Music...",
	Appearance:           "Apariencia",
	ThemeSystem:          "Sistema",
	ThemeLight:           "Claro",
	ThemeDark:            "Oscuro",
	MatchCoverColorsMenu: "Seguir colores de portada",
	WindowBlurMenu:       "Blur y transparencia de ventana",
	SettingsMenu:         "Configuración...",
	HidePlaylist:         "Ocultar lista de reproducción",
	ShowPlaylist:         "Mostrar lista de reproducción",
	EnterFullscreen:      "Pantalla completa",
	ExitFullscreen:       "Salir de pantalla completa",
	QuitMelos:            "Salir de Melos",
	PlayTrack:            "Reproducir pista",
	RemoveFromQueue:      "Quitar de la cola",

	SettingsTitle:         "Configuración",
	Close:                 "Cerrar",
	GeneralSection:        "Apariencia e idioma",
	LanguageLabel:         "Idioma:",
	ThemeLabel:            "Tema:",
	MatchCoverColorsCheck: "Seguir colores de la portada",
	WindowBlurCheck:       "Blur y transparencia de ventana",
	TransparencyLabel:     "Transparencia:",
	PlaybackSection:       "Reproducción",
	VolumeLabel:           "Volumen:",
	MuteAudioCheck:        "Silenciar audio",
	RepeatLabel:           "Repetir:",
	RepeatOff:             "No",
	RepeatAll:             "Todo",
	RepeatOne:             "Una",
	ShuffleCheck:          "Reproducción aleatoria",
	LayoutSection:         "Diseño",
	ShowPlaylistCheck:     "Mostrar panel de lista de reproducción",
	ResetColumnWidthBtn:   "Restablecer ancho de columnas",

	ToastMuted:            "Silenciado",
	ToastVolumeFmt:        "Volumen %d%%",
	ToastThemeLight:       "Tema: Claro",
	ToastThemeDark:        "Tema: Oscuro",
	ToastThemeSystem:      "Tema: Sistema",
	ToastCoverColorsOn:    "Colores de portada: Activado",
	ToastCoverColorsOff:   "Colores de portada: Desactivado",
	ToastWindowBlurOnFmt:  "Blur de ventana: Activado (%d%%)",
	ToastWindowBlurOff:    "Blur de ventana: Desactivado",
	ToastRepeatOff:        "Repetir: No",
	ToastRepeatAll:        "Repetir: Todo",
	ToastRepeatOne:        "Repetir: Una",
	ToastShuffleOn:        "Aleatorio: Activado",
	ToastShuffleOff:       "Aleatorio: Desactivado",
	ToastNoSupportedFiles: "No se encontraron archivos de audio compatibles",
	ToastColumnWidthReset: "Ancho de columnas restablecido",

	YouTubeModalTitle:        "Añadir desde YouTube / YT Music",
	YouTubeURLHint:           "Pega el enlace de una canción o playlist de YouTube o YouTube Music:",
	YouTubeURLPlaceholder:    "https://music.youtube.com/watch?v=... o enlace de playlist",
	Add:                      "Añadir",
	Cancel:                   "Cancelar",
	YouTubeInvalidURL:        "Introduce un enlace válido de YouTube o YouTube Music.",
	YouTubeResolving:         "Cargando enlace de YouTube...",
	ToastYouTubeConnecting:   "Conectando con YouTube...",
	ToastYouTubeAddedOne:     "Se añadió 1 canción de YouTube",
	ToastYouTubeAddedManyFmt: "Se añadieron %d canciones de YouTube",
	ToastYouTubeErrorFmt:     "Error de YouTube: %s",
}

var catalogPT = Translations{
	LanguageName: "Português",

	SearchPlaceholder: "Pesquisar músicas na lista",
	OpenFiles:         "Abrir arquivos...",
	ClearQueue:        "Limpar fila",
	IdleSubtitle:      "Abra arquivos de áudio para começar a ouvir",
	EmptyQueueHint:    "Arraste arquivos de áudio aqui ou clique em Abrir arquivos...",
	NoMatchingTracks:  "Nenhuma música correspondente na lista",
	UnknownArtist:     "Artista desconhecido",

	AddAudioFile:         "Adicionar arquivo de áudio...",
	AddFolder:            "Adicionar pasta...",
	AddYouTubeURL:        "Adicionar do YouTube / YT Music...",
	Appearance:           "Aparência",
	ThemeSystem:          "Sistema",
	ThemeLight:           "Claro",
	ThemeDark:            "Escuro",
	MatchCoverColorsMenu: "Seguir cores da capa",
	WindowBlurMenu:       "Desfoque e transparência da janela",
	SettingsMenu:         "Configurações...",
	HidePlaylist:         "Ocultar lista de reprodução",
	ShowPlaylist:         "Mostrar lista de reprodução",
	EnterFullscreen:      "Tela cheia",
	ExitFullscreen:       "Sair da tela cheia",
	QuitMelos:            "Sair do Melos",
	PlayTrack:            "Reproduzir faixa",
	RemoveFromQueue:      "Remover da fila",

	SettingsTitle:         "Configurações",
	Close:                 "Fechar",
	GeneralSection:        "Aparência e idioma",
	LanguageLabel:         "Idioma:",
	ThemeLabel:            "Tema:",
	MatchCoverColorsCheck: "Seguir cores da capa do álbum",
	WindowBlurCheck:       "Desfoque e transparência da janela",
	TransparencyLabel:     "Transparência:",
	PlaybackSection:       "Reprodução",
	VolumeLabel:           "Volume:",
	MuteAudioCheck:        "Silenciar áudio",
	RepeatLabel:           "Repetir:",
	RepeatOff:             "Não",
	RepeatAll:             "Tudo",
	RepeatOne:             "Uma",
	ShuffleCheck:          "Reprodução aleatória",
	LayoutSection:         "Layout",
	ShowPlaylistCheck:     "Mostrar painel da lista de reprodução",
	ResetColumnWidthBtn:   "Redefinir largura das colunas",

	ToastMuted:            "Silenciado",
	ToastVolumeFmt:        "Volume %d%%",
	ToastThemeLight:       "Tema: Claro",
	ToastThemeDark:        "Tema: Escuro",
	ToastThemeSystem:      "Tema: Sistema",
	ToastCoverColorsOn:    "Cores da capa: Ativado",
	ToastCoverColorsOff:   "Cores da capa: Desativado",
	ToastWindowBlurOnFmt:  "Desfoque da janela: Ativado (%d%%)",
	ToastWindowBlurOff:    "Desfoque da janela: Desativado",
	ToastRepeatOff:        "Repetir: Não",
	ToastRepeatAll:        "Repetir: Tudo",
	ToastRepeatOne:        "Repetir: Uma",
	ToastShuffleOn:        "Aleatório: Ativado",
	ToastShuffleOff:       "Aleatório: Desativado",
	ToastNoSupportedFiles: "Nenhum arquivo de áudio compatível encontrado",
	ToastColumnWidthReset: "Largura das colunas redefinida",

	YouTubeModalTitle:        "Adicionar do YouTube / YT Music",
	YouTubeURLHint:           "Cole o link de uma música ou playlist do YouTube ou YouTube Music:",
	YouTubeURLPlaceholder:    "https://music.youtube.com/watch?v=... ou link da playlist",
	Add:                      "Adicionar",
	Cancel:                   "Cancelar",
	YouTubeInvalidURL:        "Insira um link válido do YouTube ou YouTube Music.",
	YouTubeResolving:         "Carregando link do YouTube...",
	ToastYouTubeConnecting:   "Conectando ao YouTube...",
	ToastYouTubeAddedOne:     "1 música do YouTube adicionada",
	ToastYouTubeAddedManyFmt: "%d músicas do YouTube adicionadas",
	ToastYouTubeErrorFmt:     "Erro do YouTube: %s",
}

// NormalizeLanguage validates a language code, falling back to English if unknown.
func NormalizeLanguage(code string) Language {
	switch Language(strings.ToLower(strings.TrimSpace(code))) {
	case LangES:
		return LangES
	case LangPT:
		return LangPT
	case LangEN:
		return LangEN
	default:
		return DetectSystemLanguage()
	}
}

// DetectSystemLanguage inspects OS environment locale hints for Spanish or Portuguese, defaulting to English.
func DetectSystemLanguage() Language {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if val == "" {
			continue
		}
		if strings.HasPrefix(val, "es") {
			return LangES
		}
		if strings.HasPrefix(val, "pt") {
			return LangPT
		}
		if strings.HasPrefix(val, "en") {
			return LangEN
		}
	}
	return LangEN
}

// TranslationsFor returns the complete UI translation catalog for lang.
func TranslationsFor(lang Language) Translations {
	switch lang {
	case LangES:
		return catalogES
	case LangPT:
		return catalogPT
	default:
		return catalogEN
	}
}

// LanguageOptions returns the display labels shown in the Settings language selector.
func LanguageOptions() []string {
	return []string{
		catalogEN.LanguageName,
		catalogES.LanguageName,
		catalogPT.LanguageName,
	}
}

// LanguageFromDisplayName maps a selector label back to its Language code.
func LanguageFromDisplayName(label string) Language {
	switch label {
	case catalogES.LanguageName:
		return LangES
	case catalogPT.LanguageName:
		return LangPT
	default:
		return LangEN
	}
}
