package ui

import (
	"bytes"
	"fmt"
	"sync"

	"fyne.io/fyne/v2"
	"melos/assets"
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
	lightBaseIcons = buildBaseIconSet("light", "#2B2B2E", "#6E6E74", "#D2D2D8", "#FFFFFF")
	darkBaseIcons  = buildBaseIconSet("dark", "#ECECF1", "#9A9AA4", "#4C4C56", "#18181B")

	accentIconsMu    sync.RWMutex
	accentIconsCache = make(map[string]accentIconBundle)

	iconApp = fyne.NewStaticResource("melos_icon.png", assets.AppIcon)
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

	tag := "accent_" + accentHex[1:]
	b = accentIconBundle{
		repeatActive:    iconResource(tag, "repeat-all.svg", accentHex),
		repeatOneActive: iconResource(tag, "repear-1.svg", accentHex),
		shuffleActive:   iconResource(tag, "shuffle.svg", accentHex),
	}

	accentIconsMu.Lock()
	if len(accentIconsCache) > 64 {
		accentIconsCache = make(map[string]accentIconBundle)
	}
	accentIconsCache[accentHex] = b
	accentIconsMu.Unlock()
	return b
}

// iconResource loads a white SVG asset and replaces its white fill with color,
// so the new icons inherit the active Light/Dark foreground or cover accent.
func iconResource(tag, file, color string) fyne.Resource {
	raw, err := assets.Icons.ReadFile(file)
	if err != nil {
		fyne.LogError("failed to read embedded icon "+file, err)
		return fyne.NewStaticResource(fmt.Sprintf("%s_%s", tag, file), nil)
	}
	colored := bytes.ReplaceAll(raw, []byte("#ffffff"), []byte(color))
	return fyne.NewStaticResource(fmt.Sprintf("%s_%s", tag, file), colored)
}

func buildBaseIconSet(tag, fg, muted, clearBg, clearFg string) *IconSet {
	res := func(name, svg string) fyne.Resource {
		return fyne.NewStaticResource(fmt.Sprintf("%s_%s.svg", tag, name), []byte(svg))
	}

	return &IconSet{
		Close: iconResource(tag, "dismiss.svg", fg),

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

		Repeat: iconResource(tag, "repeat-all.svg", fg),

		Shuffle: iconResource(tag, "shuffle-off.svg", fg),

		Expand: iconResource(tag, "maximize.svg", fg),

		Collapse: iconResource(tag, "minimize.svg", fg),

		Settings: iconResource(tag, "settings.svg", fg),

		Folder: iconResource(tag, "folder-open.svg", fg),

		Broom: iconResource(tag, "broom.svg", fg),

		Prev: iconResource(tag, "previous.svg", fg),

		Play: iconResource(tag, "play.svg", fg),

		Pause: iconResource(tag, "pause.svg", fg),

		Next: iconResource(tag, "next.svg", fg),
	}
}
