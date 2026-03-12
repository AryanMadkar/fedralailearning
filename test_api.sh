#!/usr/bin/env bash
set -e

BASE="http://localhost:6969/api/v1"
DIR="/home/igris/Desktop/drumstick"

echo "════════════════════════════════════════"
echo "  FedLearn API Integration Test"
echo "════════════════════════════════════════"

# ── 1. Register Alice (leader) ────────────────────────────────────────────────
echo ""
echo "▶  [1/8] Register Alice (leader)"
ALICE_REG=$(curl -s -w "\n%{http_code}" -X POST "$BASE/auth/register" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice Leader","email":"alice@example.com","password":"password123","role":"leader"}')
ALICE_HTTP=$(echo "$ALICE_REG" | tail -1)
ALICE_BODY=$(echo "$ALICE_REG" | head -1)
echo "   HTTP $ALICE_HTTP"
echo "$ALICE_BODY" | python3 -m json.tool 2>/dev/null || echo "$ALICE_BODY"

# ── 2. Register Bob (member) ──────────────────────────────────────────────────
echo ""
echo "▶  [2/8] Register Bob (member)"
BOB_REG=$(curl -s -w "\n%{http_code}" -X POST "$BASE/auth/register" \
  -H "Content-Type: application/json" \
  -d '{"name":"Bob Member","email":"bob@example.com","password":"password123","role":"member"}')
BOB_HTTP=$(echo "$BOB_REG" | tail -1)
BOB_BODY=$(echo "$BOB_REG" | head -1)
echo "   HTTP $BOB_HTTP"
echo "$BOB_BODY" | python3 -m json.tool 2>/dev/null || echo "$BOB_BODY"

# ── 3. Login as Alice ─────────────────────────────────────────────────────────
echo ""
echo "▶  [3/8] Login as Alice"
ALICE_LOGIN=$(curl -s -X POST "$BASE/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"password123"}')
ALICE_TOKEN=$(echo "$ALICE_LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
echo "   Token: ${ALICE_TOKEN:0:40}..."

# ── 4. Create team ────────────────────────────────────────────────────────────
echo ""
echo "▶  [4/8] Create team (Alice)"
TEAM=$(curl -s -w "\n%{http_code}" -X POST "$BASE/teams" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -d '{"name":"Team Alpha"}')
TEAM_HTTP=$(echo "$TEAM" | tail -1)
TEAM_BODY=$(echo "$TEAM" | head -1)
echo "   HTTP $TEAM_HTTP  (409 = team already existed, that is fine)"
echo "$TEAM_BODY" | python3 -m json.tool 2>/dev/null || echo "$TEAM_BODY"

# Re-login Alice so her token carries the team_id (whether team was just created or already existed)
ALICE_LOGIN2=$(curl -s -X POST "$BASE/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"password123"}')
ALICE_TOKEN=$(echo "$ALICE_LOGIN2" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
echo "   (re-logged in — token now includes team_id)"

# ── 5. Add Bob to team ────────────────────────────────────────────────────────
echo ""
echo "▶  [5/8] Add Bob to team"
ADD=$(curl -s -w "\n%{http_code}" -X POST "$BASE/teams/members" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -d '{"member_email":"bob@example.com"}')
ADD_HTTP=$(echo "$ADD" | tail -1)
ADD_BODY=$(echo "$ADD" | head -1)
echo "   HTTP $ADD_HTTP"
echo "$ADD_BODY" | python3 -m json.tool 2>/dev/null || echo "$ADD_BODY"

# ── 6. Upload model ───────────────────────────────────────────────────────────
echo ""
echo "▶  [6/8] Upload model (Alice)"
UPLOAD=$(curl -s -w "\n%{http_code}" -X POST "$BASE/models/upload" \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -F "name=Test LogisticRegression" \
  -F "file=@$DIR/test_model.pkl")
UPLOAD_HTTP=$(echo "$UPLOAD" | tail -1)
UPLOAD_BODY=$(echo "$UPLOAD" | head -1)
echo "   HTTP $UPLOAD_HTTP"
echo "$UPLOAD_BODY" | python3 -m json.tool 2>/dev/null || echo "$UPLOAD_BODY"

# ── 7. Set parameters ─────────────────────────────────────────────────────────
echo ""
echo "▶  [7/8] Set model parameters (Alice)"
PARAMS=$(curl -s -w "\n%{http_code}" -X PUT "$BASE/models/parameters" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $ALICE_TOKEN" \
  -d '{"parameters":{"C":1.0,"max_iter":200}}')
PARAMS_HTTP=$(echo "$PARAMS" | tail -1)
PARAMS_BODY=$(echo "$PARAMS" | head -1)
echo "   HTTP $PARAMS_HTTP"
echo "$PARAMS_BODY" | python3 -m json.tool 2>/dev/null || echo "$PARAMS_BODY"

# ── 8. Get current model ──────────────────────────────────────────────────────
echo ""
echo "▶  Get current model"
curl -s "$BASE/models/current" \
  -H "Authorization: Bearer $ALICE_TOKEN" | python3 -m json.tool 2>/dev/null

# ── 9. Login as Bob ───────────────────────────────────────────────────────────
echo ""
echo "▶  Login as Bob — re-login to get team_id stamped in token"
BOB_LOGIN=$(curl -s -X POST "$BASE/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"email":"bob@example.com","password":"password123"}')
BOB_TOKEN=$(echo "$BOB_LOGIN" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
echo "   Token: ${BOB_TOKEN:0:40}..."

# ── 10. Start training ────────────────────────────────────────────────────────
echo ""
echo "▶  [8/8] Start training run (Bob)"
TRAIN=$(curl -s -w "\n%{http_code}" -X POST "$BASE/training/start" \
  -H "Authorization: Bearer $BOB_TOKEN" \
  -F "target_column=label" \
  -F "file=@$DIR/test_data.csv")
TRAIN_HTTP=$(echo "$TRAIN" | tail -1)
TRAIN_BODY=$(echo "$TRAIN" | head -1)
echo "   HTTP $TRAIN_HTTP"
echo "$TRAIN_BODY" | python3 -m json.tool 2>/dev/null || echo "$TRAIN_BODY"

# ── 11. Training history ──────────────────────────────────────────────────────
echo ""
echo "▶  Training history (Bob)"
curl -s "$BASE/training/history" \
  -H "Authorization: Bearer $BOB_TOKEN" | python3 -m json.tool 2>/dev/null

echo ""
echo "════════════════════════════════════════"
echo "  All tests complete"
echo "════════════════════════════════════════"
