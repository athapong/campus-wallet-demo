#!/usr/bin/env bash
# Live check of the money API contract in docs/brief.md: a top-up, a
# transfer and a payment, a replay, every error a client can trigger, then
# balances and history.
#
# Balances are checked as deltas from the values read at the start, so the
# script also passes on a stack that already holds data (a redeploy). On a
# fresh stack the deltas are the absolute balances: stu-001 30500, stu-002
# 15000, mer-canteen 4500. Every run uses new random idempotency keys.
set -euo pipefail

API_URL=${API_URL:-http://localhost:8080}

run_id=$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')
out=$(mktemp)
trap 'rm -f "$out"' EXIT

status='' body=''

# req METHOD PATH USER KEY [JSON]: an empty USER or KEY omits that header.
req() {
  local method=$1 path=$2 user=$3 key=$4 data=${5-}
  local args=(-sS --max-time 10 -o "$out" -w '%{http_code}' -X "$method")
  [[ -n $user ]] && args+=(-H "X-User-ID: $user")
  [[ -n $key ]] && args+=(-H "Idempotency-Key: $key")
  [[ -n $data ]] && args+=(-H 'Content-Type: application/json' --data-binary "$data")
  if ! status=$(curl "${args[@]}" "$API_URL$path"); then
    echo "FAIL $method $path: request failed" >&2
    exit 1
  fi
  body=$(<"$out")
}

fail() {
  echo "FAIL $1" >&2
  echo "     got $status $body" >&2
  exit 1
}

# expect NAME STATUS [ERROR_CODE]
expect() {
  local name=$1 want_status=$2 want_code=${3-}
  [[ $status == "$want_status" ]] || fail "$name: want status $want_status"
  if [[ -n $want_code ]]; then
    [[ $body == "{\"error\":\"$want_code\"}" ]] || fail "$name: want error $want_code"
  fi
  echo "ok   $name"
}

balance() {
  req GET /wallets/me "$1" ''
  [[ $status == 200 ]] || fail "GET /wallets/me as $1"
  jq -er '.balance' <<<"$body"
}

# created NAME WANT_BALANCE: checks a 201 body and prints its transaction id.
created() {
  local name=$1 want_balance=$2
  expect "$name" 201 >&2
  [[ $(jq -r '.balance' <<<"$body") == "$want_balance" ]] || fail "$name: want balance $want_balance"
  jq -er '.transaction_id' <<<"$body"
}

# history_item USER TX_ID WANT: WANT is [type, amount, counterparty id or null].
history_item() {
  local user=$1 id=$2 want=$3 got
  req GET '/transactions?limit=100' "$user" ''
  [[ $status == 200 ]] || fail "GET /transactions as $user"
  got=$(jq -c --arg id "$id" '[.items[] | select(.id == $id) | [.type, .amount, (.counterparty.id // null)]]' <<<"$body")
  [[ $got == "[$want]" ]] || { status=200 body=$got; fail "history of $user for $id: want $want"; }
  echo "ok   history of $user shows $want"
}

req GET /accounts '' ''
[[ $status == 200 && $(jq '.items | length' <<<"$body") == 7 ]] || fail "GET /accounts lists 7 accounts"
echo "ok   accounts directory"

start_a=$(balance stu-001)
start_b=$(balance stu-002)
start_m=$(balance mer-canteen)

req POST /topups stu-001 "smoke-$run_id-topup" '{"amount":50000}'
topup_id=$(created "top-up 50000" $((start_a + 50000)))

req POST /transfers stu-001 "smoke-$run_id-transfer" '{"to_user_id":"stu-002","amount":15000}'
transfer_id=$(created "transfer 15000 to stu-002" $((start_a + 35000)))

pay='{"payee_id":"mer-canteen","amount":4500}'
req POST /payments stu-001 "smoke-$run_id-pay" "$pay"
payment_id=$(created "payment 4500 to mer-canteen" $((start_a + 30500)))
first_status=$status first_body=$body

req POST /payments stu-001 "smoke-$run_id-pay" "$pay"
[[ $status == "$first_status" && $body == "$first_body" ]] || fail "replay: want $first_status $first_body"
echo "ok   replay returns the same status and body"

req POST /payments stu-001 "smoke-$run_id-pay" '{"payee_id":"mer-canteen","amount":4600}'
expect "same key, other amount" 409 idempotency_conflict

# A wallet holding the per-command cap (100000000 satang) or more cannot be
# overdrawn in one command, so overdraw the first one still under it.
overdrawn=''
for id in stu-001 stu-003 mer-bookstore bill-electric; do
  bal=$(balance "$id")
  if ((bal < 100000000)); then
    req POST /payments "$id" "smoke-$run_id-overdraw" "{\"payee_id\":\"mer-canteen\",\"amount\":$((bal + 1))}"
    expect "overdraw by $id" 422 insufficient_funds
    overdrawn=$id
    break
  fi
done
[[ -n $overdrawn ]] || fail "overdraw: every candidate holds the per-command cap or more"

req POST /transfers stu-001 "smoke-$run_id-self" '{"to_user_id":"stu-001","amount":100}'
expect "self transfer" 422 self_transfer

req POST /payments stu-001 "smoke-$run_id-unknown" '{"payee_id":"mer-unknown","amount":100}'
expect "unknown payee" 404 not_found

req POST /payments stu-001 '' "$pay"
expect "missing idempotency key" 400 missing_idempotency_key

req POST /payments '' "smoke-$run_id-anon" "$pay"
expect "missing user" 401 unauthenticated

[[ $(balance stu-001) == $((start_a + 30500)) ]] || fail "stu-001 balance: want $((start_a + 30500))"
echo "ok   stu-001 balance $((start_a + 30500)) (+30500)"
[[ $(balance stu-002) == $((start_b + 15000)) ]] || fail "stu-002 balance: want $((start_b + 15000))"
echo "ok   stu-002 balance $((start_b + 15000)) (+15000)"
[[ $(balance mer-canteen) == $((start_m + 4500)) ]] || fail "mer-canteen balance: want $((start_m + 4500))"
echo "ok   mer-canteen balance $((start_m + 4500)) (+4500)"

history_item stu-001 "$topup_id" '["topup",50000,null]'
history_item stu-001 "$transfer_id" '["transfer_out",-15000,"stu-002"]'
history_item stu-001 "$payment_id" '["payment",-4500,"mer-canteen"]'
history_item stu-002 "$transfer_id" '["transfer_in",15000,"stu-001"]'
history_item mer-canteen "$payment_id" '["payment",4500,"stu-001"]'
