package theme

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/clients/*.svg
var clientIconFiles embed.FS

var clientIcons = func() map[string]*ui.SVG {
	icons := make(map[string]*ui.SVG)
	for _, id := range []string{"codex", "claude", "cursor", "opencode", "pi", "antigravity", "gemini"} {
		raw, err := clientIconFiles.ReadFile("assets/clients/" + id + ".svg")
		if err != nil {
			panic(err)
		}
		icons[id] = ui.MustParseSVG(raw)
	}
	return icons
}()

// ClientIcon returns the bundled brand mark for a client ID, if there is one.
func ClientIcon(id string) (*ui.SVG, bool) {
	icon, ok := clientIcons[id]
	return icon, ok
}

var ClientPathArrow = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7M7 7h10v10"/></svg>`))
