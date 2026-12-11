package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui/editor"
)

// lightDark is a color for the light appearance, and one for the dark.
type lightDark struct{ light, dark string }

// codeThemeChoice is a theme of code the Settings window offers: its
// text's color and its tokens', the kinds it leaves out showing as its
// text; none for the default's, GitHub's. The background is the window's,
// as Xcode's themes leave it to the editor.
type codeThemeChoice struct {
	name         string
	text         lightDark
	tokens       map[editor.TokenKind]lightDark
	boldKeywords bool
}

// codeThemeChoices are the themes of code, the first the default.
var codeThemeChoices = []codeThemeChoice{
	{name: "GitHub"},
	{name: "Xcode", boldKeywords: true, text: lightDark{"#000000d9", "#ffffffd9"}, tokens: map[editor.TokenKind]lightDark{
		editor.TokenKeyword:   {"#9b2393", "#ff7ab2"},
		editor.TokenType:      {"#3900a0", "#dabaff"},
		editor.TokenFunction:  {"#6c36a9", "#b281eb"},
		editor.TokenProperty:  {"#6c36a9", "#b281eb"},
		editor.TokenConstant:  {"#6c36a9", "#b281eb"},
		editor.TokenNumber:    {"#1c00cf", "#d9c97c"},
		editor.TokenString:    {"#c41a16", "#ff8170"},
		editor.TokenEscape:    {"#1c00cf", "#d9c97c"},
		editor.TokenRegexp:    {"#c41a16", "#ff8170"},
		editor.TokenComment:   {"#5d6c79", "#7f8c98"},
		editor.TokenTag:       {"#9b2393", "#ff7ab2"},
		editor.TokenAttribute: {"#815f03", "#cc9768"},
		editor.TokenMeta:      {"#643820", "#ffa14f"},
		editor.TokenHeading:   {"#0f68a0", "#6bdfff"},
		editor.TokenLink:      {"#0e0eff", "#6699ff"},
		editor.TokenCode:      {"#c41a16", "#ff8170"},
		editor.TokenInserted:  {"#326d74", "#67b7a4"},
		editor.TokenDeleted:   {"#c41a16", "#ff8170"},
		editor.TokenInvalid:   {"#c41a16", "#ff8170"},
	}},
	solarized,
	{name: "One", text: lightDark{"#383a42", "#abb2bf"}, tokens: map[editor.TokenKind]lightDark{
		editor.TokenKeyword:   {"#a626a4", "#c678dd"},
		editor.TokenType:      {"#c18401", "#e5c07b"},
		editor.TokenFunction:  {"#4078f2", "#61afef"},
		editor.TokenProperty:  {"#e45649", "#e06c75"},
		editor.TokenConstant:  {"#986801", "#d19a66"},
		editor.TokenNumber:    {"#986801", "#d19a66"},
		editor.TokenString:    {"#50a14f", "#98c379"},
		editor.TokenEscape:    {"#0184bc", "#56b6c2"},
		editor.TokenRegexp:    {"#0184bc", "#56b6c2"},
		editor.TokenComment:   {"#a0a1a7", "#7f848e"},
		editor.TokenOperator:  {"#0184bc", "#56b6c2"},
		editor.TokenTag:       {"#e45649", "#e06c75"},
		editor.TokenAttribute: {"#986801", "#d19a66"},
		editor.TokenMeta:      {"#4078f2", "#61afef"},
		editor.TokenHeading:   {"#e45649", "#e06c75"},
		editor.TokenLink:      {"#4078f2", "#61afef"},
		editor.TokenCode:      {"#50a14f", "#98c379"},
		editor.TokenInserted:  {"#50a14f", "#98c379"},
		editor.TokenDeleted:   {"#e45649", "#e06c75"},
		editor.TokenInvalid:   {"#ca1243", "#be5046"},
	}},
	{name: "Vitesse", text: lightDark{"#393a34", "#dbd7caee"}, tokens: map[editor.TokenKind]lightDark{
		editor.TokenKeyword:   {"#1e754f", "#4d9375"},
		editor.TokenType:      {"#2e8f82", "#5da994"},
		editor.TokenFunction:  {"#59873a", "#80a665"},
		editor.TokenVariable:  {"#b07d48", "#bd976a"},
		editor.TokenProperty:  {"#998418", "#b8a965"},
		editor.TokenConstant:  {"#a65e2b", "#c99076"},
		editor.TokenNumber:    {"#2f798a", "#4c9a91"},
		editor.TokenString:    {"#b56959", "#c98a7d"},
		editor.TokenEscape:    {"#bda437", "#e6cc77"},
		editor.TokenRegexp:    {"#ab5e3f", "#c4704f"},
		editor.TokenComment:   {"#a0ada0", "#758575dd"},
		editor.TokenOperator:  {"#ab5959", "#cb7676"},
		editor.TokenTag:       {"#1e754f", "#4d9375"},
		editor.TokenAttribute: {"#b07d48", "#bd976a"},
		editor.TokenMeta:      {"#b05a78", "#db889a"},
		editor.TokenHeading:   {"#1c6b48", "#4d9375"},
		editor.TokenLink:      {"#b56959", "#c98a7d"},
		editor.TokenCode:      {"#1c6b48", "#4d9375"},
		editor.TokenInserted:  {"#22863a", "#85e89d"},
		editor.TokenDeleted:   {"#b31d28", "#fdaeb7"},
		editor.TokenInvalid:   {"#b31d28", "#fdaeb7"},
	}},
}

// solarized is Solarized's accents, as its Vim theme gives them, the same
// over the text and comments of either appearance.
var solarized = func() codeThemeChoice {
	const (
		yellow = "#b58900"
		orange = "#cb4b16"
		red    = "#dc322f"
		violet = "#6c71c4"
		blue   = "#268bd2"
		cyan   = "#2aa198"
		green  = "#859900"
	)
	ch := codeThemeChoice{name: "Solarized", text: lightDark{"#657b83", "#839496"}, tokens: map[editor.TokenKind]lightDark{
		editor.TokenComment: {"#93a1a1", "#586e75"},
	}}
	for k, accent := range map[editor.TokenKind]string{
		editor.TokenKeyword:   green,
		editor.TokenOperator:  green,
		editor.TokenType:      yellow,
		editor.TokenFunction:  blue,
		editor.TokenProperty:  blue,
		editor.TokenConstant:  cyan,
		editor.TokenNumber:    cyan,
		editor.TokenString:    cyan,
		editor.TokenEscape:    red,
		editor.TokenRegexp:    red,
		editor.TokenTag:       blue,
		editor.TokenAttribute: yellow,
		editor.TokenMeta:      orange,
		editor.TokenHeading:   blue,
		editor.TokenLink:      violet,
		editor.TokenCode:      cyan,
		editor.TokenInserted:  green,
		editor.TokenDeleted:   red,
		editor.TokenInvalid:   red,
	} {
		ch.tokens[k] = lightDark{accent, accent}
	}
	return ch
}()

// codeThemes are the choices' themes, made once so that the editors are
// handed the same theme each time, and follow it only as it changes.
var codeThemes = func() map[string]*editor.Theme {
	themes := map[string]*editor.Theme{}
	for _, ch := range codeThemeChoices {
		themes[ch.name] = ch.theme()
	}
	return themes
}()

// theme is the choice's theme, the default's where it has no colors, with
// comments in italics. Its colors follow the window's appearance.
func (ch codeThemeChoice) theme() *editor.Theme {
	ct := &editor.Theme{} // the default's colors fill those left zero
	ct.Tokens[editor.TokenComment].Italic = true
	ct.Tokens[editor.TokenEmphasis].Italic = true
	ct.Tokens[editor.TokenHeading].Bold = true
	ct.Tokens[editor.TokenStrong].Bold = true
	ct.Tokens[editor.TokenKeyword].Bold = ch.boldKeywords
	if ch.tokens == nil {
		return ct
	}
	color := func(c lightDark) s.Color { return s.LightDark(s.Hex(c.light), s.Hex(c.dark)) }
	ct.Text = color(ch.text)
	for k := range ct.Tokens {
		ct.Tokens[k].Color = ct.Text
	}
	for k, c := range ch.tokens {
		ct.Tokens[k].Color = color(c)
	}
	return ct
}

// codeTheme is the theme of code the user chose.
func codeTheme(name string) *editor.Theme {
	if ct, ok := codeThemes[name]; ok {
		return ct
	}
	return codeThemes[codeThemeChoices[0].name]
}
