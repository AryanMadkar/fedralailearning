package handlers

import (
	"encoding/base64"
	"io"
	"net/http"
	"time"

	"deflearn/middleware"
	"deflearn/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// UploadModel godoc
// POST /api/v1/models/upload  [leader only]
// Multipart form:
//   - file: .pkl sklearn model file
//   - name: human-readable model name
//
// Flow:
//  1. Read the .pkl bytes and base64-encode them.
//  2. Send to Python server for validation (checks it's a real sklearn model
//     and that it supports FedAvg weight extraction via coef_ / intercept_).
//  3. Store the model document in MongoDB and link it to the team.
func (h *Handler) UploadModel(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Create a team first before uploading a model"})
		return
	}

	// Parse multipart form (max 32 MB)
	if err := c.Request.ParseMultipartForm(32 << 20); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to parse form"})
		return
	}

	name := c.PostForm("name")
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name field is required"})
		return
	}

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required (.pkl sklearn model)"})
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read uploaded file"})
		return
	}

	modelB64 := base64.StdEncoding.EncodeToString(fileBytes)

	// ── Step 1: Validate with Python server ──────────────────────────────────
	var validateResp models.PyValidateResponse
	err = h.callPython(c.Request.Context(), "/validate-model",
		models.PyValidateRequest{ModelB64: modelB64},
		&validateResp,
	)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Python ML server unavailable: " + err.Error()})
		return
	}

	if !validateResp.Valid {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid sklearn model: " + validateResp.Message,
			"details": validateResp,
		})
		return
	}

	if !validateResp.Supported {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Model type '" + validateResp.ModelType + "' is not supported for federated learning. " +
				"Only models with coef_ and intercept_ (linear models, SGD models) are supported. " +
				"Supported: LogisticRegression, LinearRegression, Ridge, Lasso, SGDClassifier, SGDRegressor, etc.",
		})
		return
	}

	// ── Step 2: Persist to MongoDB ───────────────────────────────────────────
	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)

	now := time.Now()
	mlModel := models.MLModel{
		ID:           primitive.NewObjectID(),
		TeamID:       teamID,
		Name:         name,
		ModelType:    validateResp.ModelType,
		ModelFileB64: modelB64,
		Parameters:   map[string]interface{}{}, // empty until leader sets them
		Round:        0,
		Status:       models.ModelStatusPending,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	ctx, cancel := dbCtx()
	defer cancel()

	if _, err := h.DB.Collection("ml_models").InsertOne(ctx, mlModel); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save model"})
		return
	}

	// Link model to team
	_, err = h.DB.Collection("teams").UpdateOne(ctx,
		bson.M{"_id": teamID},
		bson.M{"$set": bson.M{"model_id": mlModel.ID}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Model saved but failed to link to team"})
		return
	}

	// Don't return the raw base64 model bytes in the response
	mlModel.ModelFileB64 = ""
	c.JSON(http.StatusCreated, gin.H{
		"message":    "Model uploaded and validated successfully",
		"model":      mlModel,
		"model_type": validateResp.ModelType,
		"note":       "Use PUT /api/v1/models/parameters to set hyperparameters before training",
	})
}

// SetParameters godoc
// PUT /api/v1/models/parameters  [leader only]
// Body: { "parameters": { "C": 1.0, "max_iter": 200, ... } }
//
// Allows the leader to set/override sklearn hyperparameters.
// These will be applied to the model on every member's training run.
// Only supervised parameters are accepted (no unsupervised settings).
func (h *Handler) SetParameters(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You don't have a team"})
		return
	}

	var req models.SetParametersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Allowlist of supervised hyperparameters.
	// This prevents members from setting dangerous parameters.
	allowedParams := map[string]bool{
		// Common to many sklearn models
		"max_iter": true, "tol": true, "random_state": true, "n_jobs": true,
		// Linear models
		"C": true, "alpha": true, "l1_ratio": true, "fit_intercept": true,
		"penalty": true, "solver": true, "multi_class": true,
		// SGD models
		"loss": true, "learning_rate": true, "eta0": true, "power_t": true,
		"n_iter_no_change": true, "warm_start": true,
		// Ridge / Lasso
		"normalize": true,
	}

	filtered := map[string]interface{}{}
	rejected := []string{}
	for k, v := range req.Parameters {
		if allowedParams[k] {
			filtered[k] = v
		} else {
			rejected = append(rejected, k)
		}
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)
	ctx, cancel := dbCtx()
	defer cancel()

	res, err := h.DB.Collection("ml_models").UpdateOne(ctx,
		bson.M{"team_id": teamID},
		bson.M{"$set": bson.M{
			"parameters": filtered,
			"updated_at": time.Now(),
		}},
	)
	if err != nil || res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "No model found for your team. Upload a model first."})
		return
	}

	resp := gin.H{
		"message":    "Parameters updated",
		"parameters": filtered,
	}
	if len(rejected) > 0 {
		resp["rejected_params"] = rejected
		resp["note"] = "Some parameters were rejected because they are not in the supervised allowlist"
	}

	c.JSON(http.StatusOK, resp)
}

// GetCurrentModel godoc
// GET /api/v1/models/current  [any team member]
//
// Returns the team's current model info and the latest global weights.
// The raw model bytes (base64) are NOT included in the response for security.
func (h *Handler) GetCurrentModel(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "You are not part of any team"})
		return
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)
	ctx, cancel := dbCtx()
	defer cancel()

	var m models.MLModel
	if err := h.DB.Collection("ml_models").FindOne(ctx, bson.M{"team_id": teamID}).Decode(&m); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No model uploaded for this team yet"})
		return
	}

	// Redact raw model bytes
	m.ModelFileB64 = ""
	c.JSON(http.StatusOK, m)
}
