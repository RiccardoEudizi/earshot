package session

// Language is one of the languages Cohere Transcribe 2 Nano reads.
type Language struct {
	Code string
	Name string
}

// Languages lists the model's 14 languages. "auto" lets the recognizer
// decide; the proofreader then keeps each line's language.
var Languages = []Language{
	{"auto", "Auto-detect"},
	{"ar", "Arabic"},
	{"zh", "Chinese (Mandarin)"},
	{"nl", "Dutch"},
	{"en", "English"},
	{"fr", "French"},
	{"de", "German"},
	{"el", "Greek"},
	{"it", "Italian"},
	{"ja", "Japanese"},
	{"ko", "Korean"},
	{"pl", "Polish"},
	{"pt", "Portuguese"},
	{"es", "Spanish"},
	{"vi", "Vietnamese"},
}

// LanguageName returns the English name of a code, or the code itself.
func LanguageName(code string) string {
	if code == "" {
		return "Auto-detect"
	}
	for _, l := range Languages {
		if l.Code == code {
			return l.Name
		}
	}
	return code
}
