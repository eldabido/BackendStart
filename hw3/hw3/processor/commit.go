package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"task-service1/internal/taskmessage"
)

func commitResult(client *http.Client, commitURL, commitToken string, result taskmessage.CommitRequest) (int, error) {
	body, err := json.Marshal(result)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequest(http.MethodPost, commitURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-type", "application/json")
	req.Header.Set("X-Commit-Token", commitToken)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}