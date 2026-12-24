package api

import (
	"net/http"
	"testing"

	"github.com/M4RC02U1F4A4/penny/backend/internal/store"
)

func (c *client) category(name, parent string) store.Category {
	c.ts.t.Helper()
	body := map[string]any{"name": name}
	if parent != "" {
		body["parent_id"] = parent
	}
	var cat store.Category
	c.must(http.MethodPost, "/categories", body, http.StatusCreated, &cat)
	return cat
}

func (c *client) merchant(name string) store.Merchant {
	c.ts.t.Helper()
	var m store.Merchant
	c.must(http.MethodPost, "/merchants", map[string]any{"name": name}, http.StatusCreated, &m)
	return m
}

func (c *client) systemCategory(key string) store.Category {
	c.ts.t.Helper()
	var list struct{ Items []store.Category }
	c.must(http.MethodGet, "/categories", nil, http.StatusOK, &list)
	for _, cat := range list.Items {
		if cat.SystemKey != nil && *cat.SystemKey == key {
			return cat
		}
	}
	c.ts.t.Fatalf("no system category %s", key)
	return store.Category{}
}

// rawCategorised inserts a categorised transaction behind the API's back.
func (ts *testServer) rawCategorised(userID, accountID, categoryID, merchantID string, amount int64) {
	ts.t.Helper()
	var merchant any
	if merchantID != "" {
		merchant = merchantID
	}
	if _, err := ts.store.DB().Exec(`INSERT INTO transactions (id, user_id, account_id, date, amount, category_id, merchant_id, created_at, updated_at)
		VALUES ($1, $2, $3, '2026-11-20', $4, $5, $6, 'x', 'x')`, store.NewID(), userID, accountID, amount, categoryID, merchant); err != nil {
		ts.t.Fatal(err)
	}
}

func (ts *testServer) count(query string, args ...any) int {
	ts.t.Helper()
	var n int
	if err := ts.store.DB().QueryRow(query, args...).Scan(&n); err != nil {
		ts.t.Fatal(err)
	}
	return n
}

func TestCategoryDepthExceeded(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "Frutta", "parent_id": spesa.ID}, http.StatusUnprocessableEntity, "category_depth_exceeded")
	svago := alice.category("Svago", "")
	alice.wantProblem(http.MethodPatch, "/categories/"+cibo.ID, map[string]any{"parent_id": svago.ID}, http.StatusUnprocessableEntity, "category_depth_exceeded")
	alice.wantProblem(http.MethodPatch, "/categories/"+svago.ID, map[string]any{"parent_id": svago.ID}, http.StatusUnprocessableEntity, "category_depth_exceeded")
	var moved store.Category
	alice.must(http.MethodPatch, "/categories/"+spesa.ID, map[string]any{"parent_id": nil}, http.StatusOK, &moved)
	if moved.ParentID != nil {
		t.Fatal("still a subcategory")
	}
}

func TestSystemCategoryLocked(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	fees := alice.systemCategory("investment_fees")
	cibo := alice.category("Cibo", "")
	path := "/categories/" + fees.ID
	alice.wantProblem(http.MethodPatch, path, map[string]any{"name": "Altro"}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPatch, path, map[string]any{"parent_id": cibo.ID}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPost, path+"/delete", map[string]any{"move_to": nil}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "Sotto", "parent_id": fees.ID}, http.StatusConflict, "system_category_locked")
	// Spese di gestione stays under Investimenti, which takes no other
	// subcategory and cannot go under another category.
	investments := alice.systemCategory("investments")
	alice.wantProblem(http.MethodPatch, path, map[string]any{"parent_id": nil}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "Sotto", "parent_id": investments.ID}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPatch, "/categories/"+cibo.ID, map[string]any{"parent_id": investments.ID}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPatch, "/categories/"+investments.ID, map[string]any{"parent_id": cibo.ID}, http.StatusConflict, "system_category_locked")
	alice.wantProblem(http.MethodPost, "/categories/"+investments.ID+"/delete", map[string]any{"move_to": nil}, http.StatusConflict, "system_category_locked")
	var got store.Category
	alice.must(http.MethodPatch, path, map[string]any{"color": "#123456", "icon": "coins", "sort_order": 3}, http.StatusOK, &got)
	if got.Color != "#123456" || got.Name != "Spese di gestione" || got.ParentID == nil || *got.ParentID != investments.ID {
		t.Fatalf("%+v", got)
	}
}

func TestDeleteCategoryMovesTransactions(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cibo := alice.category("Cibo", "")
	spesa := alice.category("Spesa", cibo.ID)
	ristoranti := alice.category("Ristoranti", cibo.ID)
	altro := alice.category("Altro", "")
	ts.rawCategorised(alice.user.ID, acc.ID, cibo.ID, "", -1000)
	ts.rawCategorised(alice.user.ID, acc.ID, spesa.ID, "", -6412)
	ts.rawCategorised(alice.user.ID, acc.ID, ristoranti.ID, "", -3850)
	alice.wantProblem(http.MethodPost, "/categories/"+cibo.ID+"/delete", map[string]any{"move_to": spesa.ID}, http.StatusUnprocessableEntity, codeInvalid)
	alice.wantProblem(http.MethodPost, "/categories/"+cibo.ID+"/delete", map[string]any{}, http.StatusUnprocessableEntity, codeValidationFailed)
	alice.must(http.MethodPost, "/categories/"+cibo.ID+"/delete", map[string]any{"move_to": altro.ID}, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE category_id = $1`, altro.ID); n != 3 {
		t.Fatalf("moved %d", n)
	}
	if n := ts.count(`SELECT COUNT(*) FROM categories WHERE user_id = $1`, alice.user.ID); n != 4 {
		t.Fatalf("categories left %d (3 system + Altro)", n)
	}
}

func TestDeleteCategoryToNone(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	svago := alice.category("Svago", "")
	ts.rawCategorised(alice.user.ID, acc.ID, svago.ID, "", -2240)
	for _, key := range []string{"investments", "investment_fees"} {
		alice.wantProblem(http.MethodPost, "/categories/"+svago.ID+"/delete",
			map[string]any{"move_to": alice.systemCategory(key).ID}, http.StatusUnprocessableEntity, "category_not_assignable")
	}
	alice.must(http.MethodPost, "/categories/"+svago.ID+"/delete", map[string]any{"move_to": nil}, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE category_id IS NULL AND needs_review = 0`); n != 1 {
		t.Fatalf("uncategorised %d", n)
	}
}

func TestDeleteCategoryMovesSeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	abbonamenti := alice.category("Abbonamenti", "")
	tech := alice.category("Tech", "")
	if _, err := ts.store.DB().Exec(`INSERT INTO series (id, user_id, kind, account_id, amount, category_id, every_n, unit, anchor_date, start_date, created_on, created_at, updated_at)
		VALUES ('s1', $1, 'transaction', $2, -1199, $3, 1, 'month', '2026-01-05', '2026-01-05', '2026-01-01', 'x', 'x')`, alice.user.ID, acc.ID, abbonamenti.ID); err != nil {
		t.Fatal(err)
	}
	alice.must(http.MethodPost, "/categories/"+abbonamenti.ID+"/delete", map[string]any{"move_to": tech.ID}, http.StatusNoContent, nil)
	if n := ts.count(`SELECT COUNT(*) FROM series WHERE category_id = $1`, tech.ID); n != 1 {
		t.Fatal("series not moved")
	}
}

func TestCategoryNameTaken(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	alice.category("Spesa", "")
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "spesa"}, http.StatusConflict, "name_taken")
	alice.wantProblem(http.MethodPost, "/categories", map[string]any{"name": "investimenti"}, http.StatusConflict, "name_taken")
}

func TestCategoryCounts(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	spesa := alice.category("Spesa", "")
	ts.rawCategorised(alice.user.ID, acc.ID, spesa.ID, "", -6412)
	var list struct{ Items []store.Category }
	alice.must(http.MethodGet, "/categories", nil, http.StatusOK, &list)
	for _, c := range list.Items {
		if c.ID == spesa.ID && (c.TransactionCount != 1 || c.LastUsed == nil || c.LastUsed.String() != "2026-11-20") {
			t.Fatalf("%+v", c)
		}
	}
}

func TestMergeMerchants(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	from := alice.merchant("Pizzeria Il Forno")
	into := alice.merchant("Il Forno")
	ts.rawCategorised(alice.user.ID, acc.ID, alice.category("Ristoranti", "").ID, from.ID, -3850)
	alice.wantProblem(http.MethodPost, "/merchants/"+from.ID+"/merge", map[string]any{"into": from.ID}, http.StatusUnprocessableEntity, codeInvalid)
	var got store.Merchant
	alice.must(http.MethodPost, "/merchants/"+from.ID+"/merge", map[string]any{"into": into.ID}, http.StatusOK, &got)
	if got.TransactionCount != 1 {
		t.Fatalf("%+v", got)
	}
	alice.wantProblem(http.MethodPatch, "/merchants/"+from.ID, map[string]any{"name": "x"}, http.StatusNotFound, codeNotFound)
	alice.wantProblem(http.MethodPost, "/merchants", map[string]any{"name": "il forno"}, http.StatusConflict, "name_taken")
}

func TestMergeMerchantMovesSeries(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	from := alice.merchant("Palestra Centro")
	into := alice.merchant("Palestra")
	if _, err := ts.store.DB().Exec(`INSERT INTO series (id, user_id, kind, account_id, amount, merchant_id, every_n, unit, anchor_date, start_date, created_on, created_at, updated_at)
		VALUES ('s1', $1, 'transaction', $2, -4000, $3, 1, 'month', '2026-01-05', '2026-01-05', '2026-01-01', 'x', 'x')`, alice.user.ID, acc.ID, from.ID); err != nil {
		t.Fatal(err)
	}
	alice.must(http.MethodPost, "/merchants/"+from.ID+"/merge", map[string]any{"into": into.ID}, http.StatusOK, nil)
	if n := ts.count(`SELECT COUNT(*) FROM series WHERE merchant_id = $1`, into.ID); n != 1 {
		t.Fatal("series not moved")
	}
}

// DELETE /merchants/{id} takes the merchant off what used it and leaves the
// rest as it was. What had no description, and so was shown by the
// merchant's name, keeps that name as its description (issue #275).
func TestDeleteMerchant(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	cat := alice.category("Ristoranti", "")
	forno := alice.merchant("Pizzeria Il Forno")
	other := alice.merchant("Supermercato")
	unnamed := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -3000, "merchant_id": forno.ID, "category_id": cat.ID})
	named := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-21", "amount": -2000, "merchant_id": forno.ID, "description": "Cena"})
	kept := alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-22", "amount": -1000, "merchant_id": other.ID})
	var split store.Split
	alice.must(http.MethodPost, "/splits", map[string]any{"account_id": acc.ID, "date": "2026-11-23", "merchant_id": forno.ID,
		"parts": []map[string]any{{"amount": -500, "category_id": cat.ID}, {"amount": -700}}}, http.StatusCreated, &split)
	var series store.Series
	alice.must(http.MethodPost, "/recurring", map[string]any{"kind": "transaction", "account_id": acc.ID, "amount": -4000, "merchant_id": forno.ID,
		"every_n": 1, "unit": "month", "anchor_date": "2027-06-05", "start_date": "2027-06-05"}, http.StatusCreated, &series)

	alice.must(http.MethodDelete, "/merchants/"+forno.ID, nil, http.StatusNoContent, nil)

	for _, w := range []struct {
		id, description string
		amount          int64
		category        *string
		merchant        *string
	}{
		{unnamed.ID, "Pizzeria Il Forno", -3000, &cat.ID, nil},
		{named.ID, "Cena", -2000, nil, nil},
		{kept.ID, "", -1000, nil, &other.ID},
	} {
		var got store.Transaction
		alice.must(http.MethodGet, "/transactions/"+w.id, nil, http.StatusOK, &got)
		if got.Description != w.description || got.Amount != w.amount || !equalID(got.CategoryID, w.category) || !equalID(got.MerchantID, w.merchant) {
			t.Errorf("want %+v, got %+v", w, got)
		}
	}
	alice.must(http.MethodGet, "/splits/"+split.ID, nil, http.StatusOK, &split)
	if split.MerchantID != nil || split.Description != "Pizzeria Il Forno" || len(split.Parts) != 2 {
		t.Errorf("split: %+v", split)
	}
	if n := ts.count(`SELECT COUNT(*) FROM transactions WHERE split_id = $1 AND merchant_id IS NULL AND description = 'Pizzeria Il Forno'`, split.ID); n != 2 {
		t.Errorf("%d parts of the split follow it", n)
	}
	alice.must(http.MethodGet, "/recurring/"+series.ID, nil, http.StatusOK, &series)
	if series.MerchantID != nil || series.Description != "Pizzeria Il Forno" {
		t.Errorf("series: %+v", series)
	}
	alice.wantProblem(http.MethodDelete, "/merchants/"+forno.ID, nil, http.StatusNotFound, codeNotFound)
	// Its name is free again.
	alice.merchant("Pizzeria Il Forno")
}

func equalID(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

// GET /merchants lists the caller's merchants by name, with their use, and
// never another user's.
func TestListMerchantsIsPerUser(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	alice.merchant("Supermercato")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-28", "amount": -3850, "merchant": "Pizzeria Il Forno"})
	bob.merchant("Farmacia")

	var list struct{ Items []store.Merchant }
	alice.must(http.MethodGet, "/merchants", nil, http.StatusOK, &list)
	if len(list.Items) != 2 || list.Items[0].Name != "Pizzeria Il Forno" || list.Items[1].Name != "Supermercato" {
		t.Fatalf("alice: %+v", list.Items)
	}
	if forno := list.Items[0]; forno.TransactionCount != 1 || forno.LastUsed == nil || forno.LastUsed.String() != "2026-11-28" {
		t.Fatalf("use: %+v", forno)
	}
	if list.Items[1].TransactionCount != 0 || list.Items[1].LastUsed != nil {
		t.Fatalf("unused: %+v", list.Items[1])
	}
	bob.must(http.MethodGet, "/merchants", nil, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Name != "Farmacia" {
		t.Fatalf("bob: %+v", list.Items)
	}
}

func TestRenameMerchant(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	bob := ts.register("bob")
	forno := alice.merchant("Pizzeria Il Forno")
	alice.merchant("Supermercato")
	bob.merchant("Il Forno")
	alice.wantProblem(http.MethodPatch, "/merchants/"+forno.ID, map[string]any{"name": "SUPERMERCATO"}, http.StatusConflict, "name_taken")
	alice.wantProblem(http.MethodPatch, "/merchants/"+forno.ID, map[string]any{"name": " "}, http.StatusUnprocessableEntity, codeValidationFailed)
	var got store.Merchant
	// Bob's names are no concern of alice's.
	alice.must(http.MethodPatch, "/merchants/"+forno.ID, map[string]any{"name": "Il Forno"}, http.StatusOK, &got)
	if got.Name != "Il Forno" {
		t.Fatalf("%+v", got)
	}
}

// A merchant says the category of its latest movement that has one, so a
// new movement can start from it (issue #155). Split parts do not count.
func TestMerchantLastCategory(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.register("alice")
	acc := alice.account("Conto corrente", "cash", "current", 0)
	spesa := alice.category("Spesa", "")
	casa := alice.category("Casa", "")
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-10", "amount": -4000, "merchant": "Supermercato", "category_id": casa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-20", "amount": -6000, "merchant": "Supermercato", "category_id": spesa.ID})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-25", "amount": -1000, "merchant": "Supermercato"})
	alice.split(map[string]any{"account_id": acc.ID, "date": "2026-11-28", "merchant": "Supermercato",
		"parts": []map[string]any{{"category_id": casa.ID, "amount": -500}, {"category_id": casa.ID, "amount": -700}}})
	alice.transaction(map[string]any{"account_id": acc.ID, "date": "2026-11-26", "amount": -900, "merchant": "Edicola"})
	var list struct {
		Items []store.Merchant `json:"items"`
	}
	alice.must(http.MethodGet, "/merchants", nil, http.StatusOK, &list)
	got := map[string]*string{}
	for _, m := range list.Items {
		got[m.Name] = m.LastCategoryID
	}
	if got["Supermercato"] == nil || *got["Supermercato"] != spesa.ID || got["Edicola"] != nil {
		t.Fatalf("got %+v", list.Items)
	}
}
