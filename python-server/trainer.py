"""
trainer.py
----------
Handles loading a sklearn model from base64 pickle, injecting global
federated weights, training on a member's CSV data, and returning the
new local weights + performance metrics.

Key design decisions:
  - Global weights are injected via direct attribute assignment (coef_, intercept_).
    This implements the "warm start" step of FedAvg on the client side.
  - For models that support partial_fit (SGD family), we call partial_fit to do
    one pass; for others, we call fit() (which is fine since we're overwriting
    weights from the global model anyway).
  - We deliberately do NOT save data on the server — only weights are kept.
    This is the core privacy principle of Federated Learning.
"""

import base64
import io
import pickle
from typing import Any, Dict, List, Optional, Tuple

import numpy as np
import pandas as pd
from sklearn.base import BaseEstimator, ClassifierMixin


# ─── Weight helpers ───────────────────────────────────────────────────────────

def extract_weights(model: BaseEstimator) -> Dict[str, Any]:
    """
    Pull coef_, intercept_, and classes_ from a fitted sklearn model.
    Returns a plain dict suitable for JSON serialisation.
    """
    weights: Dict[str, Any] = {}

    if hasattr(model, "coef_"):
        coef = np.array(model.coef_)
        # Always ensure 2-D for consistency (binary classifiers use shape (n_features,))
        if coef.ndim == 1:
            coef = coef.reshape(1, -1)
        weights["coef"] = coef.tolist()

    if hasattr(model, "intercept_"):
        weights["intercept"] = np.array(model.intercept_).tolist()

    if hasattr(model, "classes_"):
        weights["classes"] = np.array(model.classes_).tolist()

    return weights


def inject_weights(model: BaseEstimator, weights: Dict[str, Any]) -> BaseEstimator:
    """
    Push weights (from the global FedAvg model) back into the sklearn model
    before local training begins (warm start).
    """
    if "coef" in weights and hasattr(model, "coef_"):
        coef = np.array(weights["coef"])
        # Squeeze back to 1-D for binary classifiers that expect it
        if coef.shape[0] == 1 and not isinstance(model, type(None)):
            try:
                model.coef_ = coef  # try 2-D first
            except Exception:
                model.coef_ = coef.reshape(-1)
        else:
            model.coef_ = coef

    if "intercept" in weights and hasattr(model, "intercept_"):
        model.intercept_ = np.array(weights["intercept"])

    if "classes" in weights and hasattr(model, "classes_"):
        model.classes_ = np.array(weights["classes"])

    return model


# ─── Model loader ─────────────────────────────────────────────────────────────

def load_model(model_b64: str) -> BaseEstimator:
    """Decode base64 pickle and return the sklearn model object."""
    model_bytes = base64.b64decode(model_b64)
    return pickle.loads(model_bytes)


# ─── Apply hyperparameters ────────────────────────────────────────────────────

def apply_parameters(model: BaseEstimator, parameters: Dict[str, Any]) -> BaseEstimator:
    """
    Apply the leader-configured hyperparameters to the model instance.
    Only parameters that are valid for the model's set_params() are applied;
    invalid keys are silently skipped.
    """
    valid_params = model.get_params(deep=False)
    safe_params = {k: v for k, v in parameters.items() if k in valid_params}
    if safe_params:
        model.set_params(**safe_params)
    return model


# ─── Main training function ───────────────────────────────────────────────────

def train(
    model_b64: str,
    global_weights: Optional[Dict[str, Any]],
    csv_data: str,
    target_column: str,
    parameters: Dict[str, Any],
) -> Tuple[Dict[str, Any], Dict[str, Any], int]:
    """
    Full training pipeline for one member.

    Args:
        model_b64:       Base64-encoded pickle of the sklearn model.
        global_weights:  Current global weights from FedAvg (None on first round).
        csv_data:        Raw CSV string uploaded by the member.
        target_column:   Name of the label column in the CSV.
        parameters:      Hyperparameters set by the team leader.

    Returns:
        (local_weights, metrics, data_size)
        - local_weights: dict with coef, intercept, classes keys
        - metrics:       dict with score, data_size, model_type
        - data_size:     number of training samples
    """
    # 1. Load model
    model = load_model(model_b64)

    # 2. Apply leader hyperparameters
    model = apply_parameters(model, parameters)

    # 3. Parse CSV
    try:
        df = pd.read_csv(io.StringIO(csv_data))
    except Exception as e:
        raise ValueError(f"Failed to parse CSV: {e}")

    if target_column not in df.columns:
        raise ValueError(
            f"Target column '{target_column}' not found in CSV. "
            f"Available columns: {list(df.columns)}"
        )

    # Drop rows with missing values for simplicity
    df = df.dropna()
    if len(df) == 0:
        raise ValueError("CSV has no valid rows after dropping NaN values")

    X = df.drop(columns=[target_column]).values
    y = df[target_column].values
    data_size = len(df)

    # 4. Inject global weights (warm start) if available
    if global_weights:
        # For sklearn, we need to do a quick partial fit first to initialise
        # coef_ / intercept_ attributes, then overwrite with global weights.
        _prime_model(model, X, y)
        model = inject_weights(model, global_weights)

    # 5. Train
    if hasattr(model, "partial_fit"):
        # SGD-family: one online pass per round
        if isinstance(model, ClassifierMixin) and hasattr(model, "classes_"):
            # partial_fit for classifiers needs all classes on first call
            unique_classes = np.unique(y)
            model.partial_fit(X, y, classes=unique_classes)
        else:
            model.partial_fit(X, y)
    else:
        # Standard fit (warm_start=True is set by leader params if desired)
        model.fit(X, y)

    # 6. Compute metrics
    score = float(model.score(X, y))
    metrics = {
        "score": score,
        "data_size": data_size,
        "model_type": type(model).__name__,
    }

    # 7. Extract local weights
    local_weights = extract_weights(model)
    if not local_weights:
        raise ValueError("Model produced no extractable weights after training")

    return local_weights, metrics, data_size


def _prime_model(model: BaseEstimator, X: np.ndarray, y: np.ndarray) -> None:
    """
    Do a minimal fit/partial_fit to initialise internal sklearn attributes
    (coef_, intercept_, etc.) so we can then overwrite them with global weights.
    Uses only 1 sample to keep it fast.
    """
    try:
        if hasattr(model, "partial_fit"):
            if isinstance(model, ClassifierMixin):
                model.partial_fit(X[:1], y[:1], classes=np.unique(y))
            else:
                model.partial_fit(X[:1], y[:1])
        else:
            model.fit(X, y)
    except Exception:
        # If priming fails, fall through — inject_weights will try anyway
        pass