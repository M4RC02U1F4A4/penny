package exportdoc

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/ledger"
	"github.com/M4RC02U1F4A4/penny/backend/internal/report"
)

// The demo user is invented from code, with a fixed seed: it is the data of
// the mockups and of every browser check. Never derived from a real
// export (rule zero, CLAUDE.md).
//
//	go test ./internal/exportdoc -run TestDemoDocument -update-demo
var updateDemo = flag.Bool("update-demo", false, "rewrite testdata/demo-export.json")

const demoPath = "../../testdata/demo-export.json"

func sp(s string) *string { return &s }

type demo struct {
	Document
	r *rand.Rand
}

func (d *demo) txn(account, date string, amount int64, desc, category, merchant string) string {
	key := fmt.Sprintf("transaction-%d", len(d.Transactions)+1)
	t := Transaction{Key: key, AccountKey: &account, Date: civil.MustParse(date), Amount: amount, Description: desc}
	if category != "" {
		t.CategoryKey = sp(category)
	}
	if merchant != "" {
		t.MerchantKey = sp(merchant)
	}
	d.Transactions = append(d.Transactions, t)
	return key
}

func (d *demo) transfer(from, to, date string, amount, fee int64, note string) string {
	key := fmt.Sprintf("transfer-%d", len(d.Transfers)+1)
	t := Transfer{Key: key, FromAccountKey: from, ToAccountKey: to, Date: civil.MustParse(date), Amount: amount, Fee: fee, Note: note}
	d.Transfers = append(d.Transfers, t)
	return key
}

func (d *demo) between(lo, hi int) int64 { return int64(lo + d.r.IntN(hi-lo+1)) }

func demoDocument() Document {
	d := &demo{r: rand.New(rand.NewPCG(2026, 11))}
	d.Format, d.Version, d.ExportedAt = Format, Version, "2026-11-30T10:00:00Z"
	acc := func(key, name string, kind ledger.Kind, subtype, color, icon, opening string, balance int64, order int) Account {
		return Account{Key: key, Name: name, Kind: kind, Subtype: subtype, Color: color, Icon: icon,
			OpeningDate: civil.MustParse(opening), OpeningBalance: balance, SortOrder: order}
	}
	d.Accounts = []Account{
		acc("corrente", "Conto corrente", ledger.Cash, "current", "#2563eb", "landmark", "2025-10-01", 350000, 0),
		acc("carta", "Carta di credito", ledger.Cash, "credit_card", "#8b5cf6", "credit-card", "2025-10-01", 0, 1),
		acc("contanti", "Contanti", ledger.Cash, "cash", "#10b981", "banknote", "2025-10-01", 12000, 2),
		acc("titoli", "Portafoglio titoli", ledger.Investment, "brokerage", "#f59e0b", "trending-up", "2025-10-01", 1800000, 3),
		acc("pensione", "Fondo pensione", ledger.Investment, "pension", "#14b8a6", "piggy-bank", "2025-10-01", 900000, 4),
		acc("deposito", "Conto deposito", ledger.Investment, "deposit", "#ef4444", "vault", "2025-10-01", 500000, 5),
	}
	cat := func(key, name, color, icon string, parent *string, order int) Category {
		return Category{Key: key, Name: name, Color: color, Icon: icon, ParentKey: parent, SortOrder: order}
	}
	d.Categories = []Category{
		cat("abbigliamento", "Abbigliamento", "#16a34a", "shirt", nil, 0),
		cat("abbonamenti", "Abbonamenti", "#15803d", "repeat", nil, 1),
		cat("casa", "Casa", "#ea580c", "house", nil, 2),
		cat("cibo", "Cibo", "#4ade80", "utensils", nil, 3),
		cat("ristoranti", "Ristoranti", "#4ade80", "utensils", sp("cibo"), 0),
		cat("spesa", "Spesa", "#4ade80", "shopping-basket", sp("cibo"), 1),
		cat("macchina", "Macchina", "#6366f1", "car", nil, 4),
		cat("carburante", "Carburante", "#6366f1", "fuel", sp("macchina"), 0),
		cat("regali", "Regali", "#dc2626", "gift", nil, 5),
		cat("salute", "Salute", "#db2777", "heart", nil, 6),
		cat("medicine", "Medicine", "#db2777", "pill", sp("salute"), 0),
		cat("stipendio", "Stipendio", "#059669", "briefcase", nil, 7),
		cat("svago", "Svago", "#38bdf8", "ticket", nil, 8),
		cat("tech", "Tech", "#ec4899", "laptop", nil, 9),
		cat("trasporti", "Trasporti", "#0ea5e9", "train-front", nil, 10),
		cat("viaggi", "Viaggi", "#8b5cf6", "plane", nil, 11),
		{Key: "investimenti", Name: "Investimenti", Color: "#0d9488", Icon: "trending-up", SystemKey: sp("investments"), SortOrder: 1000},
		{Key: "gestione", Name: "Spese di gestione", Color: "#b45309", Icon: "settings", ParentKey: sp("investimenti"), SystemKey: sp("investment_fees"), SortOrder: 1001},
	}
	for _, m := range [][2]string{
		{"supermercato", "Supermercato"}, {"forno", "Pizzeria Il Forno"}, {"distributore", "Distributore"},
		{"cinema", "Cinema"}, {"farmacia", "Farmacia"}, {"libreria", "Libreria"}, {"elettronica", "Negozio di elettronica"},
		{"telefono", "Operatore telefonico"}, {"treno", "Ferrovie"}, {"azienda", "Azienda"}, {"abiti", "Negozio di abiti"},
	} {
		d.Merchants = append(d.Merchants, Merchant{Key: m[0], Name: m[1]})
	}

	monthly := func(key, kind, account string, amount int64, desc, category, merchant string, day int, auto bool, to string, fee int64) Series {
		s := Series{Key: key, Kind: kind, AccountKey: account, Amount: amount, Description: desc, EveryN: 1, Unit: "month",
			AnchorDate: civil.New(2025, 10, day), StartDate: civil.New(2025, 10, day), Active: true, AutoPost: auto,
			CreatedOn: civil.MustParse("2025-10-01"), Fee: fee}
		if category != "" {
			s.CategoryKey = sp(category)
		}
		if merchant != "" {
			s.MerchantKey = sp(merchant)
		}
		if to != "" {
			s.ToAccountKey = sp(to)
		}
		return s
	}
	d.Series = []Series{
		monthly("stipendio", "transaction", "corrente", 286000, "Stipendio", "stipendio", "azienda", 27, false, "", 0),
		monthly("telefono", "transaction", "carta", -1199, "Telefono", "abbonamenti", "telefono", 5, true, "", 0),
		monthly("treno", "transaction", "corrente", -5800, "Abbonamento treno", "trasporti", "treno", 1, true, "", 0),
		monthly("pensione", "transfer", "corrente", 20000, "", "", "", 15, true, "pensione", 0),
		monthly("titoli", "transfer", "corrente", 40000, "", "", "", 27, true, "titoli", 295),
	}
	d.Series[3].Note, d.Series[4].Note = "Versamento al fondo", "Versamento mensile"
	occur := func(series string, due civil.Date, tx, tr string) {
		o := Occurrence{SeriesKey: series, DueDate: due, State: "posted"}
		if tx != "" {
			o.TransactionKey = sp(tx)
		}
		if tr != "" {
			o.TransferKey = sp(tr)
		}
		d.Occurrences = append(d.Occurrences, o)
	}

	titoli, pensione := int64(1800000), int64(900000)
	var cardSpent int64
	for m := 0; m < 14; m++ {
		first := civil.New(2025, 10+0, 1).AddMonths(m, 1)
		y, mo, _ := first.YMD()
		day := func(n int) string { return civil.New(y, mo, n).String() }
		_, _, last := civil.EndOfMonth(first).YMD()

		occur("treno", civil.New(y, mo, 1), d.txn("corrente", day(1), -5800, "Abbonamento treno", "trasporti", "treno"), "")
		occur("telefono", civil.New(y, mo, 5), d.txn("carta", day(5), -1199, "Telefono", "abbonamenti", "telefono"), "")
		cardSpent += 1199
		if m > 0 {
			d.transfer("corrente", "carta", day(10), cardSpent, 0, "Saldo carta")
			cardSpent = 0
		}
		occur("pensione", civil.New(y, mo, 15), "", d.transfer("corrente", "pensione", day(15), 20000, 0, "Versamento al fondo"))
		pensione += 20000
		d.transfer("corrente", "contanti", day(3), 10000, 0, "Prelievo")

		for _, n := range []int{4, 11, 18, 25} {
			account := "corrente"
			if n%2 == 1 {
				account = "carta"
			}
			amount := -d.between(4000, 9500)
			d.txn(account, day(n), amount, "Spesa settimanale", "spesa", "supermercato")
			if account == "carta" {
				cardSpent -= amount
			}
		}
		for i := 0; i < 2+d.r.IntN(2); i++ {
			amount := -d.between(25, 55) * 100
			d.txn("carta", day(6+i*9), amount, "Cena", "ristoranti", "forno")
			cardSpent -= amount
		}
		for _, n := range []int{8, 22} {
			amount := -d.between(55, 70) * 100
			d.txn("carta", day(n), amount, "Pieno", "carburante", "distributore")
			cardSpent -= amount
		}
		d.txn("contanti", day(20), -2240, "Due biglietti", "svago", "cinema")
		if m%2 == 0 {
			d.txn("carta", day(13), -d.between(30, 90)*100, "Maglione", "abbigliamento", "abiti")
		}
		if m%3 == 1 {
			d.txn("corrente", day(17), -d.between(80, 400)*100, "Accessori", "tech", "elettronica")
			d.txn("contanti", day(12), -1890, "Farmaci", "medicine", "farmacia")
		}
		if m%3 == 2 {
			d.txn("corrente", day(27), 1199, "Rimborso telefono", "abbonamenti", "azienda")
		}
		if m == 2 || m == 9 {
			d.txn("carta", day(14), -d.between(400, 900)*100, "Weekend fuori", "viaggi", "")
		}
		if m == 2 {
			d.txn("carta", day(20), -12000, "Regalo", "regali", "libreria")
		}
		d.txn("corrente", day(2), -d.between(60, 90)*100, "Bolletta", "casa", "")

		occur("stipendio", civil.New(y, mo, 27), d.txn("corrente", day(27), 286000, "Stipendio", "stipendio", "azienda"), "")
		occur("titoli", civil.New(y, mo, 27), "", d.transfer("corrente", "titoli", day(27), 40000, 295, "Versamento mensile"))
		titoli += 40000

		// Investments grow a little; valuations at the end of the month.
		titoli += titoli * d.between(-8, 14) / 1000
		d.Valuations = append(d.Valuations, Valuation{AccountKey: "titoli", Date: civil.New(y, mo, last), Value: titoli})
		if mo%3 == 0 {
			pensione += pensione * d.between(2, 12) / 1000
			d.Valuations = append(d.Valuations, Valuation{AccountKey: "pensione", Date: civil.New(y, mo, last), Value: pensione})
		}
	}
	d.Valuations = append(d.Valuations, Valuation{AccountKey: "deposito", Date: civil.MustParse("2026-06-30"), Value: 511250})
	d.txn("titoli", "2026-06-15", 4500, "Dividendo", "", "")
	d.txn("titoli", "2026-06-15", -1170, "Ritenuta sul dividendo", "", "")
	review := d.txn("carta", "2026-11-29", -2140, "Pagamento POS 4471", "", "")
	d.Transactions[len(d.Transactions)-1].NeedsReview = true
	_ = review
	// Two goals (issue #237): a pot in the current account, and the deposit
	// account followed whole.
	corrente, due := "corrente", civil.MustParse("2027-07-31")
	d.Goals = []Goal{
		{Key: "vacanza", Name: "Vacanza", Target: 300000, Due: &due, Icon: "plane", Color: "#61c9ea", Kind: report.GoalPot, AccountKey: &corrente,
			Moves: []GoalMove{{civil.MustParse("2026-09-01"), 40000}, {civil.MustParse("2026-10-01"), 40000}, {civil.MustParse("2026-11-01"), 40000}}},
		{Key: "emergenze", Name: "Fondo emergenze", Target: 600000, Icon: "vault", Color: "#4da568", Kind: report.GoalAccounts, AccountKeys: []string{"deposito"}},
	}
	return d.Document
}

func TestDemoDocument(t *testing.T) {
	doc := demoDocument()
	if ps := Validate(doc); len(ps) > 0 {
		t.Fatalf("%+v", ps)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", " ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	if *updateDemo {
		if err := os.WriteFile(demoPath, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(demoPath)
	if err != nil {
		t.Fatalf("%v (run with -update-demo)", err)
	}
	if !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("testdata/demo-export.json is not what demoDocument builds: run with -update-demo")
	}
}

func TestValidateCatchesProblems(t *testing.T) {
	doc := demoDocument()
	doc.Version = 2
	doc.Transactions[0].AccountKey = sp("nope")
	doc.Categories[4].ParentKey = sp("ristoranti")
	doc.Valuations[0].AccountKey = "corrente"
	doc.Transfers[0].ToAccountKey = doc.Transfers[0].FromAccountKey
	want := map[string]string{
		"version":                     "export_version_unsupported",
		"transactions[0].account_key": "unknown_key",
		"categories[4].parent_key":    "category_depth_exceeded",
		"valuations[0].account_key":   "valuation_on_cash_account",
		"transfers[0].to_account_key": "transfer_same_account",
	}
	got := map[string]string{}
	for _, p := range Validate(doc) {
		got[p.Path] = p.Code
	}
	for path, code := range want {
		if got[path] != code {
			t.Errorf("%s: %q, want %q (all: %v)", path, got[path], code, got)
		}
	}
}

// Issue #78: a duplicate external_id and an oversized section are refused
// before the import starts.
func TestValidateExternalIDsAndSizes(t *testing.T) {
	doc := demoDocument()
	doc.Transactions[0].ExternalID = sp("riga-1")
	doc.Transactions[5].ExternalID = sp("riga-1")
	doc.Transfers[0].ExternalID = sp("riga-1") // another section: allowed
	doc.Transfers[1].ExternalID = sp("bonifico-1")
	doc.Transfers[2].ExternalID = sp("bonifico-1")
	check := func(doc Document, want map[string]string) {
		t.Helper()
		got := map[string]string{}
		for _, p := range Validate(doc) {
			got[p.Path] = p.Code
		}
		for path, code := range want {
			if got[path] != code {
				t.Errorf("%s: %q, want %q (all: %v)", path, got[path], code, got)
			}
		}
		if len(got) != len(want) {
			t.Errorf("extra problems: %v", got)
		}
	}
	check(doc, map[string]string{
		"transactions[5].external_id": "duplicate_external_id",
		"transfers[2].external_id":    "duplicate_external_id",
	})
	// Too many rows: that is all Validate says.
	for i := range 501 {
		doc.Accounts = append(doc.Accounts, Account{Key: fmt.Sprint("extra-", i), Name: fmt.Sprint("Conto ", i), Kind: "cash", Subtype: "current"})
	}
	check(doc, map[string]string{"accounts": "too_many"})
}

// A document brings in nothing the API would refuse: the same names,
// colours, icons, text lengths and amounts, at the document's paths.
func TestValidateAppliesAPIRules(t *testing.T) {
	doc := demoDocument()
	long := func(n int) string { return strings.Repeat("a", n) }
	doc.Accounts[0].Name = long(61)
	doc.Accounts[1].Color = "blu"
	doc.Accounts[2].Icon = "Icona Grande"
	doc.Accounts[3].Kind = "crypto"
	doc.Categories[0].Name = ""
	doc.Categories[1].Color = "#12345"
	doc.Merchants[0].Name = long(61)
	doc.Valuations[0].Value = ledger.MaxAmount + 1
	doc.Transactions[0].Description = long(201)
	doc.Transactions[1].Note = long(2001)
	doc.Transactions[2].ExternalID = sp(long(201))
	doc.Transactions[3].ExternalID = sp("")
	doc.Transfers[0].Note = long(2001)
	doc.Transfers[1].ExternalID = sp("")
	doc.Transfers[2].Amount = 0
	doc.Transfers[3].Fee = -1
	doc.Series[0].EveryN = 1001
	doc.Series[1].Unit = "fortnight"
	doc.Series[2].Description = long(201)
	doc.Series[3].Note = long(2001)
	doc.Series[4].Kind = "loan"
	doc.Occurrences[0].State = "upcoming"
	doc.Occurrences[2].DueDate = doc.Occurrences[1].DueDate
	doc.Occurrences[2].SeriesKey = doc.Occurrences[1].SeriesKey
	want := map[string]string{
		"accounts[0].name":            "invalid",
		"accounts[1].color":           "invalid",
		"accounts[2].icon":            "invalid",
		"accounts[3].kind":            "invalid",
		"categories[0].name":          "invalid",
		"categories[1].color":         "invalid",
		"merchants[0].name":           "invalid",
		"valuations[0].value":         "out_of_range",
		"transactions[0].description": "too_long",
		"transactions[1].note":        "too_long",
		"transactions[2].external_id": "invalid",
		"transactions[3].external_id": "invalid",
		"transfers[0].note":           "too_long",
		"transfers[1].external_id":    "invalid",
		"transfers[2].amount":         "invalid",
		"transfers[3].amount":         "invalid",
		"series[0].every_n":           "invalid",
		"series[1].unit":              "invalid",
		"series[2].description":       "too_long",
		"series[3].note":              "too_long",
		"series[4].kind":              "invalid",
		"occurrences[0].state":        "invalid",
		"occurrences[2].due_date":     "duplicate",
	}
	got := map[string]string{}
	for _, p := range Validate(doc) {
		got[p.Path] = p.Code
	}
	for path, code := range want {
		if got[path] != code {
			t.Errorf("%s: %q, want %q", path, got[path], code)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d problems, want %d: %v", len(got), len(want), got)
	}
	// The limits themselves are accepted.
	doc = demoDocument()
	doc.Accounts[0].Name = strings.Repeat("è", 60)
	doc.Transactions[0].Description = strings.Repeat("è", 200)
	doc.Transactions[0].ExternalID = sp(long(200))
	doc.Series[0].EveryN = 1000
	if ps := Validate(doc); len(ps) > 0 {
		t.Fatalf("%+v", ps)
	}
}

func TestValidateSystemCategories(t *testing.T) {
	codes := func(doc Document) map[string]string {
		got := map[string]string{}
		for _, p := range Validate(doc) {
			got[p.Path] = p.Code
		}
		return got
	}
	add := func(doc *Document, c Category) string {
		doc.Categories = append(doc.Categories, c)
		return fmt.Sprintf("categories[%d].system_key", len(doc.Categories)-1)
	}

	// A document older than issue #15: Commissioni with the system key
	// fees, Spese di gestione at the top. Both accepted.
	doc := demoDocument()
	for i := range doc.Categories {
		if doc.Categories[i].Key == "gestione" {
			doc.Categories[i].ParentKey = nil
		}
	}
	add(&doc, Category{Key: "commissioni", Name: "Commissioni", Color: "#c026d3", Icon: "receipt", SystemKey: sp(LegacyKeyFees)})
	if got := codes(doc); len(got) != 0 {
		t.Fatalf("older document refused: %v", got)
	}

	// Nothing of one's own under Investimenti, no unknown key, no system
	// category under an ordinary one.
	doc = demoDocument()
	under := add(&doc, Category{Key: "azioni", Name: "Azioni", ParentKey: sp("investimenti")})
	unknown := add(&doc, Category{Key: "x", Name: "X", SystemKey: sp("taxes")})
	moved := add(&doc, Category{Key: "y", Name: "Y", ParentKey: sp("cibo"), SystemKey: sp("investment_fees")})
	got := codes(doc)
	for _, path := range []string{under, unknown, moved} {
		if got[path] != "invalid" {
			t.Errorf("%s: %q (all: %v)", path, got[path], got)
		}
	}
}
