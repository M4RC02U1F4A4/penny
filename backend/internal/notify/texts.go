package notify

// texts are the words of a notification in one language: the server writes
// them, since the device shows them as they come (issue #156). They match
// the interface's dictionaries (frontend/src/i18n).
type texts struct {
	due     func(what string) string
	overdue string
	over    string
	pace    string
}

var allTexts = map[string]texts{
	"it": {due: func(w string) string { return "Da confermare: " + w }, overdue: "scaduta", over: "Budget sforato", pace: "Budget sopra il ritmo"},
	"en": {due: func(w string) string { return "To confirm: " + w }, overdue: "overdue", over: "Over budget", pace: "Budget above pace"},
	"fr": {due: func(w string) string { return "À confirmer : " + w }, overdue: "en retard", over: "Budget dépassé", pace: "Budget au-dessus du rythme"},
	"es": {due: func(w string) string { return "Por confirmar: " + w }, overdue: "vencido", over: "Presupuesto excedido", pace: "Presupuesto por encima del ritmo"},
	"de": {due: func(w string) string { return "Zu bestätigen: " + w }, overdue: "überfällig", over: "Budget überschritten", pace: "Budget über dem Tempo"},
}

// textsFor returns a language's words, Italian for one Penny does not speak.
func textsFor(lang string) texts {
	if t, ok := allTexts[lang]; ok {
		return t
	}
	return allTexts["it"]
}
