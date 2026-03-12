import base64
import pickle
from typing import Tuple


# Models that expose coef_ + intercept_ after fitting AND can be warm-started
FEDAVG_SUPPORTED_PREFIXES = (
    "LogisticRegression",
    "LinearRegression",
    "Ridge",
    "Lasso",
    "ElasticNet",
    "SGDClassifier",
    "SGDRegressor",
    "PassiveAggressive",
    "Perceptron",
    "RidgeClassifier",
    "BayesianRidge",
    "ARDRegression",
    "HuberRegressor",
)

def validate_model(model_b64:str) -> Tuple[bool,bool,str,str]:
    try:
        model_bytes = base64.b64decode(model_b64)    
    except Exception as e:
        return False, False, f"Base64 decoding error: {str(e)}", ""
    
    try:
        model = pickle.loads(model_bytes)
    except Exception as e:
        return False, False, f"Pickle loading error: {str(e)}", ""
    
    try:
        from sklearn.base import BaseEstimator
        if not isinstance(model, BaseEstimator):
            return False, False, type(model).__name__, (
                "Object is not a sklearn estimator. "
                "Only scikit-learn models are supported."
            )
    except ImportError:
        return False, False, "", "scikit-learn is not installed on the server"
    
    model_type = type(model).__name__
    is_supported = any(model_type.startswith(prefix) for prefix in FEDAVG_SUPPORTED_PREFIXES)
    if not is_supported:
        return False, False, model_type, (
            f"Model type '{model_type}' is not supported for federated averaging. "
            "Supported types include: " + ", ".join(FEDAVG_SUPPORTED_PREFIXES)
        )
    return True, True ,model_type, "Model is valid and supported for federated averaging."
 