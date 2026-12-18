package ui

import (
	"fmt"
	"sync"

	"fyne.io/fyne/v2"
)

// IconSet holds crisp vector SVG resources colored for the current Light/Dark mode and cover accent.
type IconSet struct {
	Close           fyne.Resource
	Sidebar         fyne.Resource
	Search          fyne.Resource
	ClearSearch     fyne.Resource
	Repeat          fyne.Resource
	RepeatActive    fyne.Resource
	RepeatOneActive fyne.Resource
	Shuffle         fyne.Resource
	ShuffleActive   fyne.Resource
	Expand          fyne.Resource
	Collapse        fyne.Resource
	Settings        fyne.Resource
	Folder          fyne.Resource
	Broom           fyne.Resource
	Prev            fyne.Resource
	Play            fyne.Resource
	Pause           fyne.Resource
	Next            fyne.Resource
}

type accentIconBundle struct {
	repeatActive    fyne.Resource
	repeatOneActive fyne.Resource
	shuffleActive   fyne.Resource
}

var (
	lightBaseIcons = buildBaseIconSet("light", "#2B2B2E", "#6E6E74", "#FAFAFB", "#D2D2D8", "#FFFFFF")
	darkBaseIcons  = buildBaseIconSet("dark", "#ECECF1", "#9A9AA4", "#242429", "#4C4C56", "#18181B")

	accentIconsMu    sync.RWMutex
	accentIconsCache = make(map[string]accentIconBundle)

	iconApp = fyne.NewStaticResource("melos_app.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128">
  <rect x="8" y="8" width="112" height="112" rx="26" fill="#23252C"/>
  <circle cx="64" cy="64" r="38" fill="#181A20" stroke="#363944" stroke-width="3"/>
  <circle cx="64" cy="64" r="26" fill="none" stroke="#2D303A" stroke-width="2"/>
  <circle cx="64" cy="64" r="15" fill="#E87A2B"/>
  <circle cx="64" cy="64" r="4.5" fill="#23252C"/>
</svg>`))
)

// ActiveIcons returns an IconSet matching the currently active Light/Dark palette and dynamic cover accent.
func ActiveIcons() *IconSet {
	p := ActivePalette()
	base := lightBaseIcons
	if p.IsDark {
		base = darkBaseIcons
	}
	acc := getAccentIcons(nrgbaHex(p.Accent))
	out := *base
	out.RepeatActive = acc.repeatActive
	out.RepeatOneActive = acc.repeatOneActive
	out.ShuffleActive = acc.shuffleActive
	return &out
}

func getAccentIcons(accentHex string) accentIconBundle {
	accentIconsMu.RLock()
	b, ok := accentIconsCache[accentHex]
	accentIconsMu.RUnlock()
	if ok {
		return b
	}

	tag := accentHex[1:]
	b = accentIconBundle{
		repeatActive: fyne.NewStaticResource("repeat_active_"+tag+".svg", []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M5 12V10C5 8.34 6.34 7 8 7H17.2" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="16.2,4 21,7 16.2,10" fill="%s"/>
  <path d="M19 12V14C19 15.66 17.66 17 16 17H6.8" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="7.8,14 3,17 7.8,20" fill="%s"/>
</svg>`, accentHex, accentHex, accentHex, accentHex))),

		repeatOneActive: fyne.NewStaticResource("repeat_one_active_"+tag+".svg", []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M5 12V10C5 8.34 6.34 7 8 7H17.2" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="16.2,4 21,7 16.2,10" fill="%s"/>
  <path d="M19 12V14C19 15.66 17.66 17 16 17H6.8" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="7.8,14 3,17 7.8,20" fill="%s"/>
  <path d="M11 10.6L12.4 9.6V14.8" fill="none" stroke="%s" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>
</svg>`, accentHex, accentHex, accentHex, accentHex, accentHex))),

		shuffleActive: fyne.NewStaticResource("shuffle_active_"+tag+".svg", []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M4 7.5H7.2C8.8 7.5 10.2 8.4 11.1 9.8L13.1 14.2C14 15.6 15.4 16.5 17 16.5H18" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <path d="M4 16.5H7.2C8.8 16.5 10.2 15.6 11.1 14.2L13.1 9.8C14 8.4 15.4 7.5 17 7.5H18" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="17,4.7 21.5,7.5 17,10.3" fill="%s"/>
  <polygon points="17,13.7 21.5,16.5 17,19.3" fill="%s"/>
</svg>`, accentHex, accentHex, accentHex, accentHex))),
	}

	accentIconsMu.Lock()
	if len(accentIconsCache) > 64 {
		accentIconsCache = make(map[string]accentIconBundle)
	}
	accentIconsCache[accentHex] = b
	accentIconsMu.Unlock()
	return b
}

func buildBaseIconSet(tag, fg, muted, folderCutout, clearBg, clearFg string) *IconSet {
	res := func(name, svg string) fyne.Resource {
		return fyne.NewStaticResource(fmt.Sprintf("%s_%s.svg", tag, name), []byte(svg))
	}

	return &IconSet{
		Close: res("close", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M6.8 6.8L17.2 17.2M17.2 6.8L6.8 17.2" fill="none" stroke="%s" stroke-width="2.5" stroke-linecap="round"/>
</svg>`, fg)),

		Sidebar: res("sidebar", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <rect x="3" y="4.5" width="18" height="15" rx="2.5" fill="none" stroke="%s" stroke-width="2"/>
  <path d="M9.5 4.5V19.5" fill="none" stroke="%s" stroke-width="2"/>
  <path d="M5.5 9H7.2M5.5 12H7.2M5.5 15H7.2" fill="none" stroke="%s" stroke-width="1.8" stroke-linecap="round"/>
</svg>`, fg, fg, fg)),

		Search: res("search", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <circle cx="10.5" cy="10.5" r="6" fill="none" stroke="%s" stroke-width="2"/>
  <path d="M15.2 15.2L20 20" fill="none" stroke="%s" stroke-width="2.1" stroke-linecap="round"/>
</svg>`, muted, muted)),

		ClearSearch: res("clear_search", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <circle cx="12" cy="12" r="8.5" fill="%s"/>
  <path d="M9 9L15 15M15 9L9 15" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round"/>
</svg>`, clearBg, clearFg)),

		Repeat: res("repeat", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M5 12V10C5 8.34 6.34 7 8 7H17.2" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="16.2,4 21,7 16.2,10" fill="%s"/>
  <path d="M19 12V14C19 15.66 17.66 17 16 17H6.8" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="7.8,14 3,17 7.8,20" fill="%s"/>
</svg>`, fg, fg, fg, fg)),

		Shuffle: res("shuffle", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M4 7.5H7.2C8.8 7.5 10.2 8.4 11.1 9.8L13.1 14.2C14 15.6 15.4 16.5 17 16.5H18" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <path d="M4 16.5H7.2C8.8 16.5 10.2 15.6 11.1 14.2L13.1 9.8C14 8.4 15.4 7.5 17 7.5H18" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
  <polygon points="17,4.7 21.5,7.5 17,10.3" fill="%s"/>
  <polygon points="17,13.7 21.5,16.5 17,19.3" fill="%s"/>
</svg>`, fg, fg, fg, fg)),

		Expand: res("expand", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M13.8 10.2L18.5 5.5M10.2 13.8L5.5 18.5" fill="none" stroke="%s" stroke-width="2.4" stroke-linecap="round"/>
  <polygon points="13.5,4.5 19.5,4.5 19.5,10.5" fill="%s"/>
  <polygon points="10.5,19.5 4.5,19.5 4.5,13.5" fill="%s"/>
</svg>`, fg, fg, fg)),

		Collapse: res("collapse", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M19.5 4.5L14.5 9.5M4.5 19.5L9.5 14.5" fill="none" stroke="%s" stroke-width="2.4" stroke-linecap="round"/>
  <polygon points="13.5,5.5 13.5,10.5 18.5,10.5" fill="%s"/>
  <polygon points="10.5,18.5 10.5,13.5 5.5,13.5" fill="%s"/>
</svg>`, fg, fg, fg)),

		Settings: res("settings", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <circle cx="12" cy="12" r="3.2" fill="none" stroke="%s" stroke-width="2"/>
  <path d="M12 3.5V5.6M12 18.4V20.5M3.5 12H5.6M18.4 12H20.5M5.9 5.9L7.4 7.4M16.6 16.6L18.1 18.1M18.1 5.9L16.6 7.4M7.4 16.6L5.9 18.1" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round"/>
  <circle cx="12" cy="12" r="6.4" fill="none" stroke="%s" stroke-width="1.8"/>
</svg>`, fg, fg, fg)),

		Folder: res("folder", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M3 6.5C3 5.4 3.9 4.5 5 4.5H9.3L11.2 6.8H19C20.1 6.8 21 7.7 21 8.8V17.5C21 18.6 20.1 19.5 19 19.5H5C3.9 19.5 3 18.6 3 17.5V6.5Z" fill="%s"/>
  <rect x="4.6" y="8.4" width="14.8" height="1.5" rx="0.7" fill="%s"/>
</svg>`, fg, folderCutout)),

		Broom: res("broom", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">
  <path d="M19.4 3.6C19.9 4.1 19.9 4.9 19.4 5.4L13.5 11.3L11.7 9.5L17.6 3.6C18.1 3.1 18.9 3.1 19.4 3.6Z" fill="%s"/>
  <path d="M10.8 10.2L14 13.4C14.7 14.1 14.7 15.2 14 15.9L11.2 18.7C9.7 20.2 7.2 20.4 5.4 19.3L3.8 18.3C3.4 18 3.4 17.4 3.7 17.1L5.8 15L4.8 14L6.3 12.5L7.3 13.5L10.8 10.2Z" fill="%s"/>
</svg>`, fg, fg)),

		Prev: res("prev", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">
  <rect x="3.5" y="7.5" width="3.4" height="17" rx="0.8" fill="%s"/>
  <polygon points="7.2,16 17.8,7.8 17.8,24.2" fill="%s"/>
  <polygon points="17.2,16 28,7.8 28,24.2" fill="%s"/>
</svg>`, fg, fg, fg)),

		Play: res("play", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">
  <path d="M9.5 6.2C9.5 5.2 10.6 4.6 11.5 5.1L25.8 14.9C26.6 15.4 26.6 16.6 25.8 17.1L11.5 26.9C10.6 27.4 9.5 26.8 9.5 25.8V6.2Z" fill="%s"/>
</svg>`, fg)),

		Pause: res("pause", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">
  <rect x="7" y="5" width="6.2" height="22" rx="1.2" fill="%s"/>
  <rect x="18.8" y="5" width="6.2" height="22" rx="1.2" fill="%s"/>
</svg>`, fg, fg)),

		Next: res("next", fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">
  <polygon points="4,7.8 14.8,16 4,24.2" fill="%s"/>
  <polygon points="14.2,7.8 24.8,16 14.2,24.2" fill="%s"/>
  <rect x="25.1" y="7.5" width="3.4" height="17" rx="0.8" fill="%s"/>
</svg>`, fg, fg, fg)),
	}
}
