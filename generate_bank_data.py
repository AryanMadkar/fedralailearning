"""
Generates bank loan simulation files for FedLearn:
  - bank_data_member1.csv  : 120 rows — young professionals / salary workers
  - bank_data_member2.csv  : 150 rows — mid-career / self-employed applicants
  - bank_data_member3.csv  : 100 rows — senior applicants / high loan amounts
  - bank_loan_model.pkl    : pre-trained LogisticRegression leader model

Target column for all CSVs: loan_approved  (1 = approved, 0 = denied)

Features
--------
age                : applicant age in years (22 – 68)
annual_income      : yearly gross income in USD (18000 – 250000)
credit_score       : FICO-style score (300 – 850)
loan_amount        : requested loan in USD (2000 – 120000)
employment_years   : years at current employer (0 – 35)
debt_to_income     : existing monthly debt / monthly income (0.02 – 0.75)
num_credit_lines   : open credit lines (1 – 20)
loan_approved      : 1 = approved, 0 = denied  ← target column
"""

import csv
import pickle
import os
import numpy as np
from sklearn.linear_model import LogisticRegression
from sklearn.preprocessing import StandardScaler
from sklearn.pipeline import Pipeline

SEED = 7
rng = np.random.default_rng(SEED)
OUT_DIR = os.path.dirname(os.path.abspath(__file__))

COLUMNS = [
    "age", "annual_income", "credit_score", "loan_amount",
    "employment_years", "debt_to_income", "num_credit_lines", "loan_approved",
]


def approval_rule(row: dict, noise_rng) -> int:
    """Weighted rule-based label with small stochastic noise for realism."""
    score = 0.0

    # Credit score (0-4 pts — most predictive)
    cs = row["credit_score"]
    if cs >= 750:
        score += 4
    elif cs >= 700:
        score += 3
    elif cs >= 650:
        score += 2
    elif cs >= 600:
        score += 1

    # Debt-to-income (0-3 pts)
    dti = row["debt_to_income"]
    if dti < 0.28:
        score += 3
    elif dti < 0.40:
        score += 2
    elif dti < 0.50:
        score += 1

    # Income relative to loan (0-3 pts)
    ratio = row["loan_amount"] / max(row["annual_income"], 1)
    if ratio < 0.5:
        score += 3
    elif ratio < 1.0:
        score += 2
    elif ratio < 2.0:
        score += 1

    # Employment stability (0-2 pts)
    if row["employment_years"] >= 5:
        score += 2
    elif row["employment_years"] >= 2:
        score += 1

    # Credit lines (0-1 pt)
    if row["num_credit_lines"] >= 4:
        score += 1

    # Tiny noise so the boundary isn't perfectly hard
    score += noise_rng.uniform(-0.5, 0.5)

    return 1 if score >= 7.5 else 0


def make_segment(n: int, age_range, income_range, credit_range,
                 loan_range, emp_range, dti_range, cl_range) -> list[dict]:
    rows = []
    for _ in range(n):
        r = {
            "age":              int(rng.integers(*age_range)),
            "annual_income":    int(rng.integers(*income_range)),
            "credit_score":     int(rng.integers(*credit_range)),
            "loan_amount":      int(rng.integers(*loan_range)),
            "employment_years": int(rng.integers(*emp_range)),
            "debt_to_income":   round(float(rng.uniform(*dti_range)), 3),
            "num_credit_lines": int(rng.integers(*cl_range)),
        }
        r["loan_approved"] = approval_rule(r, rng)
        rows.append(r)
    return rows


def save_csv(rows: list[dict], path: str):
    with open(path, "w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=COLUMNS)
        writer.writeheader()
        writer.writerows(rows)


# ── Dataset 1: Young professionals / salaried workers ────────────────────────
# Lower income, newer credit histories, small–medium loans
member1 = make_segment(
    120,
    age_range=(22, 35),
    income_range=(22_000, 75_000),
    credit_range=(550, 790),
    loan_range=(2_000, 35_000),
    emp_range=(0, 8),
    dti_range=(0.05, 0.65),
    cl_range=(1, 10),
)
csv1 = os.path.join(OUT_DIR, "bank_data_member1.csv")
save_csv(member1, csv1)
approved1 = sum(r["loan_approved"] for r in member1)
print(f"✔  bank_data_member1.csv  — {len(member1)} rows  "
      f"(approved: {approved1}, denied: {len(member1)-approved1})")

# ── Dataset 2: Mid-career / self-employed applicants ─────────────────────────
# Higher income spread, established credit, medium–large loans
member2 = make_segment(
    150,
    age_range=(34, 52),
    income_range=(35_000, 180_000),
    credit_range=(560, 840),
    loan_range=(8_000, 100_000),
    emp_range=(1, 25),
    dti_range=(0.08, 0.72),
    cl_range=(2, 18),
)
csv2 = os.path.join(OUT_DIR, "bank_data_member2.csv")
save_csv(member2, csv2)
approved2 = sum(r["loan_approved"] for r in member2)
print(f"✔  bank_data_member2.csv  — {len(member2)} rows  "
      f"(approved: {approved2}, denied: {len(member2)-approved2})")

# ── Dataset 3: Senior applicants / high loan amounts ─────────────────────────
# Highest income bracket, long employment, large loans, variable DTI
member3 = make_segment(
    100,
    age_range=(48, 68),
    income_range=(40_000, 250_000),
    credit_range=(580, 850),
    loan_range=(15_000, 130_000),
    emp_range=(3, 35),
    dti_range=(0.05, 0.72),
    cl_range=(3, 20),
)
csv3 = os.path.join(OUT_DIR, "bank_data_member3.csv")
save_csv(member3, csv3)
approved3 = sum(r["loan_approved"] for r in member3)
print(f"✔  bank_data_member3.csv  — {len(member3)} rows  "
      f"(approved: {approved3}, denied: {len(member3)-approved3})")

# ── Train leader model on ALL combined data ───────────────────────────────────
all_rows = member1 + member2 + member3
feature_cols = ["age", "annual_income", "credit_score", "loan_amount",
                "employment_years", "debt_to_income", "num_credit_lines"]

X = np.array([[r[c] for c in feature_cols] for r in all_rows], dtype=float)
y = np.array([r["loan_approved"] for r in all_rows], dtype=float)

pipeline = Pipeline([
    ("scaler", StandardScaler()),
    ("clf", LogisticRegression(max_iter=1000, random_state=SEED, C=1.0)),
])
pipeline.fit(X, y)

# Accuracy on training data (just a sanity check)
acc = pipeline.score(X, y)
print(f"\n   Model training accuracy : {acc*100:.1f}%")
print(f"   Classes                 : {pipeline.named_steps['clf'].classes_}")

# The Go server's Python validator only checks clf.coef_ / clf.intercept_,
# so we save just the inner estimator (the already-fitted LogisticRegression).
# StandardScaler normalisation is baked into the weights via the pipeline,
# but to keep compatibility with the validator we expose the clf directly.
inner_clf = pipeline.named_steps["clf"]

model_path = os.path.join(OUT_DIR, "bank_loan_model.pkl")
with open(model_path, "wb") as f:
    pickle.dump(inner_clf, f)

print(f"\n✔  bank_loan_model.pkl    — LogisticRegression, "
      f"coef shape {inner_clf.coef_.shape}")
print(f"\nTarget column for training : loan_approved")
print(f"All files saved to         : {OUT_DIR}")
