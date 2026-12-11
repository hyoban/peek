package app

import (
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// glyph is an icon: the SF Symbol named symbol, as macOS's own controls
// draw theirs, or svg where the system has none, or where it has no name.
type glyph struct {
	symbol string
	svg    *ui.SVG
}

// show draws g size DIPs square, in the color of the text around it, a
// decoration that assistive technology does not see, as ui.Icon draws.
func (g glyph) show(size float32) ui.Element {
	if g.symbol == "" {
		return ui.Icon(g.svg).Style(s.Width(size), s.Height(size))
	}
	return sfsymbols.Symbol(g.symbol).Size(size).Fallback(g.svg).Element.Role(ui.RoleNone).Label("")
}

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	folderIcon   = glyph{"folder", icon(`<path d="M1.5 4.5a1 1 0 0 1 1-1h3.6l1.4 1.5h5.9a1 1 0 0 1 1 1V12a1 1 0 0 1-1 1h-10.9a1 1 0 0 1-1-1z"/>`)}
	worktreeIcon = glyph{"pencil", icon(`<path d="M10.5 2.5l3 3-7.5 7.5H3v-3z"/><path d="M8.5 4.5l3 3"/>`)}
	chevronIcon  = glyph{"chevron.down", icon(`<path d="M4 6l4 4 4-4" stroke-width="1.8"/>`)}
	backIcon     = glyph{"chevron.left", icon(`<path d="M10 3L5 8l5 5" stroke-width="1.8"/>`)}
	forwardIcon  = glyph{"chevron.right", icon(`<path d="M6 3l5 5-5 5" stroke-width="1.8"/>`)}
	branchIcon   = glyph{"arrow.triangle.branch", icon(`<circle cx="4.5" cy="3.5" r="1.5"/><circle cx="4.5" cy="12.5" r="1.5"/><circle cx="11.5" cy="5" r="1.5"/><path d="M4.5 5v6M11.5 6.5c0 2.5-3 2.5-5.5 4.6"/>`)}
	tagIcon      = glyph{"tag", icon(`<path d="M2.5 3.5a1 1 0 0 1 1-1h4l6 6-5 5-6-6z"/><circle cx="5.5" cy="5.5" r="1"/>`)}
	pullIcon     = glyph{"arrow.triangle.pull", icon(`<circle cx="4.5" cy="3.5" r="1.5"/><circle cx="4.5" cy="12.5" r="1.5"/><circle cx="11.5" cy="12.5" r="1.5"/><path d="M4.5 5v6M11.5 11V6.5a2 2 0 0 0-2-2H7.5"/><path d="M9 3l-1.5 1.5L9 6"/>`)}
	checkIcon    = glyph{"checkmark", icon(`<path d="M3.5 8.5l3 3 6-7" stroke-width="1.6"/>`)}
	plusIcon     = glyph{"plus", icon(`<path d="M8 3v10M3 8h10" stroke-width="1.6"/>`)}
	minusIcon    = glyph{"minus", icon(`<path d="M3 8h10" stroke-width="1.6"/>`)}
	stopIcon     = glyph{"stop.fill", ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"><rect x="3.5" y="3.5" width="9" height="9" rx="1.5"/></svg>`))}
	repoIcon     = glyph{"book.closed", icon(`<path d="M3 2.5h8.5a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H4.5A1.5 1.5 0 0 1 3 12V2.5z"/><path d="M3 11.5a1.5 1.5 0 0 1 1.5-1.5h8"/><path d="M6 13.5v2l1-.7 1 .7v-2"/>`)}
	previewIcon  = glyph{"eye", icon(`<path d="M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8 12.1 12.5 8 12.5 1.5 8 1.5 8z"/><circle cx="8" cy="8" r="2"/>`)}
	splitIcon    = glyph{"rectangle.split.2x1", icon(`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M8 2.5v11M3.5 6h2.5M10 6h2.5M3.5 9h2.5M10 9h2.5"/>`)}
	unifiedIcon  = glyph{"rectangle.split.1x2", icon(`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M4 5.5h8M4 8h8M4 10.5h5"/>`)}
	// shortcutsIcon is the shortcuts' to a request, a bolt, as quick
	// actions'; sendIcon sends it.
	shortcutsIcon   = glyph{"bolt.fill", icon(`<path d="M9 1.8L3.6 9h4.1l-.9 5.2L12.4 7H8.2z" fill="currentColor" stroke-width="1"/>`)}
	copyIcon        = glyph{"doc.on.doc", icon(`<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V3.5a1 1 0 0 0-1-1h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2"/>`)}
	checkCircleIcon = glyph{"checkmark.circle", icon(`<circle cx="8" cy="8" r="6.5"/><path d="M5.2 8.2l2 2 3.8-4.2" stroke-width="1.6"/>`)}
	crossCircleIcon = glyph{"xmark.circle", icon(`<circle cx="8" cy="8" r="6.5"/><path d="M5.8 5.8l4.4 4.4M10.2 5.8l-4.4 4.4" stroke-width="1.6"/>`)}
	skipCircleIcon  = glyph{"minus.circle", icon(`<circle cx="8" cy="8" r="6.5"/><path d="M5.5 8h5" stroke-width="1.6"/>`)}
	warningIcon     = glyph{"exclamationmark.triangle", icon(`<path d="M8 2.2L14.3 13a.6.6 0 0 1-.5.9H2.2a.6.6 0 0 1-.5-.9z"/><path d="M8 6.5v3" stroke-width="1.6"/><circle cx="8" cy="11.6" r=".4" fill="currentColor"/>`)}
	sendIcon        = glyph{"arrow.up", icon(`<path d="M8 13.5v-11M3.5 7L8 2.5 12.5 7" stroke-width="1.8"/>`)}
	commentIcon     = glyph{"text.bubble", icon(`<path d="M2.5 3.5a1 1 0 0 1 1-1h9a1 1 0 0 1 1 1v6.5a1 1 0 0 1-1 1H7l-3 2.5v-2.5h-.5a1 1 0 0 1-1-1z"/>`)}
)

// menuIcons are the icons of menu items by their SF Symbol's name, each
// made once; menuIconsMu guards it.
var (
	menuIcons   = map[string]*mygo.MenuIcon{}
	menuIconsMu sync.Mutex
)

// menuIcon is the icon of a menu item that shows the SF Symbol named
// symbol, in the color of the menu's text, as macOS's own menus show
// theirs; nil, showing none, where the system has no such symbol.
func menuIcon(symbol string) *mygo.MenuIcon {
	menuIconsMu.Lock()
	defer menuIconsMu.Unlock()
	if ic, ok := menuIcons[symbol]; ok {
		return ic
	}
	var ic *mygo.MenuIcon
	if data, ok := sfsymbols.PNG(symbol, 32, sfsymbols.Options{}); ok {
		ic, _ = mygo.NewMenuIcon(data, true)
	}
	menuIcons[symbol] = ic
	return ic
}
