package handlers

import (
	"context"
	"io"
	"net/http"
	"time"

	"deflearn/middleware"
	"deflearn/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// StartTraining godoc
// POST /api/v1/training/start  [member only]
// Multipart form:
//   - file:          CSV training data
//   - target_column: column name to predict
//
// Federated Learning Flow:
//  1. Member uploads their local CSV data.
//  2. Go fetches the team model + current global weights from MongoDB.
//  3. Sends to Python server which injects global weights, trains, returns local weights + metrics.
//  4. Saves TrainingRun with local weights.
//  5. Triggers FedAvg: collects latest weights from ALL members, Python averages
//     them (weighted by data size), new global weights stored on the model.
func (h *Handler) StartTraining(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You are not part of a team"})
		return
	}

	targetColumn := c.PostForm("target_column")
	if targetColumn == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_column form field is required"})
		return
	}

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file field is required (CSV training data)"})
		return
	}
	defer file.Close()

	csvBytes, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read CSV file"})
		return
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)
	memberID, _ := primitive.ObjectIDFromHex(claims.UserID)

	ctx, cancel := dbCtx()
	defer cancel()

	// Load the team's ML model
	var mlModel models.MLModel
	if err := h.DB.Collection("ml_models").FindOne(ctx, bson.M{"team_id": teamID}).Decode(&mlModel); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No model found for your team. Leader must upload a model first."})
		return
	}

	// Create an in-progress TrainingRun record
	run := models.TrainingRun{
		ID:        primitive.NewObjectID(),
		ModelID:   mlModel.ID,
		TeamID:    teamID,
		MemberID:  memberID,
		Round:     mlModel.Round + 1,
		Status:    models.TrainingStatusInProgress,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if _, err := h.DB.Collection("training_runs").InsertOne(ctx, run); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create training record"})
		return
	}

	// Call Python ML server to train
	pyReq := models.PyTrainRequest{
		ModelB64:      mlModel.ModelFileB64,
		GlobalWeights: mlModel.GlobalWeights,
		CSVData:       string(csvBytes),
		TargetColumn:  targetColumn,
		Parameters:    mlModel.Parameters,
	}

	var pyResp models.PyTrainResponse
	if err := h.callPython(c.Request.Context(), "/train", pyReq, &pyResp); err != nil {
		h.markRunFailed(run.ID, err.Error())
		c.JSON(http.StatusBadGateway, gin.H{"error": "Training failed: " + err.Error()})
		return
	}

	// Persist local weights from this member
	now := time.Now()
	_, err = h.DB.Collection("training_runs").UpdateOne(ctx,
		bson.M{"_id": run.ID},
		bson.M{"$set": bson.M{
			"status":        models.TrainingStatusCompleted,
			"local_weights": pyResp.Weights,
			"data_size":     pyResp.DataSize,
			"metrics":       pyResp.Metrics,
			"updated_at":    now,
		}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Training succeeded but failed to save weights"})
		return
	}

	run.LocalWeights = &pyResp.Weights
	run.DataSize = pyResp.DataSize
	run.Status = models.TrainingStatusCompleted

	// Trigger FedAvg aggregation
	globalWeights, aggErr := h.runFedAvg(mlModel.ID, teamID)
	if aggErr != nil {
		c.JSON(http.StatusOK, gin.H{
			"message":      "Training completed but aggregation failed (results saved for next round)",
			"training_run": run,
			"metrics":      pyResp.Metrics,
			"agg_error":    aggErr.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "Training completed and global model updated via FedAvg",
		"training_run":   run,
		"metrics":        pyResp.Metrics,
		"global_weights": globalWeights,
		"round":          mlModel.Round + 1,
	})
}

// runFedAvg collects the most recent completed TrainingRun per member,
// sends all weights to Python for weighted averaging, and writes the
// resulting global weights back to the model document.
func (h *Handler) runFedAvg(modelID, teamID primitive.ObjectID) (*models.ModelWeights, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Get the latest completed training run per member
	pipeline := []bson.M{
		{"$match": bson.M{
			"model_id": modelID,
			"status":   models.TrainingStatusCompleted,
		}},
		{"$sort": bson.M{"created_at": -1}},
		{"$group": bson.M{
			"_id":           "$member_id",
			"local_weights": bson.M{"$first": "$local_weights"},
			"data_size":     bson.M{"$first": "$data_size"},
		}},
	}

	cursor, err := h.DB.Collection("training_runs").Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	type aggResult struct {
		LocalWeights models.ModelWeights `bson:"local_weights"`
		DataSize     int                 `bson:"data_size"`
	}

	var weightsList []models.ModelWeights
	var dataSizes []int

	for cursor.Next(ctx) {
		var res aggResult
		if err := cursor.Decode(&res); err != nil {
			continue
		}
		weightsList = append(weightsList, res.LocalWeights)
		dataSizes = append(dataSizes, res.DataSize)
	}

	if len(weightsList) == 0 {
		return nil, nil
	}

	// Ask Python to run FedAvg
	var aggResp models.PyAggregateResponse
	pyReq := models.PyAggregateRequest{
		WeightsList: weightsList,
		DataSizes:   dataSizes,
	}

	if err := h.callPython(ctx, "/aggregate", pyReq, &aggResp); err != nil {
		return nil, err
	}

	// Write new global weights to the model document and bump round counter
	_, err = h.DB.Collection("ml_models").UpdateOne(ctx,
		bson.M{"_id": modelID},
		bson.M{
			"$set": bson.M{
				"global_weights": aggResp.GlobalWeights,
				"status":         models.ModelStatusActive,
				"updated_at":     time.Now(),
			},
			"$inc": bson.M{"round": 1},
		},
	)
	if err != nil {
		return nil, err
	}

	return &aggResp.GlobalWeights, nil
}

// GetTrainingStatus returns a single training run by ID.
// GET /api/v1/training/:runId
func (h *Handler) GetTrainingStatus(c *gin.Context) {
	runID, err := primitive.ObjectIDFromHex(c.Param("runId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid run ID"})
		return
	}

	ctx, cancel := dbCtx()
	defer cancel()

	var run models.TrainingRun
	if err := h.DB.Collection("training_runs").FindOne(ctx, bson.M{"_id": runID}).Decode(&run); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Training run not found"})
		return
	}

	c.JSON(http.StatusOK, run)
}

// GetTrainingHistory returns recent training runs.
// GET /api/v1/training/history
// Leaders see all team runs; members see only their own.
func (h *Handler) GetTrainingHistory(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You are not part of a team"})
		return
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)
	filter := bson.M{"team_id": teamID}

	if claims.Role == models.RoleMember {
		memberID, _ := primitive.ObjectIDFromHex(claims.UserID)
		filter["member_id"] = memberID
	}

	ctx, cancel := dbCtx()
	defer cancel()

	opts := options.Find().
		SetSort(bson.M{"created_at": -1}).
		SetLimit(20)

	cursor, err := h.DB.Collection("training_runs").Find(ctx, filter, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch training history"})
		return
	}
	defer cursor.Close(ctx)

	var runs []models.TrainingRun
	if err := cursor.All(ctx, &runs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode training runs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"runs": runs, "count": len(runs)})
}

// markRunFailed updates a training run to failed status with an error message.
func (h *Handler) markRunFailed(runID primitive.ObjectID, errMsg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = h.DB.Collection("training_runs").UpdateOne(ctx,
		bson.M{"_id": runID},
		bson.M{"$set": bson.M{
			"status":     models.TrainingStatusFailed,
			"error_msg":  errMsg,
			"updated_at": time.Now(),
		}},
	)
}
