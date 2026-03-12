"""
Generates two test files for the FedLearn API:
  - test_model.pkl  : a trained sklearn LogisticRegression model
  - test_data.csv   : a small CSV dataset with a 'label' target column
"""

import pickle
import csv
import random

from sklearn.linear_model import LogisticRegression
from sklearn.datasets import make_classification
import numpy as np

# ── 1. Generate test_data.csv ─────────────────────────────────────────────────
random.seed(42)
np.random.seed(42)

X, y = make_classification(
    n_samples=100,
    n_features=4,
    n_informative=3,
    n_redundant=1,
    random_state=42,
)

with open("test_data.csv", "w", newline="") as f:
    writer = csv.writer(f)
    writer.writerow(["feature1", "feature2", "feature3", "feature4", "label"])
    for features, label in zip(X, y):
        writer.writerow([round(v, 6) for v in features] + [int(label)])

print("✔  test_data.csv created (100 rows, target column = 'label')")

# ── 2. Generate test_model.pkl ────────────────────────────────────────────────
model = LogisticRegression(max_iter=200, random_state=42)
model.fit(X, y)

with open("test_model.pkl", "wb") as f:
    pickle.dump(model, f)

print("✔  test_model.pkl created (LogisticRegression, fitted on synthetic data)")
print()
print("Files are in:", __import__('os').getcwd())
