package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/google/uuid"
)

type Task struct {
	ID          string `json:"id" dynamodbav:"id"`
	Title       string `json:"title" dynamodbav:"title"`
	Description string `json:"description" dynamodbav:"description"`
	Status      string `json:"status" dynamodbav:"status"`
}
type TaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
}
type API struct {
	db    *dynamodb.Client
	table string
}

func response(status int, v any) events.APIGatewayV2HTTPResponse {
	data, err := json.Marshal(v)
	if err != nil {
		return events.APIGatewayV2HTTPResponse{StatusCode: 500, Body: `{"error":"serialization_failed"}`}
	}
	return events.APIGatewayV2HTTPResponse{StatusCode: status, Headers: map[string]string{"Content-Type": "application/json"}, Body: string(data)}
}
func emptyResponse(status int) events.APIGatewayV2HTTPResponse {
	return events.APIGatewayV2HTTPResponse{StatusCode: status}
}
func errResp(status int, msg string) events.APIGatewayV2HTTPResponse {
	return response(status, map[string]string{"error": msg})
}
func validate(t TaskInput) bool {
	return len(strings.TrimSpace(t.Title)) > 0 && len(t.Title) <= 120 && len(t.Description) <= 500 && (t.Status == "pending" || t.Status == "in_progress" || t.Status == "completed")
}
func readInput(body string) (TaskInput, error) {
	var input TaskInput
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return input, err
	}
	// This small lab assumes the request body contains only one JSON object.
	if !validate(input) {
		return input, errors.New("invalid task fields")
	}
	return input, nil
}
func (a *API) handle(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	method := req.RequestContext.HTTP.Method
	path := req.RawPath
	if method == "GET" && path == "/health" {
		return response(200, map[string]string{"service": "aws02-task-manager", "status": "healthy"}), nil
	}
	if path == "/tasks" || strings.HasPrefix(path, "/tasks/") {
		if a.db == nil || a.table == "" {
			return errResp(500, "database_not_configured"), nil
		}
	}
	if path == "/tasks" {
		switch method {
		case "POST":
			return a.create(ctx, req)
		case "GET":
			return a.list(ctx)
		}
	}
	if strings.HasPrefix(path, "/tasks/") {
		id := strings.TrimPrefix(path, "/tasks/")
		if id == "" || strings.Contains(id, "/") {
			return errResp(404, "not_found"), nil
		}
		switch method {
		case "GET":
			return a.get(ctx, id)
		case "PUT":
			return a.update(ctx, id, req)
		case "DELETE":
			return a.delete(ctx, id)
		}
	}
	return errResp(404, "not_found"), nil
}
func internal(err error) (events.APIGatewayV2HTTPResponse, error) {
	log.Printf("storage operation failed: %v", err)
	return errResp(500, "internal_error"), nil
}
func (a *API) create(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	input, err := readInput(req.Body)
	if err != nil {
		return errResp(400, "invalid_task"), nil
	}
	task := Task{ID: uuid.NewString(), Title: strings.TrimSpace(input.Title), Description: input.Description, Status: input.Status}
	item, err := attributevalue.MarshalMap(task)
	if err != nil {
		return internal(err)
	}
	_, err = a.db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(a.table), Item: item, ConditionExpression: aws.String("attribute_not_exists(id)")})
	if err != nil {
		return internal(err)
	}
	return response(201, task), nil
}
func (a *API) get(ctx context.Context, id string) (events.APIGatewayV2HTTPResponse, error) {
	out, err := a.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(a.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}})
	if err != nil {
		return internal(err)
	}
	if len(out.Item) == 0 {
		return errResp(404, "task_not_found"), nil
	}
	var task Task
	if err := attributevalue.UnmarshalMap(out.Item, &task); err != nil {
		return internal(err)
	}
	return response(200, task), nil
}
func (a *API) list(ctx context.Context) (events.APIGatewayV2HTTPResponse, error) {
	// Lab only: cap the scan to 50 items. Pagination is a future improvement.
	out, err := a.db.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(a.table), Limit: aws.Int32(50)})
	if err != nil {
		return internal(err)
	}
	tasks := make([]Task, 0, len(out.Items))
	if err := attributevalue.UnmarshalListOfMaps(out.Items, &tasks); err != nil {
		return internal(err)
	}
	return response(200, map[string]any{"tasks": tasks, "has_more": len(out.LastEvaluatedKey) > 0}), nil
}
func (a *API) update(ctx context.Context, id string, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	input, err := readInput(req.Body)
	if err != nil {
		return errResp(400, "invalid_task"), nil
	}
	task := Task{ID: id, Title: strings.TrimSpace(input.Title), Description: input.Description, Status: input.Status}
	_, err = a.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(a.table),
		Key:                      map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("SET title = :title, description = :description, #status = :status"),
		ConditionExpression:      aws.String("attribute_exists(id)"),
		ExpressionAttributeNames: map[string]string{"#status": "status"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":title":       &types.AttributeValueMemberS{Value: task.Title},
			":description": &types.AttributeValueMemberS{Value: task.Description},
			":status":      &types.AttributeValueMemberS{Value: task.Status},
		},
	})
	if err != nil {
		var cond *types.ConditionalCheckFailedException
		if errors.As(err, &cond) {
			return errResp(404, "task_not_found"), nil
		}
		return internal(err)
	}
	return response(200, task), nil
}
func (a *API) delete(ctx context.Context, id string) (events.APIGatewayV2HTTPResponse, error) {
	_, err := a.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: aws.String(a.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}, ConditionExpression: aws.String("attribute_exists(id)")})
	if err != nil {
		var cond *types.ConditionalCheckFailedException
		if errors.As(err, &cond) {
			return errResp(404, "task_not_found"), nil
		}
		return internal(err)
	}
	return emptyResponse(204), nil
}
func main() {
	table := os.Getenv("TASKS_TABLE")
	if table == "" {
		log.Fatal("TASKS_TABLE environment variable must be set")
	}
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("load AWS config: %v", err)
	}
	api := &API{db: dynamodb.NewFromConfig(cfg), table: table}
	fmt.Println("Task manager Lambda started")
	lambda.Start(api.handle)
}
