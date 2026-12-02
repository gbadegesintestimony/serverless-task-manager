package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestHealth(t *testing.T) {
	a := &API{}
	res, err := a.handle(context.Background(), events.APIGatewayV2HTTPRequest{RawPath: "/health", RequestContext: events.APIGatewayV2HTTPRequestContext{HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: "GET"}}})
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("health expected 200, got %v %v", res.StatusCode, err)
	}
}
func TestInputValidation(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"title":"First task","status":"pending"}`, true},
		{`{"title":"","status":"pending"}`, false},
		{`{"title":"First task","status":"unknown"}`, false},
	} {
		_, err := readInput(tc.body)
		if (err == nil) != tc.valid {
			t.Fatalf("body %s unexpectedly returned %v", tc.body, err)
		}
	}
}
func TestUnknownRoute(t *testing.T) {
	a := &API{}
	res, _ := a.handle(context.Background(), events.APIGatewayV2HTTPRequest{RawPath: "/oops", RequestContext: events.APIGatewayV2HTTPRequestContext{HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: "GET"}}})
	if res.StatusCode != 404 {
		t.Fatal(res.StatusCode)
	}
	var x map[string]string
	_ = json.Unmarshal([]byte(res.Body), &x)
}
