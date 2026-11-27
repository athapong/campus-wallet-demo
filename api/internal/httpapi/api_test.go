package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"campuswallet/api/internal/httpapi"
)

var created = regexp.MustCompile(`^\{"transaction_id":"([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})","balance":(-?[0-9]+)\}\n$`)

// post sends a money command that must succeed and returns its transaction
// id after checking the 201 body against wantBalance.
func post(tb testing.TB, srv *httptest.Server, path, user, body string, wantBalance int64) string {
	tb.Helper()
	got := do(tb, srv, http.MethodPost, path, user, newKey(), body)
	return wantCreated(tb, got, wantBalance)
}

func wantCreated(tb testing.TB, got response, wantBalance int64) string {
	tb.Helper()
	m := created.FindStringSubmatch(got.Body)
	if got.Status != http.StatusCreated || m == nil || m[2] != fmt.Sprint(wantBalance) {
		tb.Fatalf("got %d %q, want 201 with balance %d", got.Status, got.Body, wantBalance)
	}
	return m[1]
}

func TestAccounts(t *testing.T) {
	srv := newServer(t)
	want(t, do(t, srv, http.MethodGet, "/accounts", "", "", ""), http.StatusOK,
		`{"items":[`+
			`{"id":"stu-001","kind":"user","name":"Demo Student A"},`+
			`{"id":"stu-002","kind":"user","name":"Demo Student B"},`+
			`{"id":"stu-003","kind":"user","name":"Demo Student C"},`+
			`{"id":"mer-bookstore","kind":"merchant","name":"ร้านหนังสือ (demo)"},`+
			`{"id":"mer-canteen","kind":"merchant","name":"โรงอาหารกลาง (demo)"},`+
			`{"id":"bill-electric","kind":"biller","name":"ค่าไฟ (demo)"},`+
			`{"id":"bill-water","kind":"biller","name":"ค่าน้ำ (demo)"}`+
			`]}`+"\n")
}

func TestWalletMe(t *testing.T) {
	srv := newServer(t)
	want(t, do(t, srv, http.MethodGet, "/wallets/me", "stu-001", "", ""), http.StatusOK,
		`{"user_id":"stu-001","balance":0,"currency":"THB","name":"Demo Student A","kind":"user"}`+"\n")

	post(t, srv, "/topups", "stu-001", `{"amount":125000}`, 125000)
	post(t, srv, "/payments", "stu-001", `{"payee_id":"mer-canteen","amount":4500}`, 120500)

	want(t, do(t, srv, http.MethodGet, "/wallets/me", "stu-001", "", ""), http.StatusOK,
		`{"user_id":"stu-001","balance":120500,"currency":"THB","name":"Demo Student A","kind":"user"}`+"\n")
	want(t, do(t, srv, http.MethodGet, "/wallets/me", "mer-canteen", "", ""), http.StatusOK,
		`{"user_id":"mer-canteen","balance":4500,"currency":"THB","name":"โรงอาหารกลาง (demo)","kind":"merchant"}`+"\n")
	want(t, do(t, srv, http.MethodGet, "/wallets/me", "bill-water", "", ""), http.StatusOK,
		`{"user_id":"bill-water","balance":0,"currency":"THB","name":"ค่าน้ำ (demo)","kind":"biller"}`+"\n")
}

func TestReadsRequireAuth(t *testing.T) {
	srv := newServer(t)
	for _, path := range []string{"/wallets/me", "/transactions", "/transactions?limit=5"} {
		for _, user := range []string{"", "stu-999", "sys-topup", "STU-001"} {
			t.Run(path+" as "+user, func(t *testing.T) {
				wantError(t, do(t, srv, http.MethodGet, path, user, "", ""), http.StatusUnauthorized, "unauthenticated")
			})
		}
	}
}

func TestMoneyRoutesSucceed(t *testing.T) {
	srv := newServer(t)
	post(t, srv, "/topups", "stu-001", `{"amount":50000}`, 50000)
	post(t, srv, "/transfers", "stu-001", `{"to_user_id":"stu-002","amount":15000}`, 35000)
	post(t, srv, "/payments", "stu-001", `{"payee_id":"mer-canteen","amount":4500}`, 30500)
	post(t, srv, "/payments", "stu-001", `{"payee_id":"bill-electric","amount":500}`, 30000)
	post(t, srv, "/payments", "stu-002", `{"payee_id":"bill-water","amount":15000}`, 0)
	post(t, srv, "/payments", "mer-canteen", `{"payee_id":"mer-bookstore","amount":4500}`, 0)
	post(t, srv, "/transfers", "bill-electric", `{"to_user_id":"stu-003","amount":500}`, 0)

	for user, bal := range map[string]int64{
		"stu-001": 30000, "stu-002": 0, "stu-003": 500,
		"mer-canteen": 0, "mer-bookstore": 4500, "bill-water": 15000, "bill-electric": 0,
	} {
		got := do(t, srv, http.MethodGet, "/wallets/me", user, "", "")
		if !strings.Contains(got.Body, fmt.Sprintf(`"balance":%d,`, bal)) {
			t.Errorf("%s: %q, want balance %d", user, got.Body, bal)
		}
	}
}

func TestReplayIsByteIdentical(t *testing.T) {
	srv := newServer(t)
	post(t, srv, "/topups", "stu-001", `{"amount":50000}`, 50000)

	first := do(t, srv, http.MethodPost, "/payments", "stu-001", "pay-1", `{"payee_id":"mer-canteen","amount":4500}`)
	wantCreated(t, first, 45500)
	post(t, srv, "/topups", "stu-001", `{"amount":1000}`, 46500)

	for _, body := range []string{
		`{"payee_id":"mer-canteen","amount":4500}`,
		"{ \"amount\" : 4500,\n \"payee_id\" : \"mer-canteen\" }",
	} {
		want(t, do(t, srv, http.MethodPost, "/payments", "stu-001", "pay-1", body), first.Status, first.Body)
	}
	want(t, do(t, srv, http.MethodGet, "/wallets/me", "stu-001", "", ""), http.StatusOK,
		`{"user_id":"stu-001","balance":46500,"currency":"THB","name":"Demo Student A","kind":"user"}`+"\n")
	want(t, do(t, srv, http.MethodGet, "/wallets/me", "mer-canteen", "", ""), http.StatusOK,
		`{"user_id":"mer-canteen","balance":4500,"currency":"THB","name":"โรงอาหารกลาง (demo)","kind":"merchant"}`+"\n")

	topup := do(t, srv, http.MethodPost, "/topups", "stu-002", "top-1", `{"amount":700}`)
	wantCreated(t, topup, 700)
	want(t, do(t, srv, http.MethodPost, "/topups", "stu-002", "top-1", `{"amount":700}`), topup.Status, topup.Body)
}

func TestKeysScopedPerUser(t *testing.T) {
	srv := newServer(t)
	a := wantCreated(t, do(t, srv, http.MethodPost, "/topups", "stu-001", "shared", `{"amount":100}`), 100)
	b := wantCreated(t, do(t, srv, http.MethodPost, "/topups", "stu-002", "shared", `{"amount":100}`), 100)
	if a == b {
		t.Errorf("both users got transaction %s", a)
	}
}

// TestErrorTable has one case per row of the brief's error table, then the
// variants that reach each row, then the precedence between rows.
func TestErrorTable(t *testing.T) {
	srv := newServer(t)
	post(t, srv, "/topups", "stu-001", `{"amount":10000}`, 10000)
	wantCreated(t, do(t, srv, http.MethodPost, "/payments", "stu-001", "used", `{"payee_id":"mer-canteen","amount":100}`), 9900)

	const ok = `{"payee_id":"mer-canteen","amount":100}`
	big := `{"amount":100` + strings.Repeat(" ", 4096) + `}`
	cases := []struct {
		name, path, user, key, body string
		status                      int
		code                        string
	}{
		{"row invalid_request: malformed body", "/payments", "stu-001", "k", `{"payee_id":`, 400, "invalid_request"},
		{"row invalid_amount: zero", "/payments", "stu-001", "k", `{"payee_id":"mer-canteen","amount":0}`, 400, "invalid_amount"},
		{"row missing_idempotency_key", "/payments", "stu-001", "", ok, 400, "missing_idempotency_key"},
		{"row unauthenticated: no X-User-ID", "/payments", "", "k", ok, 401, "unauthenticated"},
		{"row not_found: unknown payee", "/payments", "stu-001", "k", `{"payee_id":"mer-nope","amount":100}`, 404, "not_found"},
		{"row idempotency_conflict", "/payments", "stu-001", "used", `{"payee_id":"mer-canteen","amount":200}`, 409, "idempotency_conflict"},
		{"row insufficient_funds", "/payments", "stu-001", "k", `{"payee_id":"mer-canteen","amount":9901}`, 422, "insufficient_funds"},
		{"row self_transfer", "/transfers", "stu-001", "k", `{"to_user_id":"stu-001","amount":100}`, 422, "self_transfer"},

		{"empty body", "/topups", "stu-001", "k", ``, 400, "invalid_request"},
		{"null body", "/topups", "stu-001", "k", `null`, 400, "invalid_request"},
		{"array body", "/topups", "stu-001", "k", `[{"amount":100}]`, 400, "invalid_request"},
		{"unknown field", "/topups", "stu-001", "k", `{"amount":100,"note":"x"}`, 400, "invalid_request"},
		{"payee field on a top-up", "/topups", "stu-001", "k", `{"amount":100,"payee_id":"mer-canteen"}`, 400, "invalid_request"},
		{"two JSON values", "/topups", "stu-001", "k", `{"amount":100}{"amount":100}`, 400, "invalid_request"},
		{"trailing garbage", "/topups", "stu-001", "k", `{"amount":100} x`, 400, "invalid_request"},
		{"body over 4 KiB", "/topups", "stu-001", "k", big, 400, "invalid_request"},
		{"recipient is a number", "/transfers", "stu-001", "k", `{"to_user_id":2,"amount":100}`, 400, "invalid_request"},
		{"transfer without recipient", "/transfers", "stu-001", "k", `{"amount":100}`, 400, "invalid_request"},
		{"payment without payee", "/payments", "stu-001", "k", `{"amount":100}`, 400, "invalid_request"},
		{"key over 255 characters", "/topups", "stu-001", strings.Repeat("k", 256), `{"amount":100}`, 400, "invalid_request"},

		{"quoted amount", "/topups", "stu-001", "k", `{"amount":"100"}`, 400, "invalid_amount"},
		{"negative amount", "/topups", "stu-001", "k", `{"amount":-1}`, 400, "invalid_amount"},
		{"fractional amount", "/topups", "stu-001", "k", `{"amount":1.5}`, 400, "invalid_amount"},
		{"exponent amount", "/topups", "stu-001", "k", `{"amount":1e3}`, 400, "invalid_amount"},
		{"null amount", "/topups", "stu-001", "k", `{"amount":null}`, 400, "invalid_amount"},
		{"missing amount", "/topups", "stu-001", "k", `{}`, 400, "invalid_amount"},
		{"amount over the cap", "/topups", "stu-001", "k", `{"amount":100000001}`, 400, "invalid_amount"},
		{"amount over int64", "/topups", "stu-001", "k", `{"amount":99999999999999999999}`, 400, "invalid_amount"},

		{"unknown user", "/topups", "stu-999", "k", `{"amount":100}`, 401, "unauthenticated"},
		{"system account as user", "/topups", "sys-topup", "k", `{"amount":100}`, 401, "unauthenticated"},
		{"unknown user on transfer", "/transfers", "nobody", "k", `{"to_user_id":"stu-002","amount":100}`, 401, "unauthenticated"},

		{"transfer to a merchant", "/transfers", "stu-001", "k", `{"to_user_id":"mer-canteen","amount":100}`, 404, "not_found"},
		{"transfer to unknown user", "/transfers", "stu-001", "k", `{"to_user_id":"stu-999","amount":100}`, 404, "not_found"},
		{"transfer to the system account", "/transfers", "stu-001", "k", `{"to_user_id":"sys-topup","amount":100}`, 404, "not_found"},
		{"payment to a user", "/payments", "stu-001", "k", `{"payee_id":"stu-002","amount":100}`, 404, "not_found"},
		{"payment to the system account", "/payments", "stu-001", "k", `{"payee_id":"sys-topup","amount":100}`, 404, "not_found"},

		{"same key on another route", "/topups", "stu-001", "used", `{"amount":100}`, 409, "idempotency_conflict"},
		{"overdraw from an empty wallet", "/transfers", "stu-003", "k", `{"to_user_id":"stu-002","amount":1}`, 422, "insufficient_funds"},

		{"401 before 400: no user, no key, bad body", "/payments", "", "", `{`, 401, "unauthenticated"},
		{"401 before 400: unknown user, bad amount", "/payments", "stu-999", "k", `{"payee_id":"mer-canteen","amount":0}`, 401, "unauthenticated"},
		{"missing key before bad body", "/payments", "stu-001", "", `{`, 400, "missing_idempotency_key"},
		{"bad body before bad amount", "/payments", "stu-001", "k", `{"payee_id":"mer-canteen","amount":0,"x":1}`, 400, "invalid_request"},
		{"bad amount before self transfer", "/transfers", "stu-001", "k", `{"to_user_id":"stu-001","amount":0}`, 400, "invalid_amount"},
		{"self transfer before insufficient funds", "/transfers", "stu-003", "k", `{"to_user_id":"stu-003","amount":100}`, 422, "self_transfer"},
		{"conflict before not_found", "/payments", "stu-001", "used", `{"payee_id":"mer-nope","amount":100}`, 409, "idempotency_conflict"},
		{"not_found before insufficient funds", "/payments", "stu-003", "k", `{"payee_id":"mer-nope","amount":100}`, 404, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, do(t, srv, http.MethodPost, tc.path, tc.user, tc.key, tc.body), tc.status, tc.code)
		})
	}

	want(t, do(t, srv, http.MethodGet, "/wallets/me", "stu-001", "", ""), http.StatusOK,
		`{"user_id":"stu-001","balance":9900,"currency":"THB","name":"Demo Student A","kind":"user"}`+"\n")
	if n := len(items(t, do(t, srv, http.MethodGet, "/transactions?limit=100", "stu-001", "", ""))); n != 2 {
		t.Errorf("stu-001 has %d transactions after the error cases, want 2", n)
	}
}

type txItem struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	Amount       int64  `json:"amount"`
	Counterparty *struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"counterparty"`
	CreatedAt string `json:"created_at"`
}

func items(tb testing.TB, got response) []txItem {
	tb.Helper()
	if got.Status != http.StatusOK {
		tb.Fatalf("got %d %q, want 200", got.Status, got.Body)
	}
	var page struct {
		Items []txItem `json:"items"`
	}
	dec := json.NewDecoder(strings.NewReader(got.Body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&page); err != nil {
		tb.Fatalf("decode %q: %v", got.Body, err)
	}
	if page.Items == nil {
		tb.Fatalf("items is not a JSON array: %q", got.Body)
	}
	return page.Items
}

var rfc3339UTC = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// createdAt checks the item's timestamp format and recency and returns it.
func createdAt(tb testing.TB, it txItem) string {
	tb.Helper()
	if !rfc3339UTC.MatchString(it.CreatedAt) {
		tb.Fatalf("created_at %q is not RFC 3339 UTC", it.CreatedAt)
	}
	ts, err := time.Parse(time.RFC3339, it.CreatedAt)
	if err != nil {
		tb.Fatal(err)
	}
	if d := time.Since(ts); d < -time.Minute || d > time.Minute {
		tb.Errorf("created_at %s is %s from now", it.CreatedAt, d)
	}
	return it.CreatedAt
}

func TestTransactions(t *testing.T) {
	srv := newServer(t)
	want(t, do(t, srv, http.MethodGet, "/transactions", "stu-001", "", ""), http.StatusOK, `{"items":[]}`+"\n")

	top := post(t, srv, "/topups", "stu-001", `{"amount":50000}`, 50000)
	xfer := post(t, srv, "/transfers", "stu-001", `{"to_user_id":"stu-002","amount":15000}`, 35000)
	pay := post(t, srv, "/payments", "stu-001", `{"payee_id":"bill-water","amount":4500}`, 30500)

	got := do(t, srv, http.MethodGet, "/transactions", "stu-001", "", "")
	it := items(t, got)
	if len(it) != 3 {
		t.Fatalf("got %d items, want 3: %q", len(it), got.Body)
	}
	want(t, got, http.StatusOK, `{"items":[`+
		`{"id":"`+pay+`","type":"payment","amount":-4500,"counterparty":{"id":"bill-water","kind":"biller","name":"ค่าน้ำ (demo)"},"created_at":"`+createdAt(t, it[0])+`"},`+
		`{"id":"`+xfer+`","type":"transfer_out","amount":-15000,"counterparty":{"id":"stu-002","kind":"user","name":"Demo Student B"},"created_at":"`+createdAt(t, it[1])+`"},`+
		`{"id":"`+top+`","type":"topup","amount":50000,"counterparty":null,"created_at":"`+createdAt(t, it[2])+`"}`+
		`]}`+"\n")

	got = do(t, srv, http.MethodGet, "/transactions", "stu-002", "", "")
	it = items(t, got)
	if len(it) != 1 {
		t.Fatalf("got %d items, want 1: %q", len(it), got.Body)
	}
	want(t, got, http.StatusOK, `{"items":[`+
		`{"id":"`+xfer+`","type":"transfer_in","amount":15000,"counterparty":{"id":"stu-001","kind":"user","name":"Demo Student A"},"created_at":"`+createdAt(t, it[0])+`"}`+
		`]}`+"\n")

	got = do(t, srv, http.MethodGet, "/transactions", "bill-water", "", "")
	it = items(t, got)
	if len(it) != 1 {
		t.Fatalf("got %d items, want 1: %q", len(it), got.Body)
	}
	want(t, got, http.StatusOK, `{"items":[`+
		`{"id":"`+pay+`","type":"payment","amount":4500,"counterparty":{"id":"stu-001","kind":"user","name":"Demo Student A"},"created_at":"`+createdAt(t, it[0])+`"}`+
		`]}`+"\n")
}

func TestTransactionsLimit(t *testing.T) {
	srv := newServer(t)
	for i := 1; i <= 25; i++ {
		post(t, srv, "/topups", "stu-001", fmt.Sprintf(`{"amount":%d}`, i), int64(i*(i+1)/2))
	}

	for _, tc := range []struct {
		query      string
		wantLen    int
		wantNewest int64
	}{
		{"", 20, 25},
		{"?limit=1", 1, 25},
		{"?limit=20", 20, 25},
		{"?limit=100", 25, 25},
		{"?limit=007", 7, 25},
	} {
		t.Run("ok"+tc.query, func(t *testing.T) {
			it := items(t, do(t, srv, http.MethodGet, "/transactions"+tc.query, "stu-001", "", ""))
			if len(it) != tc.wantLen {
				t.Fatalf("got %d items, want %d", len(it), tc.wantLen)
			}
			if it[0].Amount != tc.wantNewest || it[len(it)-1].Amount != tc.wantNewest-int64(tc.wantLen)+1 {
				t.Errorf("amounts run %d..%d, want %d..%d (newest first)",
					it[0].Amount, it[len(it)-1].Amount, tc.wantNewest, tc.wantNewest-int64(tc.wantLen)+1)
			}
		})
	}

	for _, q := range []string{"0", "101", "abc", "-1", "", "1.5", "+5", " 5", "99999999999999999999"} {
		t.Run("bad limit "+q, func(t *testing.T) {
			wantError(t, do(t, srv, http.MethodGet, "/transactions?limit="+urlQuery(q), "stu-001", "", ""),
				http.StatusBadRequest, "invalid_request")
		})
	}
	t.Run("401 before a bad limit", func(t *testing.T) {
		wantError(t, do(t, srv, http.MethodGet, "/transactions?limit=0", "", "", ""), http.StatusUnauthorized, "unauthenticated")
	})
}

func urlQuery(s string) string {
	return strings.NewReplacer("+", "%2B", " ", "%20").Replace(s)
}

func TestInternalErrorIsOpaque(t *testing.T) {
	pool := newPool(t)
	srv := httptest.NewServer(httpapi.New(pool))
	t.Cleanup(srv.Close)
	pool.Close()

	wantError(t, do(t, srv, http.MethodGet, "/accounts", "", "", ""), http.StatusInternalServerError, "internal")
	wantError(t, do(t, srv, http.MethodGet, "/wallets/me", "stu-001", "", ""), http.StatusInternalServerError, "internal")
	wantError(t, do(t, srv, http.MethodPost, "/topups", "stu-001", "k", `{"amount":100}`), http.StatusInternalServerError, "internal")
}
