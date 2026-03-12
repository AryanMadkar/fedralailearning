"""
aggregator.py
-------------
Implements Federated Averaging (FedAvg) for sklearn linear models.

FedAvg formula (McMahan et al., 2017):
    w_global = Σ (n_k / n_total) * w_k

Where:
    w_k      = weights from member k's latest training run
    n_k      = number of training samples member k used
    n_total  = total samples across all members

This weighted average ensures that members who trained on more data
have proportionally more influence on the global model — which is
the correct behaviour for heterogeneous data distributions.

For classifiers, the 'classes' array is taken from the first member
(they must all be training on the same task, so classes are identical).
"""

from typing import Any, Dict, List

import numpy as np


def federated_avg(
    weights_list: List[Dict[str, Any]],
    data_sizes: List[int],
) -> Dict[str, Any]:
    """
    Compute the FedAvg weighted average of model weights.

    Args:
        weights_list: List of weight dicts, one per member.
                      Each dict has keys: coef, intercept, (classes)
        data_sizes:   List of training sample counts, aligned with weights_list.

    Returns:
        A single weight dict representing the new global model.

    Raises:
        ValueError: If inputs are empty, misaligned, or contain incompatible shapes.
    """
    if not weights_list:
        raise ValueError("weights_list is empty — nothing to aggregate")

    if len(weights_list) != len(data_sizes):
        raise ValueError(
            f"weights_list length ({len(weights_list)}) != "
            f"data_sizes length ({len(data_sizes)})"
        )

    # Guard against zero data sizes
    data_sizes = [max(s, 1) for s in data_sizes]
    total = sum(data_sizes)
    fractions = [s / total for s in data_sizes]

    global_weights: Dict[str, Any] = {}

    # ── Average coef ──────────────────────────────────────────────────────────
    if "coef" in weights_list[0]:
        try:
            coef_arrays = [np.array(w["coef"]) for w in weights_list]
            _assert_same_shape(coef_arrays, "coef")
            global_coef = sum(f * c for f, c in zip(fractions, coef_arrays))
            global_weights["coef"] = global_coef.tolist()
        except Exception as e:
            raise ValueError(f"Failed to aggregate coef: {e}")

    # ── Average intercept ─────────────────────────────────────────────────────
    if "intercept" in weights_list[0]:
        try:
            int_arrays = [np.array(w["intercept"]) for w in weights_list]
            _assert_same_shape(int_arrays, "intercept")
            global_intercept = sum(f * a for f, a in zip(fractions, int_arrays))
            global_weights["intercept"] = global_intercept.tolist()
        except Exception as e:
            raise ValueError(f"Failed to aggregate intercept: {e}")

    # ── Classes (categorical, not averaged — just propagate from first member) ─
    if "classes" in weights_list[0]:
        global_weights["classes"] = weights_list[0]["classes"]

    return global_weights


def _assert_same_shape(arrays: List[np.ndarray], name: str) -> None:
    """Ensure all arrays in the list have the same shape."""
    shapes = [a.shape for a in arrays]
    if len(set(shapes)) > 1:
        raise ValueError(
            f"Members have incompatible '{name}' shapes: {shapes}. "
            "All members must be training on data with the same number of features "
            "and the same number of output classes."
        )