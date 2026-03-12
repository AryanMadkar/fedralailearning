"""
main.py  —  Python ML Server
-----------------------------
A lightweight FastAPI service that handles the machine-learning
side of the federated learning system.

Endpoints:
  POST /health          — health check
  POST /validate-model  — validate an uploaded sklearn model pickle
  POST /train           — train on a member's data, return local weights
  POST /aggregate       — run FedAvg across a list of member weights

This server is called internally by the Go main server only.
It does NOT authenticate requests (that is handled by Go).
In production you would add an internal API key or mTLS.
"""

import logging
import traceback
from typing import Any, Dict, List, Optional

from fastapi import FastAPI, HTTPException
from fastapi.responses import JSONResponse
from pydantic import BaseModel

from aggregator import federated_avg
from trainer import train
from validator import validate_model

# ─── Logging ──────────────────────────────────────────────────────────────────

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s  %(levelname)-8s  %(message)s",
)
log = logging.getLogger("fl-python-server")

# ─── App ──────────────────────────────────────────────────────────────────────

app = FastAPI(
    title="FedLearn ML Server",
    description="Internal ML service for federated learning with sklearn",
    version="1.0.0",
)


# ─── Pydantic schemas ─────────────────────────────────────────────────────────

class ModelWeights(BaseModel):
    coef: List[List[float]]
    intercept: List[float]
    classes: Optional[List[float]] = None


class ValidateModelRequest(BaseModel):
    model_b64: str


class ValidateModelResponse(BaseModel):
    valid: bool
    model_type: str
    supported: bool
    message: str


class TrainRequest(BaseModel):
    model_b64: str
    global_weights: Optional[ModelWeights] = None
    csv_data: str
    target_column: str
    parameters: Dict[str, Any] = {}


class TrainResponse(BaseModel):
    weights: ModelWeights
    metrics: Dict[str, Any]
    data_size: int


class AggregateRequest(BaseModel):
    weights_list: List[ModelWeights]
    data_sizes: List[int]


class AggregateResponse(BaseModel):
    global_weights: ModelWeights


# ─── Endpoints ────────────────────────────────────────────────────────────────

@app.get("/health")
def health():
    return {"status": "ok", "service": "fedlearn-python-server"}


@app.post("/validate-model", response_model=ValidateModelResponse)
def validate_model_endpoint(req: ValidateModelRequest):
    """
    Validates a base64-encoded sklearn model pickle.
    Checks:
      1. It can be unpickled.
      2. It is a sklearn BaseEstimator.
      3. It supports FedAvg (has coef_ and intercept_ attributes).
    """
    log.info("Validating model upload")
    try:
        is_valid, is_supported, model_type, message = validate_model(req.model_b64)
        log.info(f"Validation result: valid={is_valid}, supported={is_supported}, type={model_type}")
        return ValidateModelResponse(
            valid=is_valid,
            model_type=model_type,
            supported=is_supported,
            message=message,
        )
    except Exception as e:
        log.error(f"Unexpected error during validation: {e}")
        raise HTTPException(status_code=500, detail=str(e))


@app.post("/train", response_model=TrainResponse)
def train_endpoint(req: TrainRequest):
    """
    Trains a sklearn model on a member's CSV data using the global weights
    as a warm-start initialisation (Federated Learning local training step).

    Returns the updated local weights and training metrics.
    The raw CSV data is NOT stored — only the weights are returned.
    """
    log.info(f"Starting training | target_column={req.target_column} | params={req.parameters}")

    global_weights_dict = None
    if req.global_weights is not None:
        global_weights_dict = req.global_weights.model_dump(exclude_none=True)

    try:
        local_weights, metrics, data_size = train(
            model_b64=req.model_b64,
            global_weights=global_weights_dict,
            csv_data=req.csv_data,
            target_column=req.target_column,
            parameters=req.parameters,
        )
    except ValueError as e:
        log.warning(f"Training validation error: {e}")
        raise HTTPException(status_code=400, detail=str(e))
    except Exception as e:
        log.error(f"Training error:\n{traceback.format_exc()}")
        raise HTTPException(status_code=500, detail=f"Training failed: {e}")

    log.info(f"Training complete | score={metrics.get('score'):.4f} | data_size={data_size}")

    # Ensure coef is always 2-D list for the Pydantic model
    coef = local_weights.get("coef", [[]])
    if coef and not isinstance(coef[0], list):
        coef = [coef]

    weights_out = ModelWeights(
        coef=coef,
        intercept=local_weights.get("intercept", [0.0]),
        classes=local_weights.get("classes"),
    )

    return TrainResponse(weights=weights_out, metrics=metrics, data_size=data_size)


@app.post("/aggregate", response_model=AggregateResponse)
def aggregate_endpoint(req: AggregateRequest):
    """
    Runs FedAvg across a list of member weights.
    Each member's weights are weighted proportionally to their data_size.

    Returns the new global weights.
    """
    log.info(f"Running FedAvg across {len(req.weights_list)} member(s)")

    if not req.weights_list:
        raise HTTPException(status_code=400, detail="weights_list is empty")

    # Convert pydantic models to plain dicts for aggregator
    weights_dicts = [w.model_dump(exclude_none=True) for w in req.weights_list]

    try:
        global_w = federated_avg(weights_dicts, req.data_sizes)
    except ValueError as e:
        log.warning(f"FedAvg validation error: {e}")
        raise HTTPException(status_code=400, detail=str(e))
    except Exception as e:
        log.error(f"FedAvg error:\n{traceback.format_exc()}")
        raise HTTPException(status_code=500, detail=f"Aggregation failed: {e}")

    # Ensure coef is always 2-D
    coef = global_w.get("coef", [[]])
    if coef and not isinstance(coef[0], list):
        coef = [coef]

    global_weights_out = ModelWeights(
        coef=coef,
        intercept=global_w.get("intercept", [0.0]),
        classes=global_w.get("classes"),
    )

    log.info("FedAvg complete — global weights updated")
    return AggregateResponse(global_weights=global_weights_out)


# ─── Error handler ────────────────────────────────────────────────────────────

@app.exception_handler(Exception)
async def global_exception_handler(request, exc):
    log.error(f"Unhandled exception: {exc}\n{traceback.format_exc()}")
    return JSONResponse(
        status_code=500,
        content={"detail": "Internal server error", "error": str(exc)},
    )


# ─── Entry point ──────────────────────────────────────────────────────────────

if __name__ == "__main__":
    import uvicorn
    uvicorn.run("main:app", host="0.0.0.0", port=6968, reload=False, log_level="info")