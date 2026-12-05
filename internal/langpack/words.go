package langpack

import "slices"

// Language words, written as escapes: source files stay in English (17 §4).

// langWords are a language's words: sub are matched anywhere in a lower-case name (native
// words), tok as whole tokens (English names and codes).
type langWords struct {
	sub, tok []string
}

var chineseSub = []string{
	"\u6c49\u5316", "\u6f22\u5316", "\u4e2d\u6587", "\u7b80\u4e2d", "\u7e41\u4e2d", "\u7b80\u4f53", "\u7c21\u9ad4",
	"\u7e41\u9ad4", "\u7e41\u4f53", "\u6b63\u9ad4", "\u7ffb\u8bd1", "\u7ffb\u8b6f",
}

// chineseOnly are Chinese words Japanese does not use: a Japanese pack never carries them.
var chineseOnly = []string{"\u6c49\u5316", "\u6f22\u5316", "\u7b80\u4e2d", "\u7b80\u4f53", "\u7ffb\u8bd1", "\u7ffb\u8b6f"}

// words by language key (Key). A language missing here has only its English name and code.
var words = map[string]langWords{
	"chinesesimplified":  {sub: chineseSub, tok: []string{"chinese", "zh", "cn", "chs", "zhcn", "schinese", "simplified"}},
	"chinesetraditional": {sub: chineseSub, tok: []string{"chinese", "zh", "cht", "tw", "zhtw", "tchinese", "traditional"}},
	"japanese":           {sub: []string{"\u65e5\u672c\u8a9e", "\u7ffb\u8a33", "\u548c\u8a33"}, tok: []string{"japanese", "jp", "jpn", "ja"}},
	"korean":             {sub: []string{"\ud55c\uad6d\uc5b4", "\ud55c\uae00", "\ubc88\uc5ed"}, tok: []string{"korean", "kor", "kr", "ko"}},
	"russian": {sub: []string{"\u0440\u0443\u0441", "\u043f\u0435\u0440\u0435\u0432\u043e\u0434"},
		tok: []string{"russian", "rus", "ru"}},
	// English: what a pack for an English player calls itself (packs translating Chinese,
	// Japanese, Korean or Russian Mods into English), written in English or the original's
	// language (Chinese, Japanese, Korean and Russian words for English)
	"english": {sub: []string{"\u82f1\u6587", "\u82f1\u8bed", "\u82f1\u8a9e", "\uc601\uc5b4", "\u0430\u043d\u0433\u043b\u0438\u0439\u0441\u043a"},
		tok: []string{"english", "eng"}},
	"ukrainian":    {sub: []string{"\u0443\u043a\u0440\u0430\u0457\u043d", "\u043f\u0435\u0440\u0435\u043a\u043b\u0430\u0434"}, tok: []string{"ukrainian", "ua", "ukr"}},
	"german":       {sub: []string{"\u00fcbersetzung"}, tok: []string{"german", "deutsch", "deutsche", "ger"}},
	"french":       {sub: []string{"fran\u00e7ais"}, tok: []string{"french", "francais", "fr"}},
	"spanish":      {sub: []string{"espa\u00f1ol", "traducci\u00f3n"}, tok: []string{"spanish", "espanol", "esp"}},
	"spanishlatin": {sub: []string{"espa\u00f1ol", "traducci\u00f3n"}, tok: []string{"spanish", "espanol", "latam", "latino"}},
	"portuguesebrazilian": {sub: []string{"portugu\u00eas", "tradu\u00e7\u00e3o"},
		tok: []string{"portuguese", "portugues", "brazilian", "ptbr", "br"}},
	"portuguese": {sub: []string{"portugu\u00eas", "tradu\u00e7\u00e3o"}, tok: []string{"portuguese", "portugues", "pt"}},
	"polish":     {sub: []string{"t\u0142umaczenie"}, tok: []string{"polish", "polski", "pl"}},
	"italian":    {tok: []string{"italian", "italiano", "ita"}},
	"turkish":    {sub: []string{"t\u00fcrk\u00e7e"}, tok: []string{"turkish", "turkce", "tr"}},
	"czech":      {tok: []string{"czech", "cesky", "cz"}},
	"hungarian":  {tok: []string{"hungarian", "magyar", "hu"}},
	"dutch":      {tok: []string{"dutch", "nederlands", "nl"}},
	"swedish":    {tok: []string{"swedish", "svenska"}},
	"finnish":    {tok: []string{"finnish", "suomi"}},
	"danish":     {tok: []string{"danish", "dansk"}},
	"norwegian":  {tok: []string{"norwegian", "norsk"}},
	"greek":      {tok: []string{"greek"}},
	"romanian":   {tok: []string{"romanian", "romana"}},
	"vietnamese": {tok: []string{"vietnamese", "vn"}},
	"thai":       {tok: []string{"thai"}},
}

// nativeMarks are words that say a name is written for a player of another language than
// English (a Chinese, Japanese or Korean translation): an English pack never carries them.
var nativeMarks = append(slices.Clone(chineseOnly), "\u65e5\u672c\u8a9e", "\u548c\u8a33", "\ud55c\uad6d\uc5b4", "\ud55c\uae00")

// Words for "translation" that do not say into which language.
var (
	translationSub = []string{
		"\u6c49\u5316", "\u7ffb\u8bd1", "\u7ffb\u8b6f", "\u7ffb\u8a33", "\ubc88\uc5ed", "\u043f\u0435\u0440\u0435\u0432\u043e\u0434",
		"\u043f\u0435\u0440\u0435\u043a\u043b\u0430\u0434", "\u00fcbersetzung", "traducci\u00f3n", "tradu\u00e7\u00e3o", "t\u0142umaczenie",
	}
	translationTok = []string{"translation", "translations", "translated", "localization", "localisation", "l10n", "traduction", "traduzione", "ceviri"}
)

// stopWords carry no Mod's identity in a name match.
var stopWords = []string{"the", "a", "an", "of", "and", "for", "mod", "mods", "pack", "patch", "patches", "version", "edition", "for", "with", "by", "to", "in", "on", "continued", "updated", "unofficial", "fork"}

// names are the English names of the game's language folders by key (Key), for showing a
// folder as a language (the details' languages row, 16 §4.1); the interface translates them.
var names = map[string]string{
	"catalan": "Catalan", "chinesesimplified": "Chinese (Simplified)", "chinesetraditional": "Chinese (Traditional)",
	"czech": "Czech", "danish": "Danish", "dutch": "Dutch", "english": "English", "estonian": "Estonian",
	"finnish": "Finnish", "french": "French", "german": "German", "greek": "Greek", "hungarian": "Hungarian",
	"italian": "Italian", "japanese": "Japanese", "korean": "Korean", "norwegian": "Norwegian", "polish": "Polish",
	"portuguese": "Portuguese", "portuguesebrazilian": "Portuguese (Brazil)", "romanian": "Romanian",
	"russian": "Russian", "slovak": "Slovak", "spanish": "Spanish", "spanishlatin": "Spanish (Latin America)",
	"swedish": "Swedish", "turkish": "Turkish", "ukrainian": "Ukrainian", "vietnamese": "Vietnamese", "thai": "Thai",
}

// Name is the English name of the language of a folder ("ChineseSimplified (...)" →
// "Chinese (Simplified)"), "" when it is not one of the game's.
func Name(folder string) string { return names[Key(folder)] }
