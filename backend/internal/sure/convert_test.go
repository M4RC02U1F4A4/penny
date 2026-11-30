package sure

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/civil"
	"github.com/M4RC02U1F4A4/penny/backend/internal/exportdoc"
)

// The fixture is an invented Sure export, written by hand from Sure's
// public source (rule zero: never from a real file).
func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/all.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func convert(t *testing.T, data []byte) (exportdoc.Document, Report) {
	t.Helper()
	doc, rep, err := Convert(data, Options{Today: civil.MustParse("2026-11-30")})
	if err != nil {
		t.Fatal(err)
	}
	return doc, rep
}

func TestAmountCents(t *testing.T) {
	cases := map[string]int64{"12.34": 1234, "-2860.00": -286000, "64.125": 6413, "-0.005": -1, "400": 40000, "18550.5": 1855050, "": 0}
	for in, want := range cases {
		if got, err := amount(in).cents(); err != nil || got != want {
			t.Errorf("%q: %d %v", in, got, err)
		}
	}
	if _, err := amount("abc").cents(); err == nil {
		t.Error("abc accepted")
	}
}

func TestConvert(t *testing.T) {
	doc, rep := convert(t, fixture(t))
	if len(doc.Accounts) != 4 || rep.Skipped["loan and liability accounts"] != 1 {
		t.Fatalf("accounts %+v %+v", doc.Accounts, rep.Skipped)
	}
	acc := map[string]exportdoc.Account{}
	for _, a := range doc.Accounts {
		acc[a.Name] = a
	}
	if a := acc["Conto corrente"]; a.Kind != "cash" || a.Subtype != "current" || a.OpeningBalance != 250000 || a.OpeningDate.String() != "2026-01-01" {
		t.Fatalf("opening anchor: %+v", a)
	}
	if a := acc["Carta di credito"]; a.Subtype != "credit_card" || a.OpeningDate.String() != "2026-01-20" || a.OpeningBalance != 0 {
		t.Fatalf("no anchor opens at the first movement: %+v", a)
	}
	if !acc["Conto vecchio"].Archived || acc["Conto vecchio"].Subtype != "savings" {
		t.Fatalf("disabled account: %+v", acc["Conto vecchio"])
	}

	// One transfer from the two legs, the sign flipped everywhere else.
	if len(doc.Transfers) != 1 || doc.Transfers[0].Amount != 40000 || doc.Transfers[0].Note != "Versamento mensile" {
		t.Fatalf("transfers %+v", doc.Transfers)
	}
	amounts := map[string]int64{}
	for _, tx := range doc.Transactions {
		amounts[tx.Description] = tx.Amount
	}
	want := map[string]int64{"Stipendio gennaio": 286000, "Spesa settimanale": -6413, "Pagamento POS": -2140, "Cena": -6000, "Spesa": -3000}
	if len(amounts) != len(want) {
		t.Fatalf("transactions %v", amounts)
	}
	for k, v := range want {
		if amounts[k] != v {
			t.Errorf("%s: %d, want %d", k, amounts[k], v)
		}
	}
	for _, tx := range doc.Transactions {
		if tx.Description == "Pagamento POS" && !tx.NeedsReview {
			t.Error("uncategorised not marked for review")
		}
		if tx.Description == "Spesa settimanale" && (tx.MerchantKey == nil || tx.CategoryKey == nil || tx.Note != "con amici") {
			t.Errorf("%+v", tx)
		}
	}

	// Investment valuations travel; a cash reconciliation does not.
	if len(doc.Valuations) != 1 || doc.Valuations[0].Value != 1855050 {
		t.Fatalf("valuations %+v", doc.Valuations)
	}
	if len(doc.Merchants) != 1 {
		t.Fatalf("merchants by name: %+v", doc.Merchants)
	}
	for _, c := range doc.Categories {
		if c.Name == "Stipendio" && (c.Color != "#64748b" || c.Icon != "tag") {
			t.Errorf("bad colour or icon kept: %+v", c)
		}
		if c.Name == "Spesa" && c.ParentKey == nil {
			t.Error("child before its parent lost its parent")
		}
	}
	for _, reason := range []string{"transactions excluded in Sure", "tags", "reconciliations of cash accounts (Penny computes their balance)"} {
		if rep.Skipped[reason] == 0 {
			t.Errorf("not reported: %s", reason)
		}
	}
	if ps := exportdoc.Validate(doc); len(ps) > 0 {
		t.Fatal(ps)
	}
}

func TestConvertZIP(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("all.ndjson")
	_, _ = w.Write(fixture(t))
	_ = zw.Close()
	doc, _ := convert(t, buf.Bytes())
	if len(doc.Accounts) != 4 {
		t.Fatal(len(doc.Accounts))
	}
}

func TestForeignCurrency(t *testing.T) {
	data := strings.Replace(string(fixture(t)), `"amount":"21.40","currency":"EUR"`, `"amount":"21.40","currency":"USD"`, 1)
	if _, _, err := Convert([]byte(data), Options{Today: civil.MustParse("2026-11-30")}); err == nil {
		t.Fatal("foreign currency accepted")
	}
	_, rep, err := Convert([]byte(data), Options{Today: civil.MustParse("2026-11-30"), SkipForeign: true})
	if err != nil || rep.Skipped["rows in another currency"] != 1 {
		t.Fatal(err, rep.Skipped)
	}
}

func TestUnevenTransferStaysTwoTransactions(t *testing.T) {
	data := strings.Replace(string(fixture(t)), `"amount":"-400","currency"`, `"amount":"-398.50","currency"`, 1)
	doc, rep := convert(t, []byte(data))
	if len(doc.Transfers) != 0 || rep.Skipped["transfers whose two sides differ (kept as two transactions to review)"] != 1 {
		t.Fatalf("%+v", doc.Transfers)
	}
}
